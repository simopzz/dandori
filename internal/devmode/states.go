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
}

// twinIDs are the ids of what the regular User's story makes, for one of the twins.
type twinIDs struct {
	currentCycle, nextCycle, discard, notPreparedSession string
	recipeDraft, recipe, chicken, rice                   string
	firstRun, rejectedRun, failedRun, nextCyclePlanRun   string
}

// twinStates are the States of the regular User's story, told for `m`, whose story
// made `ids`.
func twinStates(m CastMember, ids twinIDs) []State {
	return []State{
		{m, "/", "Today at lunch, which is now; dinner later. Tuesday's breakfast logged not prepared; reported changes await a Plan Proposal; the next Cycle's Plan Proposal waits."},
		{m, "/plan", "The current Cycle half-way: delivered on Sunday, a Meal Out on Monday's dinner, Tuesday's breakfast not prepared, Misses in the grid, Portion Lots left unused."},
		{m, "/plan/cycles/" + ids.currentCycle + "?day=2026-11-23", "Monday open in the day panel: its dinner a Meal Out."},
		{m, "/plan/cycles/" + ids.currentCycle + "?day=2026-11-24", "Tuesday open in the day panel: its breakfast's Prep Session not prepared."},
		{m, "/plan/cycles/" + ids.currentCycle + "/grocery-list", "The current Cycle's Grocery List, ordered and delivered."},
		{m, "/plan/cycles/" + ids.nextCycle, "The next Cycle, its Delivery tentative, with a pending Plan Proposal: Approve, Reject with a note."},
		{m, "/plan/cycles/" + ids.nextCycle + "/grocery-list", "The next Cycle's Grocery List, to mark ordered."},
		{m, "/plan/slots/2026-11-23/dinner/deviation", "Monday's dinner, its Meal Out logged ahead."},
		{m, "/plan/slots/2026-11-26/dinner/deviation/sheet", "The sheet reporting a change to Thursday's dinner, still to come."},
		{m, "/plan/prep-sessions/" + ids.notPreparedSession + "/not-prepared", "Tuesday's breakfast, logged not prepared."},
		{m, "/kitchen", "Pantry, fridge and freezer: Stock Items, some counted, and Portion Lots in the freezer."},
		{m, "/kitchen/movements?ingredient=" + ids.chicken + "&location=fridge", "Chicken in the fridge: Counted, Moved to the freezer, Thawed, Delivered, Used up."},
		{m, "/kitchen/movements?ingredient=" + ids.chicken + "&location=freezer", "Chicken in the freezer: moved in, thawed out."},
		{m, "/kitchen/count?ingredient=" + ids.rice + "&location=pantry", "The Count of the rice in the pantry."},
		{m, "/kitchen/move/sheet?ingredient=" + ids.chicken + "&location=freezer", "The sheet moving chicken out of the freezer."},
		{m, "/kitchen/portions", "Add Portions."},
		{m, "/kitchen/discards/" + ids.discard, "The Portion of lasagne discarded this morning."},
		{m, "/ingredients", "25 Ingredients: three Staples, frozen peas used from frozen."},
		{m, "/ingredients/" + ids.chicken, "The chicken breast, editable."},
		{m, "/recipes", "The Recipe Library: 10 Recipes, and a pasted Recipe Draft pending."},
		{m, "/recipes/" + ids.recipe, "A Recipe of the Library."},
		{m, "/recipes/" + ids.recipe + "/edit", "Editing it."},
		{m, "/recipe-drafts/" + ids.recipeDraft, "The pasted Recipe Draft, pending: its new Ingredients to confirm."},
		{m, "/recipes/paste", "Pasting a recipe."},
		{m, "/runs", "Every Run: planning Runs and parses, one failed."},
		{m, "/runs/" + ids.firstRun, "The planning Run of the first Cycle, three weeks ago."},
		{m, "/runs/" + ids.rejectedRun, "The planning Run whose Plan Proposal was rejected with a Planning Note."},
		{m, "/runs/" + ids.failedRun, "A parse that failed, the model unreachable."},
		{m, "/runs/" + ids.nextCyclePlanRun, "The planning Run of the next Cycle's pending Plan Proposal."},
		{m, "/profile", "Every form filled: Targets, appliances, foods, the Meal Out estimate, Slot times, the Planning Brief."},
	}
}

// States are every State of the story, by CastMember.
var States = concat(
	twinStates(Regular, twinIDs{
		currentCycle: "7", nextCycle: "10", discard: "7", notPreparedSession: "154",
		recipeDraft: "1", recipe: "3", chicken: "6", rice: "10", firstRun: "1", rejectedRun: "9", failedRun: "5", nextCyclePlanRun: "16",
	}),
	twinStates(Italian, twinIDs{
		currentCycle: "8", nextCycle: "11", discard: "8", notPreparedSession: "196",
		recipeDraft: "2", recipe: "13", chicken: "31", rice: "35", firstRun: "2", rejectedRun: "11", failedRun: "6", nextCyclePlanRun: "17",
	}),
	[]State{
		{JustDelivered, "/", "Put the Delivery away, with its lines; lunch being prepared now."},
		{JustDelivered, "/today/put-away", "The Delivery's lines, to put away."},
		{JustDelivered, "/plan", "The current Cycle, delivered yesterday, its Plan approved."},
		{JustDelivered, "/kitchen", "The kitchen with the Delivery in it."},

		{ReadyToPlan, "/", "Today with no Cycle."},
		{ReadyToPlan, "/plan", "No Cycle yet: open one."},
		{ReadyToPlan, "/plan/open", "Opening a first Cycle."},
		{ReadyToPlan, "/kitchen", "Rice and oats counted."},
		{ReadyToPlan, "/ingredients", "Five Ingredients."},
		{ReadyToPlan, "/recipes", "Two Recipes."},
		{ReadyToPlan, "/profile", "Targets and appliances set."},

		{LanguageChosen, "/", "An empty Today."},
		{LanguageChosen, "/plan", "No Cycle, nothing to plan from."},
		{LanguageChosen, "/kitchen", "An empty kitchen."},
		{LanguageChosen, "/ingredients", "No Ingredients."},
		{LanguageChosen, "/recipes", "An empty Recipe Library."},

		{NeverSignedIn, "/language", "The Language choice their first sign-in lands on."},

		{Stress, "/", "Today, nothing planned for it."},
		{Stress, "/plan/cycles/12", "A pending Plan Proposal of small Portions, missing the Targets every day; 8 earlier Planning Notes, one a single unbroken 300-character line."},
		{Stress, "/plan/cycles/12?day=2026-12-01", "Tuesday open: a Deviation in every Slot."},
		{Stress, "/plan/cycles/12/grocery-list", "A long Grocery List."},
		{Stress, "/runs", "15 Runs: succeeded, failed, cancelled and one still going."},
		{Stress, "/runs/26", "A planning Run whose Plan Proposal a Meal Out replaced."},
		{Stress, "/runs/30", "A parse that failed."},
		{Stress, "/runs/31", "A parse cancelled while it went."},
		{Stress, "/runs/32", "A parse still going."},
		{Stress, "/recipes", "11 Recipes, one with a 70-character name."},
		{Stress, "/recipes/23", "That Recipe: 20 Ingredient rows, 15 steps."},
		{Stress, "/recipes/23/edit", "Editing it."},
		{Stress, "/ingredients", "60 Ingredients, some with 40-character names."},
		{Stress, "/profile", "A long Planning Brief and Dietary Restrictions, every appliance with notes."},
		{Stress, "/kitchen", "The kitchen of 60 Ingredients."},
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
// failing on the first that doesn't answer 200. Signing in for the first time, a User who
// never had lands on the Language choice.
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
		if code := v.do(http.MethodGet, s.Path, nil).Code; code != http.StatusOK {
			failed = append(failed, fmt.Sprintf("%s: GET %s answered %d", s.User.Email, s.Path, code))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("pages of the states table that didn't answer 200:\n%s", strings.Join(failed, "\n"))
	}
	return nil
}
