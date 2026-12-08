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
	fromLunch := func(t *testing.T, req agent.Request) map[string]any {
		return map[string]any{"prep_sessions": yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-06", "2026-11-07", "2026-11-08"}, "2026-11-06 breakfast")}
	}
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
	scriptsPlanProposal(t, s, weekendDraftPlan, "Rice bowls.")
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

	// Standing in for a Plan Proposal that planned around the skipped lunch.
	skips(s, sundaysLunch)
	s.Exec(t, `UPDATE planned_portion SET eat_on = NULL, eat_kind = NULL WHERE eat_on = '2026-11-08' AND eat_kind = 'lunch'`)
	s.Exec(t, `UPDATE deviation SET awaits_cycle_id = NULL`)
	s.Open("/plan")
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
	proposes := func() string {
		t.Helper()
		scriptsPlanProposal(t, s, weekendDraftPlan, "Rice bowls.")
		s.Open("/plan")
		s.Follows("Plan the Cycle")
		s.PlansCycle()
		return s.Page().Path
	}
	for _, step := range []struct{ form, notice, replacedBy string }{
		{"log-meal-out", "Meal Out logged for dinner on Fri, Nov 6.", "by the Meal Out on Fri, Nov 6, dinner"},
		{"log-skipped", "Dinner on Fri, Nov 6 skipped.", "by the skipped Slot on Fri, Nov 6, dinner"},
		{"remove-deviation", "Reported change removed from dinner on Fri, Nov 6.", "by removing the skipped Slot on Fri, Nov 6, dinner"},
	} {
		run := proposes()
		s.Open(fridaysDinner)
		s.Submits(step.form)
		s.SeesNotice(step.notice + " The Plan Proposal waiting for you was replaced.")
		s.DoesNotSee("Rice bowls.")
		s.Sees("Plan the Cycle")
		s.Open(run)
		s.Sees("Replaced")
		s.Sees("Its Plan Proposal was replaced " + step.replacedBy + ".")
	}

	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	proposes()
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
			s.OpensCycle(later)
			form, action := "log-skipped", tt.on
			if tt.on == between {
				// Logged in a Cycle dropped since, so it is there only to remove.
				s.Exec(t, `INSERT INTO deviation (user_id, slot_on, slot_kind, kind, logged_at) SELECT user_id, '2026-11-10', 'lunch', 'skipped', now() FROM cycle LIMIT 1`)
				form = "remove-deviation"
			}
			s.Model.Script(fakellm.Hang())
			s.Open("/plan/cycles/" + tt.planned + "/check")
			s.StartsPlanning()
			run := s.Page().Path
			s.Open(action)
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
