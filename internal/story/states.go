package story

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strings"

	"github.com/simopzz/dandori/internal/htmlpage"
)

// State is what the screenshot tour visits. An issue that adds a page, a sheet or a new
// state of one adds it to the story and here.
type State struct {
	User CastMember
	// Path's query is included: a sheet's ends in /sheet.
	Path  string
	Shows string
	// Sees is in User's Language, and none when "".
	Sees string
	// Openers are a page, then any sheet that holds its link, each opened by a link on
	// the one before. None for a page.
	Openers []string
	// SheetButton is the button, in User's Language, that opens a sheet the page already
	// holds, which then holds the text it Sees: "" when the State is the page itself.
	SheetButton string
}

type twinIDs struct {
	currentCycleID, nextCycleID, discardID, notPreparedSessionID, lunchSessionID  string
	recipeDraftID, recipeID, chickenID, riceID                                    string
	firstRunID, rejectedRunID, failedRunID, waitingPasteRunID, nextCyclePlanRunID string
}

func twinStates(m CastMember, ids twinIDs) []State {
	in := func(w words) string { return w.in(m.Language) }
	return []State{
		{m, "/", "Today at lunch, which is now; dinner later. Tuesday's breakfast logged not prepared; reported changes await a Plan Proposal; the upcoming Cycle's Plan Proposal waits.", "", nil, ""},
		{m, "/plan", "The current Cycle half-way: delivered on Sunday and planned from its lunch, so Sunday's figures are soft and not judged; a Meal Out on Monday's dinner, Tuesday's breakfast skipped and not prepared, Thursday's lunch and Saturday's dinner a dash with nothing planned; a flame on each Slot that cooks; the chicken with rice of Sunday's lunch, Sunday's dinner and Monday's lunch eaten back to back, a repeat icon in each cell's marks; Misses in the grid, Portion Lots left unused.", in(seenMealOut), nil, ""},
		{m, "/plan/cycles/" + ids.currentCycleID + "?day=2026-11-23", "Monday open in the day panel: its dinner a Meal Out.", in(seenMealOut), nil, ""},
		{m, "/plan/cycles/" + ids.currentCycleID + "?day=2026-11-24", "Tuesday open in the day panel: its breakfast's Prep Session not prepared.", in(seenNotPrepared), nil, ""},
		{m, "/plan/cycles/" + ids.currentCycleID + "/grocery-list", "The current Cycle's Grocery List, ordered and delivered.", "", nil, ""},
		{m, "/plan/cycles/" + ids.nextCycleID, "The upcoming Cycle, its Delivery tentative, with a pending Plan Proposal: Approve, Reject….", in(regularSummaries[5]), nil, ""},
		{m, "/plan/cycles/" + ids.nextCycleID + "/grocery-list", "The upcoming Cycle's Grocery List, to mark ordered.", "", nil, ""},
		{m, "/plan/slots/2026-11-23/dinner/deviation", "Monday's dinner, its Meal Out logged ahead.", "", nil, ""},
		{m, "/plan/slots/2026-11-25/lunch/deviation/sheet?from=today", "The sheet reporting a change to the lunch just eaten, opened from Today: what was assumed there, used apart from its Portions.", in(seenAssumedPortions), []string{"/"}, ""},
		{m, "/plan/slots/2026-11-26/dinner/deviation/sheet", "The sheet reporting a change to Thursday's dinner, still to come.", "", []string{"/plan/cycles/" + ids.currentCycleID + "?day=2026-11-26"}, ""},
		{m, "/plan/prep-sessions/" + ids.lunchSessionID + "/sheet?from=today", "The sheet of the lunch being prepared, opened from Today: its Ingredients scaled to the Plan, its steps as written.", in(seenAsWritten), []string{"/"}, ""},
		{m, "/plan/prep-sessions/" + ids.lunchSessionID + "/sheet", "The same sheet, opened from Wednesday's row in the day panel.", in(seenAsWritten), []string{"/plan/cycles/" + ids.currentCycleID + "?day=2026-11-25"}, ""},
		{m, "/plan/prep-sessions/" + ids.notPreparedSessionID + "/not-prepared", "Tuesday's breakfast, logged not prepared.", "", nil, ""},
		{m, "/kitchen", "Pantry, fridge and freezer: Stock Items, some counted, and Portion Lots in the freezer.", "", nil, ""},
		{m, "/kitchen/movements?ingredient=" + ids.chickenID + "&location=fridge", "Chicken in the fridge: Counted, Moved to the freezer, Thawed, Delivered, Used up.", in(seenThawed), nil, ""},
		{m, "/kitchen/movements?ingredient=" + ids.chickenID + "&location=freezer", "Chicken in the freezer: moved in, thawed out.", "", nil, ""},
		{m, "/kitchen/count?ingredient=" + ids.riceID + "&location=pantry", "The Count of the rice in the pantry.", "", nil, ""},
		{m, "/kitchen/move/sheet?ingredient=" + ids.chickenID + "&location=freezer", "The sheet moving chicken out of the freezer.", "", []string{"/kitchen", "/kitchen/movements/sheet?ingredient=" + ids.chickenID + "&location=freezer"}, ""},
		{m, "/kitchen/move/sheet?ingredient=" + ids.chickenID + "&location=freezer", "The sheet moving chicken out of the freezer, opened over its Movements as a page of their own.", "", []string{"/kitchen/movements?ingredient=" + ids.chickenID + "&location=freezer"}, ""},
		{m, "/kitchen/portions", "Add Portions.", "", nil, ""},
		{m, "/kitchen/discards/" + ids.discardID, "The Portion of lasagne discarded this morning.", in(regularLasagne), nil, ""},
		{m, "/ingredients", "25 Ingredients: three Staples, frozen peas used from frozen.", "", nil, ""},
		{m, "/ingredients/" + ids.chickenID, "The chicken breast, editable.", "", nil, ""},
		{m, "/recipes", "The Recipe Library: 10 Recipes, and a pasted Recipe Draft pending.", in(regularRecipes[0].name), nil, ""},
		{m, "/recipes?ingredient=" + ids.riceID, "The Recipe Library filtered by the basmati rice: the two Recipes listing it, under its chip.", in(seenWithRice), nil, ""},
		{m, "/recipes/" + ids.recipeID, "A Recipe of the Library.", "", nil, ""},
		{m, "/recipes/" + ids.recipeID + "/edit", "Editing it.", "", nil, ""},
		{m, "/recipe-drafts/" + ids.recipeDraftID, "The pasted Recipe Draft, pending: its new Ingredients to confirm.", in(seenNewInDraft), nil, ""},
		{m, "/recipes/paste", "Pasting a recipe.", "", nil, ""},
		{m, "/runs", "Every Run: planning Runs and parses, one failed.", "", nil, ""},
		{m, "/runs/" + ids.firstRunID, "The planning Run of the first Cycle, four weeks ago: what the model thought, folded, before its first tool call.", "", nil, ""},
		{m, "/runs/" + ids.rejectedRunID, "The planning Run whose Plan Proposal was rejected with a Planning Note.", "", nil, ""},
		{m, "/runs/" + ids.failedRunID, "A parse that failed, the model unreachable.", in(seenFailed), nil, ""},
		{m, "/runs/" + ids.waitingPasteRunID, "The parse of the pasted Recipe Draft, offered at the end of its conversation.", in(seenRecipeReady), nil, ""},
		{m, "/runs/" + ids.nextCyclePlanRunID, "The planning Run of the upcoming Cycle's pending Plan Proposal, offered at the end of its conversation.", in(seenPlanReady), nil, ""},
		{m, "/profile", "Every form filled: Targets, appliances, foods, the Meal Out estimate, Slot times, the Planning Brief.", in(regularBrief), nil, ""},
	}
}

func fridayOutStates(m CastMember, currentCycleID, planRunID string) []State {
	in := func(w words) string { return w.in(m.Language) }
	cycle := "/plan/cycles/" + currentCycleID
	return []State{
		{m, "/", "Today at lunch, a Plan Proposal around Friday's Meal Out waiting for the current Cycle.", in(seenProposalWaits), nil, ""},
		{m, cycle, "The current Cycle's pending Plan Proposal by the demo's script: the lasagne at Thursday's lunch, Friday's dinner moved to Saturday's, both marked as changed.", in(seenLasagneChanged), nil, ""},
		{m, cycle + "?day=2026-11-25", "Wednesday open in the day panel: the lasagne to thaw tonight, as the pending Plan Proposal has it.", in(seenThawTonight), nil, ""},
		{m, cycle + "?day=2026-11-27", "Friday open in the day panel: its dinner a Meal Out.", in(seenMealOut), nil, ""},
		{m, "/runs/" + planRunID, "The planning Run of that Plan Proposal, by the demo's script, offered at the end of its conversation.", in(seenPlanReady), nil, ""},
	}
}

var States = slices.Concat(
	twinStates(Regular, twinIDs{
		currentCycleID: "13", nextCycleID: "20", discardID: "17", notPreparedSessionID: "305", lunchSessionID: "310",
		recipeDraftID: "1", recipeID: "3", chickenID: "6", riceID: "10", firstRunID: "1", rejectedRunID: "17", failedRunID: "9", waitingPasteRunID: "36", nextCyclePlanRunID: "40",
	}),
	twinStates(Italian, twinIDs{
		currentCycleID: "14", nextCycleID: "21", discardID: "18", notPreparedSessionID: "349", lunchSessionID: "354",
		recipeDraftID: "2", recipeID: "13", chickenID: "31", riceID: "35", firstRunID: "2", rejectedRunID: "19", failedRunID: "10", waitingPasteRunID: "37", nextCyclePlanRunID: "41",
	}),
	[]State{
		{JustDelivered, "/", "Put the Delivery away, with its lines; lunch being prepared now; two Prep Sessions at dinner, the second making the next two breakfasts.", "Overnight oats start at", nil, ""},
		{JustDelivered, "/today/put-away", "The Delivery's lines, to put away.", "", nil, ""},
		{JustDelivered, "/plan", "The current Cycle, delivered yesterday, its Plan approved: a flame on each Slot that cooks, a lunch eaten back to back with the next day's.", "", nil, ""},
		{JustDelivered, "/kitchen", "The kitchen with the Delivery in it.", "", nil, ""},

		{ReadyToPlan, "/", "Today with no Cycle.", "", nil, ""},
		{ReadyToPlan, "/plan", "No Cycle yet: open one.", "", nil, ""},
		{ReadyToPlan, "/plan/open", "Opening a first Cycle.", "", nil, ""},
		{ReadyToPlan, "/kitchen", "Rice and oats counted.", "", nil, ""},
		{ReadyToPlan, "/ingredients", "Five Ingredients.", "", nil, ""},
		{ReadyToPlan, "/recipes", "Two Recipes.", "", nil, ""},
		{ReadyToPlan, "/profile", "Targets and appliances set.", "", nil, ""},

		{LanguageChosen, "/", "An empty Today.", "", nil, ""},
		{LanguageChosen, "/plan", "No Cycle, nothing to plan from.", "", nil, ""},
		{LanguageChosen, "/kitchen", "An empty kitchen.", "", nil, ""},
		{LanguageChosen, "/ingredients", "No Ingredients.", "", nil, ""},
		{LanguageChosen, "/recipes", "An empty Recipe Library.", "", nil, ""},
		{LanguageChosen, "/profile", "Nothing saved: the Language still a choice, Save Targets the filled button.", "", nil, ""},

		{NoSession, "/", "The landing page: one Wednesday, hour by hour, with the pictures `mise run shots` takes and, over the first, the video `mise run video` records.", "Start cooking at 6:55.", nil, ""},
		{NoSession, "/sign-in", "Signing in, or trying the demo.", "Try the demo", nil, ""},

		{NeverSignedIn, "/privacy", "What the front page and the demo record, with no session needed.", "Grafana Cloud", nil, ""},
		{NeverSignedIn, "/language", "The Language choice their first sign-in lands on.", "", nil, ""},

		{Stress, "/", "No Plan yet, and a Plan Proposal waiting, which Today leads with; everything else is set up.", "Your Plan Proposal is ready", nil, ""},
		{Stress, "/plan/cycles/24", "A pending Plan Proposal of small Portions, missing the Targets every day, planned from the Delivery's lunch, so its first day isn't judged; Tuesday's Slots each a Deviation's icon and name.", stressSummary, nil, ""},
		{Stress, "/plan/cycles/24", "8 earlier Planning Notes, one a single unbroken 300-character line, under the form rejecting the Plan Proposal, in its sheet.", stressNotes[3], nil, "Reject…"},
		{Stress, "/plan/cycles/24?day=2026-12-01", "Tuesday open: a Deviation in every Slot.", "Skipped", nil, ""},
		{Stress, "/plan/cycles/24/grocery-list", "A long Grocery List.", "", nil, ""},
		{Stress, "/runs", "15 Runs: succeeded, failed, cancelled and one still going.", "", nil, ""},
		{Stress, "/runs/52", "A planning Run whose Plan Proposal a Meal Out replaced.", "replaced by the Meal Out", nil, ""},
		{Stress, "/runs/56", "A parse that failed, the model out of tokens: its one turn wrote all 64000 it could, after what it thought, folded.", "ran too long", nil, ""},
		{Stress, "/runs/57", "A parse cancelled while it went.", "Cancelled", nil, ""},
		{Stress, "/runs/73", "A parse still going, the model thinking: its latest paragraph in place, and the working line.", "Going", nil, ""},
		{Stress, "/recipes", "11 Recipes, one with a 70-character name.", "", nil, ""},
		{Stress, "/recipes/47", "That Recipe: 20 Ingredient rows, 15 steps.", stressRecipe().name.en, nil, ""},
		{Stress, "/recipes/47/edit", "Editing it.", "", nil, ""},
		{Stress, "/ingredients", "60 Ingredients, some with 40-character names.", "", nil, ""},
		{Stress, "/profile", "A long Planning Brief and Dietary Restrictions, every appliance with notes.", stressBrief, nil, ""},
		{Stress, "/kitchen", "The kitchen of 60 Ingredients.", "", nil, ""},

		{Recounted, "/runs/58", "A planning Run whose Plan Proposal a Count of Portions replaced.", "replaced by the Count of", nil, ""},
		{Recounted, "/", "The current Cycle's Plan to plan again, after the Count.", "plan the current Cycle again", nil, ""},
		{Recounted, "/plan", "The current Cycle's Plan out of date: Plan again plans at once, Add a note… opens its sheet.", "Out of date", nil, ""},
		{Recounted, "/plan", "The sheet planning again with a Planning Note, with no earlier one.", "Plan again", nil, "Add a note…"},
		{Recounted, "/plan/cycles/25", "The upcoming Cycle, with no Plan, its planning Run failed: Plan again, Add a note….", "Planning failed", nil, ""},
		{Recounted, "/plan/cycles/25", "The sheet planning it again with a Planning Note.", "A note tells Dandori what to change", nil, "Add a note…"},
		{Recounted, "/runs/70", "That failed planning Run, its page offering Plan again as the Cycle's does.", "Plan again", nil, ""},
		{Recounted, "/runs/70", "The same sheet, opened from the Run's page.", "A note tells Dandori what to change", nil, "Add a note…"},

		{Noted, "/plan/cycles/19", "The current Cycle, a Meal Out logged ahead on Friday's breakfast: the reported change awaits a Plan Proposal.", "1 reported change awaits a Plan Proposal", nil, ""},
		{Noted, "/plan/cycles/19", "8 earlier Planning Notes, one a single unbroken 300-character line, under the form planning around the Meal Out, in its sheet.", stressNotes[3], nil, "Add a note…"},
		{Noted, "/plan/cycles/26", "The upcoming Cycle, its Plan approved: 8 earlier Planning Notes, one a single unbroken 300-character line, under the form asking for changes, in its sheet.", stressNotes[3], nil, "Ask for changes…"},

		{Replanned, "/plan/cycles/27", "A pending Plan Proposal changing the Plan around Monday's Meal Out, in Italian: a solid square in the cell of each changed Slot, named in the legend.", seenChanged.in(Replanned.Language), nil, ""},
	},
	fridayOutStates(FridayOut, "15", "71"),
	fridayOutStates(FridayOutItalian, "16", "72"),
)

// IsSheet reads the path before the query.
func (s State) IsSheet() bool {
	path, _, _ := strings.Cut(s.Path, "?")
	return strings.HasSuffix(path, "/sheet")
}

type Tap struct{ On, Opens string }

// Taps start from the first Opener. None for a page.
func (s State) Taps() []Tap {
	var taps []Tap
	for i, on := range s.Openers {
		opens := s.Path
		if i+1 < len(s.Openers) {
			opens = s.Openers[i+1]
		}
		taps = append(taps, Tap{on, opens})
	}
	return taps
}

func (s State) check(page string) error {
	if s.SheetButton == "" {
		if !strings.Contains(pageText(page), s.Sees) {
			return fmt.Errorf("doesn't show %q", s.Sees)
		}
		return nil
	}
	text, found, err := htmlpage.FindSheetText(page, s.SheetButton)
	switch {
	case err != nil:
		return err
	case !found:
		return fmt.Errorf("has no button %q opening a sheet", s.SheetButton)
	case !strings.Contains(text, s.Sees):
		return fmt.Errorf("doesn't show %q in the sheet %q opens", s.Sees, s.SheetButton)
	}
	return nil
}

// CheckStates fails with every page that doesn't answer 200 or doesn't show what it Sees,
// in the sheet its SheetButton opens when it names one, and every sheet with one of its
// Taps on a page or sheet that doesn't answer 200 or has no link that opens the next. A
// User signing in for the first time lands on the Language choice.
func CheckStates(ctx context.Context, st Stage) error {
	browsers := map[string]*browser{}
	var failed []string
	for _, s := range States {
		v, ok := browsers[s.User.Email]
		if !ok {
			v = newBrowser(ctx, st.App, s.User.Email)
			if s.User != NoSession {
				if err := v.signIn(st.Auth); err != nil {
					return err
				}
			}
			browsers[s.User.Email] = v
		}
		rec := v.do(http.MethodGet, s.Path, nil)
		switch {
		case rec.Code != http.StatusOK:
			failed = append(failed, fmt.Sprintf("%s: GET %s answered %d", s.User.Email, s.Path, rec.Code))
		default:
			if err := s.check(rec.Body.String()); err != nil {
				failed = append(failed, fmt.Sprintf("%s: GET %s %v", s.User.Email, s.Path, err))
			}
		}
		for _, tap := range s.Taps() {
			rec := v.do(http.MethodGet, tap.On, nil)
			switch {
			case rec.Code != http.StatusOK:
				failed = append(failed, fmt.Sprintf("%s: GET %s, on the way to %s, answered %d", s.User.Email, tap.On, s.Path, rec.Code))
			case !strings.Contains(rec.Body.String(), `hx-get="`+html.EscapeString(tap.Opens)):
				failed = append(failed, fmt.Sprintf("%s: %s has no link that opens %s", s.User.Email, tap.On, tap.Opens))
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("pages of the states table not as it says:\n%s", strings.Join(failed, "\n"))
	}
	return nil
}
