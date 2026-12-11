package app_test

import (
	"net/http"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// skips logs the Slot whose Deviation page is `path` as skipped.
func skips(s *apptest.Scenario, path string) {
	s.Open(path)
	s.Submits("log-skipped")
}

// weekendYogurt drafts a Plan of weekend that sets out yogurt at every Slot but `except`,
// each a day and a kind.
func weekendYogurt(except ...string) func(*testing.T, agent.Request) map[string]any {
	return func(t *testing.T, req agent.Request) map[string]any {
		return map[string]any{"prep_sessions": yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-06", "2026-11-07", "2026-11-08"}, except...)}
	}
}

// plansAround submits Plan around it on the Plan page, with the model scripted to propose
// `draftPlan`, and waits for its planning Run.
func plansAround(t *testing.T, s *apptest.Scenario, draftPlan func(*testing.T, agent.Request) map[string]any) {
	t.Helper()
	scriptsPlanProposal(t, s, draftPlan, "Around it.")
	s.Open("/plan")
	s.Submits("plan-around-it")
	s.Settle()
	s.Open("/plan")
	s.Sees("Around it.")
}

// The planner is told the Deviations on the Slots it plans, a Meal Out with its values.
// check_plan refuses a draft filling or preparing at one, and counts the Meal Out in the
// day's values.
func TestThePlannerIsToldTheDeviationsAndCantFillTheirSlots(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(weekend)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	skips(s, sundaysLunch)
	around := weekendYogurt("2026-11-06 dinner", "2026-11-08 lunch")
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", weekendDraftPlan(t, req)) }),
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", around(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 2}),
		fakellm.Reply("Yogurt, around your dinner out."),
	)
	s.Open("/plan")
	s.Follows("Plan the Cycle")
	s.PlansCycle()
	s.Sees("Status Succeeded")
	firstPromptHolds(t, s, "Deviations on the Slots to plan: leave these Slots empty, and prepare nothing at them.\n"+
		"- dinner on Fri 6 Nov: Meal Out, 1000 kcal, ", "- lunch on Sun 8 Nov: skipped\n")
	s.Sees("slot-with-deviation: Rice bowl is prepared at dinner on Fri 6 Nov, which has a Deviation (Meal Out): prepare nothing there")
	s.Sees("slot-with-deviation: Rice bowl is eaten at dinner on Fri 6 Nov, which has a Deviation (Meal Out): leave it empty")
	s.Sees("slot-with-deviation: Rice bowl is eaten at lunch on Sun 8 Nov, which has a Deviation (skipped): leave it empty")
	s.Sees("Draft 2 keeps every hard rule.")
	s.Sees("- Fri 6 Nov: 1270 kcal") // three yogurts of 90 kcal, and the Meal Out
	s.Sees("- Sun 8 Nov: 270 kcal")
}

// A planning Run is told the Deviations before its first Slot too, a Meal Out counted in
// its day, and the Portion a Deviation freed, to put in a Slot again.
func TestThePlannerIsToldPastDeviationsAndTheFreedPortion(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.Open("/plan/slots/2026-11-06/lunch/deviation")
	s.Submits("log-meal-out")
	skips(s, sundaysLunch)
	s.At("Sat 09:00")
	plansAround(t, s, func(t *testing.T, req agent.Request) map[string]any {
		d := weekendYogurt("2026-11-06 breakfast", "2026-11-06 lunch", "2026-11-06 snack", "2026-11-06 dinner", "2026-11-07 breakfast", "2026-11-07 dinner", "2026-11-08 lunch")(t, req)
		d["unslotted_portions"] = []map[string]any{{"portion_id": idIn(t, req, `Portion (-?\d+): Rice bowl, fridge`), "on": "2026-11-07", "kind": "dinner"}}
		return d
	})
	lastPromptHolds(t, s, []string{
		"- Fri 6 Nov: 1530 kcal", // two yogurts of 90 kcal, the Rice bowl's 350 and the Meal Out
		"Deviations before the first Slot to plan, counted in their days already:\n- lunch on Fri 6 Nov: Meal Out, 1000 kcal, ",
	})
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.At("Sat 20:05")
	s.Open("/kitchen")
	s.DoesNotSeeInSection("Fridge", "Rice bowl")
}

// Planned around, the Cycle's last Slot stays the Plan Proposal's to leave empty: once
// its Deviation is removed, what the Plan replaced had there doesn't come back.
func TestThePlanReplacedDoesntComeBackAtTheLastSlot(t *testing.T) {
	const sundaysDinner = "/plan/slots/2026-11-08/dinner/deviation"
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	skips(s, sundaysDinner)
	plansAround(t, s, weekendYogurt("2026-11-08 dinner"))
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Open(sundaysDinner)
	s.Submits("remove-deviation")
	s.Sees("1 reported change awaits a Plan Proposal.")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Dinner")
}

// A Plan Proposal starting at a Slot with a Deviation can be approved until its first
// Slot to fill: planned around tonight's dinner out, until tomorrow's breakfast.
func TestAPlanProposalStartingAtADeviationIsApprovedUntilItsFirstSlotToFill(t *testing.T) {
	friday := []string{"2026-11-06 breakfast", "2026-11-06 lunch", "2026-11-06 snack", "2026-11-06 dinner"}
	for _, tt := range []struct {
		at       string
		approved bool
	}{{"Fri 21:00", true}, {"Sat 08:00", false}} {
		t.Run(tt.at, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.Counts("yogurt", "", "5000", "")
			approvesWeekend(t, s)
			s.At("Fri 19:00")
			s.Open(fridaysDinner)
			s.Submits("log-meal-out")
			plansAround(t, s, weekendYogurt(friday...))
			s.At(tt.at)
			s.Open("/plan")
			s.Submits("approve")
			if !tt.approved {
				s.Sees("This Plan Proposal starts at a Slot that has passed")
				return
			}
			s.SeesNotice("Plan approved.")
			s.DoesNotSee("awaits a Plan Proposal")
		})
	}
}

// With a Deviation on every Slot of the Cycle, Plan around it proposes a Plan that fills
// none of them; approved, nothing awaits any more, and a day skipped whole eats 0.
func TestPlanningAroundADeviationOnEverySlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	for _, kind := range []string{"breakfast", "lunch", "snack", "dinner"} {
		skips(s, "/plan/slots/2026-11-06/"+kind+"/deviation")
	}
	plansAround(t, s, func(*testing.T, agent.Request) map[string]any {
		return map[string]any{"prep_sessions": []map[string]any{}}
	})
	s.Sees("Calories, kcal 2024–2376 Average 0 under calories 0")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.DoesNotSee("await a Plan Proposal")
	s.Sees("Calories, kcal 2024–2376 Average 0 under calories 0")
	s.Open("/")
	s.DoesNotSee("await a Plan Proposal")
}

// A Deviation the Plan relied on awaits a Plan Proposal: the Cycle's page, Today and the
// Grocery List say so. Plan around it starts a planning Run with no Planning Note; a
// rejection without one leaves the Deviations awaiting, and approving clears them.
func TestReportedChangesAwaitAPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.Sees("Changes reported 1 reported change awaits a Plan Proposal.")
	s.DoesNotSee("Ask for changes")
	skips(s, sundaysLunch)
	s.Sees("2 reported changes await a Plan Proposal.")
	s.Open("/")
	s.Sees("2 reported changes await a Plan Proposal for the next Cycle Plan around it")
	s.DoesNotSee("Order the next Delivery")
	s.Open("/plan/cycles/1/grocery-list")
	s.Sees("This list follows a Plan that is out of date")
	var runs int
	s.Scan(t, &runs, `SELECT count(*) FROM run`)
	if runs != 1 {
		t.Errorf("logging Deviations leaves %d Runs, want only the one that planned the Cycle", runs)
	}

	s.At("Fri 12:00")
	s.Open("/")
	s.Sees("2 reported changes await a Plan Proposal Plan around it")
	fromLunch := weekendYogurt("2026-11-06 breakfast", "2026-11-06 dinner", "2026-11-08 lunch")
	s.Open("/kitchen")
	s.Counts("yogurt", "fridge", "5000", "")
	scriptsPlanProposal(t, s, fromLunch, "Yogurt, around your dinner out.")
	s.Open("/plan")
	s.Submits("plan-around-it")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from lunch on Fri 6 Nov on.", "because the user reported changes to their meals"}, "<note>")
	s.Open("/plan")
	s.Sees("Yogurt, around your dinner out.")
	s.DoesNotSee("reported changes await")
	s.RejectsPlanProposal("")
	s.Sees("2 reported changes await a Plan Proposal.")
	s.Sees("Plan around it")

	scriptsPlanProposal(t, s, fromLunch, "Yogurt again.")
	s.Open("/")
	s.Submits("plan-around-it-1")
	s.Settle()
	s.Open("/plan")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.DoesNotSee("await")
	s.Sees("Ask for changes")
	s.Open("/")
	s.DoesNotSee("await a Plan Proposal")
	if got := s.PostForm(t, "/plan/cycles/1/changes", nil); got.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("asking for changes with no note and nothing awaiting = %d, want %d", got.StatusCode, http.StatusUnprocessableEntity)
	}
}

// A Deviation on a Slot no Plan fills awaits nothing, and still doesn't once the Cycle
// is planned.
func TestADeviationThePlanDoesntRelyOnAwaitsNothing(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(weekend)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.DoesNotSee("awaits a Plan Proposal")
	scriptsPlanProposal(t, s, weekendYogurt("2026-11-06 dinner"), "Yogurt.")
	s.Follows("Plan the Cycle")
	s.PlansCycle()
	s.Open("/plan")
	s.Submits("approve")
	s.DoesNotSee("awaits a Plan Proposal")
	s.Open("/")
	s.DoesNotSee("awaits a Plan Proposal")
}

// Changed, a Deviation still awaits as one; removed before a Plan Proposal, it awaits no
// more, its Slot given back. Removed once the Plan leaves its Slot empty, the removal
// awaits one, until the Slot is marked again.
func TestChangingAndRemovingAReportedChange(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	skips(s, fridaysDinner)
	s.Sees("1 reported change awaits a Plan Proposal.")
	s.Open(fridaysDinner)
	s.Submits("remove-deviation")
	s.DoesNotSee("awaits a Plan Proposal")

	skips(s, sundaysLunch)
	plansAround(t, s, weekendYogurt("2026-11-08 lunch"))
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.DoesNotSee("awaits a Plan Proposal")
	s.Open(sundaysLunch)
	s.Submits("remove-deviation")
	s.Sees("1 reported change awaits a Plan Proposal.")
	skips(s, sundaysLunch)
	s.DoesNotSee("awaits a Plan Proposal")
}

// A Deviation replaces the pending Plan Proposal, whose Run names it, and so does
// changing or removing one; saved again as it stands, it changes nothing.
func TestADeviationReplacesThePendingPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(weekend)
	s.Open("/plan")
	proposes := func(except ...string) string {
		t.Helper()
		scriptsPlanProposal(t, s, weekendYogurt(except...), "Only yogurt.")
		s.Open("/plan")
		s.Follows("Plan the Cycle")
		s.PlansCycle()
		return s.Page().Path
	}
	const dinner = "2026-11-06 dinner"
	for _, step := range []struct {
		except                   []string
		form, notice, replacedBy string
	}{
		{nil, "log-meal-out", "Meal Out logged for dinner on Fri, Nov 6.", "by the Meal Out on Fri, Nov 6, dinner"},
		{[]string{dinner}, "log-skipped", "Dinner on Fri, Nov 6 skipped.", "by the skipped Slot on Fri, Nov 6, dinner"},
		{[]string{dinner}, "remove-deviation", "Reported change removed from dinner on Fri, Nov 6.", "by removing the skipped Slot on Fri, Nov 6, dinner"},
	} {
		run := proposes(step.except...)
		s.Open(fridaysDinner)
		s.Submits(step.form)
		s.SeesNotice(step.notice + " The Plan Proposal waiting for you was replaced.")
		s.DoesNotSee("Only yogurt.")
		s.Sees("Plan the Cycle")
		s.Open(run)
		s.Sees("Replaced")
		s.Sees("Its Plan Proposal was replaced " + step.replacedBy + ".")
	}

	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	proposes(dinner)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.Sees("Waiting for you")
}

// A Deviation on the current Cycle ends what is pending or going on either Cycle, one on
// the upcoming Cycle only the upcoming one's, and one between Cycles neither.
func TestADeviationEndsPlanningByItsCycle(t *testing.T) {
	const (
		current  = sundaysLunch
		upcoming = "/plan/slots/2026-11-12/lunch/deviation"
		between  = "/plan/slots/2026-11-10/lunch/deviation"
	)
	later := apptest.CycleFormValues{DeliveryOn: "11/11/2026", DeliveryFrom: "6pm", DeliveryTo: "8pm", Ends: "11/13/2026"}
	for _, tt := range []struct {
		name          string
		planned, on   string
		wantCancelled bool
	}{
		{"on the current Cycle, its own", "1", current, true},
		{"on the current Cycle, the upcoming one's", "2", current, true},
		{"on the upcoming Cycle, its own", "2", upcoming, true},
		{"on the upcoming Cycle, the current one's", "1", upcoming, false},
		{"between Cycles, the current one's", "1", between, false},
		{"between Cycles, the upcoming one's", "2", between, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.OpensCycle(weekend)
			s.At("Fri 12:00")
			form := "log-skipped"
			if tt.on == between {
				// Logged in a Cycle dropped since, so it is there only to remove.
				s.OpensCycle(afterWeekend)
				skips(s, between)
				s.DropsCycle()
				form = "remove-deviation"
			}
			s.OpensCycle(later)
			upcomingCheck := s.Page().Path
			s.Model.Script(fakellm.Hang())
			if tt.planned == "2" {
				s.Open(upcomingCheck)
			} else {
				s.Open("/plan/cycles/1/check")
			}
			s.StartsPlanning()
			run := s.Page().Path
			s.Open(tt.on)
			s.Submits(form)
			s.Open(run)
			if !tt.wantCancelled {
				s.Sees("Status Going")
				return
			}
			s.Sees("Status Cancelled")
			s.Sees("It was cancelled by the skipped Slot on ")
		})
	}
}

// A Deviation in the current Cycle that takes a Prep Session whose Portions would carry
// over leaves the upcoming Plan out of date too.
func TestADeviationChangingWhatCarriesOverLeavesTheUpcomingPlanOutOfDate(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Fri 12:00")
	approvesPlanProposal(t, s, afterWeekendDraftPlan, func() { s.OpensCycle(afterWeekend); s.PlansCycle() })
	s.Open("/plan/slots/2026-11-07/lunch/deviation") // a yogurt set out and eaten there
	s.Submits("log-skipped")
	s.DoesNotSee("Out of date")

	s.Open(fridaysDinner) // cooks the Rice bowl the freezer would hold
	s.Submits("log-meal-out")
	s.Sees("Out of date")
	s.Open("/")
	s.Sees("2 reported changes await a Plan Proposal Plan around it")
	s.Sees("What carries over changed: plan the next Cycle again")

	// Both on one Cycle: each says so, with the one action.
	s.Open("/plan/slots/2026-11-10/lunch/deviation")
	s.Submits("log-skipped")
	s.Sees("What carries over into this Cycle has changed since it was planned.")
	s.Sees("1 reported change awaits a Plan Proposal.")
	s.Sees("Plan around it")
	s.DoesNotSee("Plan again")
}

// A planned Cycle the next one's Delivery leaves no Slot of still shows its page.
func TestAPlannedCycleLeftNoSlotShowsItsPage(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Thu 20:30")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "6am", DeliveryTo: "7am", Ends: "11/09/2026"})
	s.Open("/plan/cycles/1")
	s.Sees("Cycle · Thu, Nov 5 – ")
}
