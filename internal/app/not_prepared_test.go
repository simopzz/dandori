package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// fridaysBowlKind is the field of the not-prepared form saying what happened at
// Friday's dinner.
const fridaysBowlKind = "2026-11-06_dinner_kind"

// fridaysBowlSheet is the not-prepared sheet's body of the Rice bowl Friday's
// dinner prepared.
const fridaysBowlSheet = "/plan/prep-sessions/1/not-prepared/sheet"

// opensNotPreparedAfter opens where the first "Not prepared…" after `text` on the
// page leads.
func opensNotPreparedAfter(t *testing.T, s *apptest.Scenario, text string) {
	t.Helper()
	_, after, ok := strings.Cut(s.Page().Body, text)
	if !ok {
		t.Fatalf("the page doesn't show %q", text)
	}
	s.Open(apptest.Link(t, after, "Not prepared…"))
}

// The Rice bowl Friday's dinner prepared wasn't, after all. Logged so from what Dandori
// assumed, its form asks what happened at Friday's dinner, which ate one of its bowls,
// and refuses it unsaid. Said, it gives the rice back to the pantry and takes the bowls
// away, Sunday's lunch, which counted on one, left empty, and points to adding Portions.
// Removed, the bowls are back, but for the dinner's, which its Meal Out, staying,
// keeps uneaten.
func TestAPrepSessionNotPrepared(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open("/kitchen")
	s.Sees("Pantry rice 500 g")
	s.Open("/")
	opensNotPreparedAfter(t, s, "Rice bowl prepared")
	s.Sees("Rice bowl on Fri, Nov 6")
	s.Sees("Dinner on Friday, November 6 What happened instead Meal Out Skipped")

	s.SubmitsWith("log-not-prepared", map[string]string{fridaysBowlKind: ""})
	s.Sees("Say what happened instead.")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")

	s.Open("/")
	opensNotPreparedAfter(t, s, "Rice bowl prepared")
	s.SubmitsWith("log-not-prepared", map[string]string{"2026-11-06_dinner_kcal": "1300"})
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared.")
	s.Sees("Not prepared")
	s.Sees("Add Portions")
	s.Open("/")
	s.Sees("Meal Out · 1300 kcal; Rice bowl not prepared Dinner 8:00 pm")
	s.Sees("1 reported change awaits a Plan Proposal")
	s.Open("/kitchen")
	s.Sees("Pantry rice 800 g")
	s.DoesNotSee("Rice bowl")
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Meal Out Not prepared") // its cell in the grid
	s.Sees("Rice bowl Not prepared")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Lunch")

	s.Open(cyclePath("2026-11-06"))
	s.Follows("Rice bowl Not prepared")
	s.Submits("remove-not-prepared")
	s.SeesNotice("Not prepared removed from Rice bowl on Fri, Nov 6.")
	s.Open("/kitchen")
	s.Sees("Pantry rice 500 g")
	s.Sees("Fridge Rice bowl × 2")
	s.Sees("Freezer lasagne × 3 Rice bowl × 1")
	s.Follows("Rice bowl")
	s.Sees("Undone 0 → 1 Fri, Nov 6 · 8:00 pm Dinner on Fri, Nov 6")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch")
}

// Undo on the Notice that confirmed not prepared prepares the Rice bowl again.
func TestNotPreparedUndoneFromItsNotice(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open("/")
	opensNotPreparedAfter(t, s, "Rice bowl prepared")
	s.SubmitsWith("log-not-prepared", map[string]string{fridaysBowlKind: "skipped"})
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared.")
	s.UndoesFromNotice()
	s.SeesNotice("Not prepared removed from Rice bowl on Fri, Nov 6.")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 2")
}

// The Plan of the Cycle after the weekend puts the frozen Rice bowl in Tuesday's dinner:
// logged not prepared from the Plan page, the bowl won't carry over, so that Plan needs a
// new Plan Proposal.
func TestNotPreparedOnAPrepSessionTheUpcomingPlanCountsOnMarksIt(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	frozenBowl := func(t *testing.T, req agent.Request) map[string]any {
		t.Helper()
		return map[string]any{
			"prep_sessions":      yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-09", "2026-11-10"}, "2026-11-10 dinner"),
			"unslotted_portions": []map[string]any{{"portion_id": idIn(t, req, `Portion (-?\d+): Rice bowl, freezer`), "on": "2026-11-10", "kind": "dinner"}},
		}
	}
	approvesPlanProposal(t, s, frozenBowl, func() { s.OpensCycle(afterWeekend); s.PlansCycle() })
	s.Open("/")
	s.DoesNotSee("What carries over changed")

	s.Open(cyclePath("2026-11-06"))
	opensNotPreparedAfter(t, s, "10 active") // the Rice bowl's row, past the yogurts'
	s.Submits("log-not-prepared")
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared.")
	s.Open("/")
	s.Sees("What carries over changed: plan the next Cycle again")
}

// The not-prepared form posts as htmx and as a plain browser: a Slot left unsaid is
// refused on its field; logged, htmx keeps the sheet open on it, for adding Portions, and
// has the page list the Plan and the kitchen again.
func TestNotPreparedFormPostsAsHTMXAndPlain(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Sat 14:00")
	form := apptest.Form(t, s.HTMXGet(t, fridaysBowlSheet).Body, "log-not-prepared")
	form.Values.Set(fridaysBowlKind, "")
	for _, post := range []apptest.Response{s.PostForm(t, form.Action, form.Values), s.HTMXPostForm(t, form.Action, form.Values)} {
		if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "Say what happened instead.") {
			t.Errorf("a Slot left unsaid answers %d %s", post.StatusCode, apptest.Text(post.Body))
		}
	}
	form.Values.Set(fridaysBowlKind, "skipped")
	got := s.HTMXPostForm(t, form.Action, form.Values)
	if got.Header.Get("HX-Trigger") != "deviation-saved, movement-saved" || !strings.Contains(got.Body, "Rice bowl on Fri, Nov 6 not prepared.") || !strings.Contains(got.Body, "Add Portions") {
		t.Errorf("htmx logging not prepared answers %d %s", got.StatusCode, got.Body)
	}
}

// A swap ate the frozen Rice bowl at Saturday's lunch: the bowls can't be not prepared
// until that swap changes.
func TestNotPreparedIsRefusedWhileASwapAteOneOfItsPortions(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Sat 14:00")
	s.Open(saturdaysLunch)
	s.SubmitsWith("log-swap-portion", map[string]string{"lot": optionFor(t, s.Page().Body, "lot", "Rice bowl × 1 in the freezer")})
	s.SeesNotice("Lunch on Sat, Nov 7 swapped.")
	s.Open(strings.TrimSuffix(fridaysBowlSheet, "/sheet"))
	s.Sees("A swap you reported ate one of its Portions: change that Slot first.")
	form := apptest.Form(t, s.HTMXGet(t, saturdaysLunch+"/sheet").Body, "log-skipped")
	s.PostForm(t, form.Action, form.Values)
	s.Open(strings.TrimSuffix(fridaysBowlSheet, "/sheet"))
	s.DoesNotSee("A swap you reported")
	s.Sees("Log not prepared")
}

// Friday breakfast's yogurt, set out, wasn't: its row on the Plan page logs it not
// prepared, as a Prep Session of a Recipe's does.
func TestASetOutNotPreparedFromThePlanPage(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open(cyclePath("2026-11-06"))
	s.Follows("yogurt Breakfast Not prepared…")
	s.Sees("yogurt on Fri, Nov 6")
	s.Submits("log-not-prepared")
	s.SeesNotice("yogurt on Fri, Nov 6 not prepared.")
	s.Open(cyclePath("2026-11-06"))
	s.Sees("yogurt Breakfast Not prepared")
}

// The Rice bowl left in the fridge was discarded, then the bowls logged not prepared:
// removing the discard brings back no bowl, which was never prepared.
func TestADiscardRemovedBringsBackNoPortionNotPrepared(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	query := s.LinkQuery("Discard Rice bowl in the fridge")
	s.Discards("Discard Rice bowl in the fridge", "1", "")
	s.SeesNotice("Discarded Rice bowl × 1.")
	s.Open(strings.TrimSuffix(fridaysBowlSheet, "/sheet"))
	s.SubmitsWith("log-not-prepared", map[string]string{fridaysBowlKind: "skipped"})
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared.")

	s.Open("/kitchen/portions/movements?" + query)
	s.Follows("The discard")
	s.Submits("remove-discard")
	s.SeesNotice("Discard of Rice bowl removed.")
	s.Open("/kitchen")
	s.DoesNotSee("Rice bowl")
}

// Logged not prepared while the Plan Proposal of the Cycle after the weekend waits, the
// Rice bowls replace it as one change: it names them, not what Friday's dinner
// was instead.
func TestNotPreparedReplacesThePendingPlanProposalByItsName(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	scriptsPlanProposal(t, s, afterWeekendDraftPlan, "A Plan.")
	s.OpensCycle(afterWeekend)
	s.PlansCycle()

	s.Open(strings.TrimSuffix(fridaysBowlSheet, "/sheet"))
	s.SubmitsWith("log-not-prepared", map[string]string{fridaysBowlKind: "skipped"})
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared. The Plan Proposal waiting for you was replaced.")
	s.Open("/runs/2")
	s.Sees("Its Plan Proposal was replaced by Rice bowl on Fri, Nov 6 not prepared.")
}

// Friday breakfast's yogurt, set out, wasn't, and the breakfast was skipped: no yogurt
// was left, so none is taken away, and the Plans after the weekend count on the same as
// before. Nothing awaits a Plan Proposal, and the upcoming Plan isn't marked.
func TestNotPreparedThatTakesNothingAwayMarksNoPlan(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	approvesPlanProposal(t, s, afterWeekendDraftPlan, func() { s.OpensCycle(afterWeekend); s.PlansCycle() })

	s.Open(cyclePath("2026-11-06"))
	s.Follows("yogurt Breakfast Not prepared…")
	s.SubmitsWith("log-not-prepared", map[string]string{"2026-11-06_breakfast_kind": "skipped"})
	s.SeesNotice("yogurt on Fri, Nov 6 not prepared.")
	s.Open("/")
	s.DoesNotSee("awaits a Plan Proposal")
	s.DoesNotSee("What carries over changed")
}

// weekendEatingEveryBowl is weekendDraftPlan with the Rice bowl's third Portion eaten at
// Sunday's dinner, in place of its yogurt, rather than frozen: none is left after
// the weekend.
func weekendEatingEveryBowl(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	d := weekendDraftPlan(t, req)
	sessions := d["prep_sessions"].([]map[string]any)
	sessions[0]["portions"].([]map[string]any)[2] = map[string]any{"location": "fridge", "eat_on": "2026-11-08", "eat_kind": "dinner"}
	d["prep_sessions"] = slices.DeleteFunc(sessions, func(s map[string]any) bool { return s["on"] == "2026-11-08" && s["kind"] == "dinner" })
	return d
}

// The weekend eats every Rice bowl, the last at Sunday's dinner: logged not prepared on
// Saturday, the bowls Sunday counted on are taken away, which awaits a Plan Proposal, but
// none would have carried over, so the Plan after the weekend isn't marked.
func TestNotPreparedThatTakesAwayNothingCarriedOverLeavesTheUpcomingPlan(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesPlanProposal(t, s, weekendEatingEveryBowl, func() { s.OpensCycle(weekend); s.PlansCycle() })
	s.At("Sat 19:00")
	approvesPlanProposal(t, s, afterWeekendDraftPlan, func() { s.OpensCycle(afterWeekend); s.PlansCycle() })

	s.Open(strings.TrimSuffix(fridaysBowlSheet, "/sheet"))
	s.SubmitsWith("log-not-prepared", map[string]string{fridaysBowlKind: "skipped"})
	s.SeesNotice("Rice bowl on Fri, Nov 6 not prepared.")
	s.Open("/")
	s.Sees("1 reported change awaits a Plan Proposal")
	s.DoesNotSee("What carries over changed")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Lunch")
	s.Sees("Nothing planned Dinner")
}
