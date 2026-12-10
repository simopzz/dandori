package devmode

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// State is a page or sheet of the app as a CastMember sees it at StoryNow: what the
// screenshot tour visits. An issue that adds a page, a sheet or a new state of one adds
// it to the story and here.
type State struct {
	User CastMember
	// Path is the page's path and query: a sheet's ends in /sheet.
	Path string
	// Shows is what the page shows for User.
	Shows string
	// Sees is a text its main content shows, in User's Language, which CheckStates looks
	// for: none when "".
	Sees string
}

// twinIDs are the ids of what the regular User's story makes, for one of the twins.
type twinIDs struct {
	currentCycleID, nextCycleID, discardID, notPreparedSessionID string
	recipeDraftID, recipeID, chickenID, riceID                   string
	firstRunID, rejectedRunID, failedRunID, nextCyclePlanRunID   string
}

// twinStates are the States of the regular User's story, told for `m`, whose story
// made `ids`.
func twinStates(m CastMember, ids twinIDs) []State {
	in := func(w words) string { return w.in(m.Language) }
	return []State{
		{m, "/", "Today at lunch, which is now; dinner later. Tuesday's breakfast logged not prepared; reported changes await a Plan Proposal; the next Cycle's Plan Proposal waits.", ""},
		{m, "/plan", "The current Cycle half-way: delivered on Sunday, a Meal Out on Monday's dinner, Tuesday's breakfast not prepared, Misses in the grid, Portion Lots left unused.", in(seenMealOut)},
		{m, "/plan/cycles/" + ids.currentCycleID + "?day=2026-11-23", "Monday open in the day panel: its dinner a Meal Out.", in(seenMealOut)},
		{m, "/plan/cycles/" + ids.currentCycleID + "?day=2026-11-24", "Tuesday open in the day panel: its breakfast's Prep Session not prepared.", in(seenNotPrepared)},
		{m, "/plan/cycles/" + ids.currentCycleID + "/grocery-list", "The current Cycle's Grocery List, ordered and delivered.", ""},
		{m, "/plan/cycles/" + ids.nextCycleID, "The next Cycle, its Delivery tentative, with a pending Plan Proposal: Approve, Reject with a note.", in(regularSummaries[5])},
		{m, "/plan/cycles/" + ids.nextCycleID + "/grocery-list", "The next Cycle's Grocery List, to mark ordered.", ""},
		{m, "/plan/slots/2026-11-23/dinner/deviation", "Monday's dinner, its Meal Out logged ahead.", ""},
		{m, "/plan/slots/2026-11-26/dinner/deviation/sheet", "The sheet reporting a change to Thursday's dinner, still to come.", ""},
		{m, "/plan/prep-sessions/" + ids.notPreparedSessionID + "/not-prepared", "Tuesday's breakfast, logged not prepared.", ""},
		{m, "/kitchen", "Pantry, fridge and freezer: Stock Items, some counted, and Portion Lots in the freezer.", ""},
		{m, "/kitchen/movements?ingredient=" + ids.chickenID + "&location=fridge", "Chicken in the fridge: Counted, Moved to the freezer, Thawed, Delivered, Used up.", in(seenThawed)},
		{m, "/kitchen/movements?ingredient=" + ids.chickenID + "&location=freezer", "Chicken in the freezer: moved in, thawed out.", ""},
		{m, "/kitchen/count?ingredient=" + ids.riceID + "&location=pantry", "The Count of the rice in the pantry.", ""},
		{m, "/kitchen/move/sheet?ingredient=" + ids.chickenID + "&location=freezer", "The sheet moving chicken out of the freezer.", ""},
		{m, "/kitchen/portions", "Add Portions.", ""},
		{m, "/kitchen/discards/" + ids.discardID, "The Portion of lasagne discarded this morning.", in(regularLasagne)},
		{m, "/ingredients", "25 Ingredients: three Staples, frozen peas used from frozen.", ""},
		{m, "/ingredients/" + ids.chickenID, "The chicken breast, editable.", ""},
		{m, "/recipes", "The Recipe Library: 10 Recipes, and a pasted Recipe Draft pending.", in(regularRecipes[0].name)},
		{m, "/recipes/" + ids.recipeID, "A Recipe of the Library.", ""},
		{m, "/recipes/" + ids.recipeID + "/edit", "Editing it.", ""},
		{m, "/recipe-drafts/" + ids.recipeDraftID, "The pasted Recipe Draft, pending: its new Ingredients to confirm.", in(seenPastedName)},
		{m, "/recipes/paste", "Pasting a recipe.", ""},
		{m, "/runs", "Every Run: planning Runs and parses, one failed.", ""},
		{m, "/runs/" + ids.firstRunID, "The planning Run of the first Cycle, three weeks ago.", ""},
		{m, "/runs/" + ids.rejectedRunID, "The planning Run whose Plan Proposal was rejected with a Planning Note.", ""},
		{m, "/runs/" + ids.failedRunID, "A parse that failed, the model unreachable.", in(seenFailed)},
		{m, "/runs/" + ids.nextCyclePlanRunID, "The planning Run of the next Cycle's pending Plan Proposal.", ""},
		{m, "/profile", "Every form filled: Targets, appliances, foods, the Meal Out estimate, Slot times, the Planning Brief.", in(regularBrief)},
	}
}

// States are every State of the story, by CastMember.
var States = concat(
	twinStates(Regular, twinIDs{
		currentCycleID: "7", nextCycleID: "10", discardID: "7", notPreparedSessionID: "154",
		recipeDraftID: "1", recipeID: "3", chickenID: "6", riceID: "10", firstRunID: "1", rejectedRunID: "9", failedRunID: "5", nextCyclePlanRunID: "16",
	}),
	twinStates(Italian, twinIDs{
		currentCycleID: "8", nextCycleID: "11", discardID: "8", notPreparedSessionID: "196",
		recipeDraftID: "2", recipeID: "13", chickenID: "31", riceID: "35", firstRunID: "2", rejectedRunID: "11", failedRunID: "6", nextCyclePlanRunID: "17",
	}),
	[]State{
		{JustDelivered, "/", "Put the Delivery away, with its lines; lunch being prepared now.", "Put the Delivery away"},
		{JustDelivered, "/today/put-away", "The Delivery's lines, to put away.", ""},
		{JustDelivered, "/plan", "The current Cycle, delivered yesterday, its Plan approved.", ""},
		{JustDelivered, "/kitchen", "The kitchen with the Delivery in it.", ""},

		{ReadyToPlan, "/", "Today with no Cycle.", ""},
		{ReadyToPlan, "/plan", "No Cycle yet: open one.", ""},
		{ReadyToPlan, "/plan/open", "Opening a first Cycle.", ""},
		{ReadyToPlan, "/kitchen", "Rice and oats counted.", ""},
		{ReadyToPlan, "/ingredients", "Five Ingredients.", ""},
		{ReadyToPlan, "/recipes", "Two Recipes.", ""},
		{ReadyToPlan, "/profile", "Targets and appliances set.", ""},

		{LanguageChosen, "/", "An empty Today.", ""},
		{LanguageChosen, "/plan", "No Cycle, nothing to plan from.", ""},
		{LanguageChosen, "/kitchen", "An empty kitchen.", ""},
		{LanguageChosen, "/ingredients", "No Ingredients.", ""},
		{LanguageChosen, "/recipes", "An empty Recipe Library.", ""},

		{NeverSignedIn, "/language", "The Language choice their first sign-in lands on.", ""},

		{Stress, "/", "Today, nothing planned for it.", ""},
		{Stress, "/plan/cycles/12", "A pending Plan Proposal of small Portions, missing the Targets every day; 8 earlier Planning Notes, one a single unbroken 300-character line.", stressNotes[3]},
		{Stress, "/plan/cycles/12?day=2026-12-01", "Tuesday open: a Deviation in every Slot.", "Skipped"},
		{Stress, "/plan/cycles/12/grocery-list", "A long Grocery List.", ""},
		{Stress, "/runs", "15 Runs: succeeded, failed, cancelled and one still going.", ""},
		{Stress, "/runs/26", "A planning Run whose Plan Proposal a Meal Out replaced.", ""},
		{Stress, "/runs/30", "A parse that failed.", "Failed"},
		{Stress, "/runs/31", "A parse cancelled while it went.", "Cancelled"},
		{Stress, "/runs/32", "A parse still going.", "Going"},
		{Stress, "/recipes", "11 Recipes, one with a 70-character name.", ""},
		{Stress, "/recipes/23", "That Recipe: 20 Ingredient rows, 15 steps.", stressRecipe().name.en},
		{Stress, "/recipes/23/edit", "Editing it.", ""},
		{Stress, "/ingredients", "60 Ingredients, some with 40-character names.", ""},
		{Stress, "/profile", "A long Planning Brief and Dietary Restrictions, every appliance with notes.", stressBrief},
		{Stress, "/kitchen", "The kitchen of 60 Ingredients.", ""},
	},
)

func concat(lists ...[]State) []State {
	var all []State
	for _, l := range lists {
		all = append(all, l...)
	}
	return all
}

// CheckStates signs each CastMember in on `st` and opens every page of States as them,
// failing with every one that doesn't answer 200 or doesn't show what it Sees. Signing in
// for the first time, a User who never had lands on the Language choice.
func CheckStates(ctx context.Context, st Stage) error {
	visitors := map[string]*visitor{}
	var failed []string
	for _, s := range States {
		v, ok := visitors[s.User.Email]
		if !ok {
			v = newVisitor(ctx, st.App, s.User.Email)
			if err := v.signIn(st.Auth); err != nil {
				return err
			}
			visitors[s.User.Email] = v
		}
		rec := v.do(http.MethodGet, s.Path, nil)
		switch {
		case rec.Code != http.StatusOK:
			failed = append(failed, fmt.Sprintf("%s: GET %s answered %d", s.User.Email, s.Path, rec.Code))
		case !strings.Contains(pageText(rec.Body.String()), s.Sees):
			failed = append(failed, fmt.Sprintf("%s: GET %s doesn't show %q", s.User.Email, s.Path, s.Sees))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("pages of the states table not as it says:\n%s", strings.Join(failed, "\n"))
	}
	return nil
}
