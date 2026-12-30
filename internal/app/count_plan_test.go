package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// approvesWeekendWithAPendingProposal approves the weekend's Plan and, on Saturday
// evening, plans the Cycle after it, leaving its Plan Proposal, the second
// Run's, pending.
func approvesWeekendWithAPendingProposal(t *testing.T) *apptest.Scenario {
	t.Helper()
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	s.DraftsPlan(afterWeekendPlan, "A Plan.")
	s.OpensCycle(afterWeekend)
	s.PlansCycle()
	return s
}

// Counting down the fridge's Rice bowl, which Sunday's lunch eats, replaces the pending
// Plan Proposal, which names the Count, and leaves the weekend's Plan needing a new one.
func TestCountingDownAPortionASlotNeedsReplacesThePendingPlanProposal(t *testing.T) {
	s := approvesWeekendWithAPendingProposal(t)
	s.CountsPortions("Count Rice bowl in the fridge", "0", "")
	s.SeesNotice("Counted Rice bowl: 0 in the fridge. The Plan Proposal waiting for you was replaced.")
	s.Open("/runs/2")
	s.Sees("Its Plan Proposal was replaced by the Count of Rice bowl in the fridge on Sat, Nov 7.")
	s.Open("/")
	s.Sees("What carried over changed: plan the current Cycle again")
}

// Moving the fridge's Rice bowl, which Sunday's lunch eats, to the freezer replaces the
// pending Plan Proposal, which names the move.
func TestMovingAPortionASlotNeedsReplacesThePendingPlanProposal(t *testing.T) {
	s := approvesWeekendWithAPendingProposal(t)
	s.Moves("Move Rice bowl in the fridge", "1", "freezer", "")
	s.SeesNotice("Moved Rice bowl × 1 to the freezer. The Plan Proposal waiting for you was replaced.")
	s.Open("/runs/2")
	s.Sees("Its Plan Proposal was replaced by the move of Rice bowl to the freezer on Sat, Nov 7.")
}

// With the weekend's Plan approved, counting down or moving lasagne, which neither Plan
// puts in a Slot, nor the freezer's Rice bowl, kept for no Slot, leaves planning as it
// was: the Plan Proposal after the weekend waits, and no Plan needs a new one.
func TestCountingOrMovingAPortionNoSlotNeedsChangesNothingOfPlanning(t *testing.T) {
	s := approvesWeekendWithAPendingProposal(t)
	s.CountsPortions(countLasagne, "2", "")
	s.SeesNotice("Counted lasagne: 2 in the freezer.")
	s.Moves(moveLasagne, "1", "fridge", "")
	s.SeesNotice("Moved lasagne × 1 to the fridge.")
	s.CountsPortions("Count Rice bowl in the freezer", "0", "")
	s.SeesNotice("Counted Rice bowl: 0 in the freezer.")
	s.Open("/runs/2")
	s.DoesNotSee("replaced")
	s.Open("/")
	s.DoesNotSee("plan the current Cycle again")
	s.DoesNotSee("plan the upcoming Cycle again")
}

// Counting down the lasagne only the upcoming Plan eats, on Tuesday's dinner, leaves that
// Plan needing a new Plan Proposal, and the weekend's, which relies on none, as it was.
func TestCountingDownWhatOnlyTheUpcomingPlanEatsMarksIt(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	s.ApprovesPlan(afterWeekend, afterWeekendPlan)

	s.CountsPortions(countLasagne, "0", "")
	s.SeesNotice("Counted lasagne: 0 in the freezer.")
	s.Open("/")
	s.Sees("What carries over changed: plan the upcoming Cycle again")
	s.DoesNotSee("plan the current Cycle again")
	s.Open("/plan/cycles/2")
	s.Sees("What carries over into this Cycle has changed since it was planned. Plan it again.")
}

// Counting a Stock Item down, yogurt the Plans eat, leaves planning as it was: the Plan
// Proposal waits, and no Plan needs a new one.
func TestCountingAStockItemDownLeavesPlanningAsItWas(t *testing.T) {
	s := approvesWeekendWithAPendingProposal(t)
	s.Counts("yogurt", "fridge", "0", "")
	s.Open("/runs/2")
	s.DoesNotSee("replaced")
	s.Open("/")
	s.DoesNotSee("plan the current Cycle again")
}
