package app_test

import (
	"slices"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// yogurtSetOut is Prep Sessions of 150 g of yogurt, set out at each Slot of `days` except
// those in `except`, written as "2026-11-07 lunch", each eaten at its Slot.
func yogurtSetOut(days []string, except ...string) []apptest.PrepSession {
	var sessions []apptest.PrepSession
	for _, day := range days {
		for _, kind := range []string{"breakfast", "lunch", "snack", "dinner"} {
			at := day + " " + kind
			if slices.Contains(except, at) {
				continue
			}
			sessions = append(sessions, apptest.PrepSession{At: at, Ingredient: "yogurt", Quantity: 150, Portions: []apptest.PlannedPortion{portion("fridge", at)}})
		}
	}
	return sessions
}

// Counting a Portion Lot down keeps the Portion the Plan puts in a Slot: of the three
// lasagne, Friday's snack is filled by one, so counting down to one keeps it, and the
// snack eats it.
func TestCountingPortionsDownKeepsTheOneFillingASlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.CountsPortions(countLasagne, "1", "")
	s.SeesNotice("Counted lasagne: 1 in the freezer.")
	s.At("Fri 17:05")
	s.Open("/kitchen")
	s.DoesNotSee("lasagne")
}

// A Plan with a freezer split still keeps the Portion it puts in a Slot: friday's Plan
// splits chicken breast to the freezer, and counting the lasagne down to one keeps the
// one the snack eats.
func TestCountingPortionsDownKeepsTheOneFillingASlotWithAFreezerSplit(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayWithFreezerSplit(s)
	s.ApprovesPlanProposal()

	s.CountsPortions(countLasagne, "1", "")
	s.SeesNotice("Counted lasagne: 1 in the freezer.")
	s.At("Fri 17:05")
	s.Open("/kitchen")
	s.DoesNotSee("lasagne")
}

// Among Portions that each fill a Slot, counting down takes the one with the latest: with
// the three lasagne at Friday's lunch, snack and dinner, counting down to two takes
// dinner's, so by the snack none is left.
func TestCountingPortionsDownTakesTheLatestSlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(friday, apptest.Plan{
		PrepSessions: yogurtSetOut([]string{"2026-11-06"}, "2026-11-06 lunch", "2026-11-06 snack", "2026-11-06 dinner"),
		Portions: []apptest.PortionInSlot{
			{Portion: "lasagne", At: "2026-11-06 lunch"}, {Portion: "lasagne", At: "2026-11-06 snack"}, {Portion: "lasagne", At: "2026-11-06 dinner"},
		},
	})

	s.CountsPortions(countLasagne, "2", "")
	s.SeesNotice("Counted lasagne: 2 in the freezer.")
	s.At("Fri 17:05")
	s.Open("/kitchen")
	s.DoesNotSee("lasagne")
}

// A Portion the upcoming Cycle's Plan puts in a Slot has one: on Friday evening, with
// friday current, the two lasagne its snack left are counted down to one, which keeps the
// one Saturday's lunch eats.
func TestCountingPortionsDownKeepsTheOneTheUpcomingPlanPlaces(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	s.ApprovesPlan(afterFriday, saturdaysLasagne)

	s.At("Fri 18:00")
	s.CountsPortions(countLasagne, "1", "")
	s.SeesNotice("Counted lasagne: 1 in the freezer.")
	s.At("Sat 13:05")
	s.Open("/kitchen")
	s.DoesNotSee("lasagne")
}

// A Planned Portion a replan moves to a later Slot is eaten there, not at the Slot first
// planned: the Rice bowl Friday's dinner prepared for Sunday's lunch, moved on Saturday
// to Sunday's dinner, is still in the fridge after lunch and eaten at dinner.
func TestAPortionAReplanMovesIsEatenAtItsNewSlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(weekend, weekendPlan)

	s.At("Sat 10:00")
	s.Open("/plan")
	s.DraftsPlan(apptest.Plan{
		PrepSessions: yogurtSetOut([]string{"2026-11-07", "2026-11-08"}, "2026-11-07 breakfast", "2026-11-08 dinner"),
		Portions:     []apptest.PortionInSlot{{Portion: "Rice bowl, fridge", At: "2026-11-08 dinner"}},
	}, "A Plan.")
	s.AsksForChanges("The Rice bowl at Sunday's dinner.")
	s.Settle()
	s.ApprovesPlanProposal()

	s.At("Sun 13:05")
	s.Open("/kitchen")
	s.SeesInSection("Fridge", "Rice bowl")
	s.At("Sun 20:05")
	s.Open("/kitchen")
	s.DoesNotSeeInSection("Fridge", "Rice bowl")
	s.SeesInSection("Freezer", "Rice bowl")
}
