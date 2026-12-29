package app_test

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// afterFriday is a Cycle whose Delivery comes on Friday 6 November between 9 and 10 pm,
// after friday's dinner, ending on Sunday 8: its first Slot is Saturday's breakfast.
var afterFriday = apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "9pm", DeliveryTo: "10pm", Ends: "11/08/2026"}

// Planning the upcoming Cycle, the planner is told what the kitchen will hold at its
// first Slot: what it holds now, less what the current Plan's Prep Sessions use up and
// the Portions without a Slot it eats, with the Portions it prepares and leaves without a
// Slot, by PlannedID.
func TestPlanningTheUpcomingCycleIsToldWhatCarriesOver(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Rice bowls for Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 20:00")

	s.Model.Script(fakellm.Hang())
	s.OpensCycle(afterFriday)
	s.StartsPlanning()
	lastPromptHolds(t, s, []string{
		"What the kitchen will hold at breakfast on Sat 7 Nov, the first Slot to plan",
		"- 425 g rice (Ingredient 1), pantry",
	}, "800 g rice", "don't put them in Slots")
	if n := strings.Count(lastPrompt(t, s), ": Rice bowl, freezer"); n != 1 {
		t.Errorf("the planner is told %d Portions of Rice bowl in the freezer, want the 1 Friday's lunch freezes", n)
	}
	if n := strings.Count(lastPrompt(t, s), ": lasagne, freezer"); n != 2 {
		t.Errorf("the planner is told %d Portions of lasagne, want the 2 Friday's snack leaves", n)
	}
}

// An upcoming Cycle's Plan Proposal putting a Planned Portion in a Slot is approved once
// it is prepared: planned on Thursday, Saturday's dinner eats the Rice bowl Friday's
// lunch freezes, approved after that lunch.
func TestAPlanProposalEatingAPlannedPortionIsApprovedOnceItIsPrepared(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	s.DraftsPlan(apptest.Plan{
		PrepSessions: yogurtSetOut([]string{"2026-11-07", "2026-11-08"}, "2026-11-07 dinner"),
		Portions:     []apptest.PortionInSlot{{Portion: "Rice bowl, freezer", At: "2026-11-07 dinner"}},
	}, "A Plan.")
	s.OpensCycle(afterFriday)
	s.PlansCycle()
	s.Sees("Status Succeeded")

	s.At("Fri 13:05")
	s.OpensUpcomingCycle()
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Sees("Rice bowl 438 kcal · 9 g protein Dinner already in the kitchen")
}

// Rejected once it is prepared, it is told as the kitchen holds it now.
func TestARejectedPlanProposalEatingAPlannedPortionIsToldOnceItIsPrepared(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	s.DraftsPlan(apptest.Plan{
		PrepSessions: yogurtSetOut([]string{"2026-11-07", "2026-11-08"}, "2026-11-07 dinner"),
		Portions:     []apptest.PortionInSlot{{Portion: "Rice bowl, freezer", At: "2026-11-07 dinner"}},
	}, "A Plan.")
	s.OpensCycle(afterFriday)
	s.PlansCycle()

	s.At("Fri 13:05")
	s.Model.Script(fakellm.Reply("I can't."))
	s.OpensUpcomingCycle()
	s.RejectsPlanProposal("No rice.")
	s.Settle()
	_, rejected, _ := strings.Cut(lastPrompt(t, s), "What the rejected one would have eaten")
	if !regexp.MustCompile(`- dinner on Sat 7 Nov: Portion \d+, Rice bowl`).MatchString(rejected) {
		t.Errorf("the planner isn't told the rejected Plan ate the Rice bowl:\n%s", rejected)
	}
}

// The upcoming Cycle's Plan puts the forecast carry-over in Slots before it is prepared:
// planned on Thursday, Saturday's dinner eats the Rice bowl Friday's lunch freezes, which
// Friday evening thaws, and the Plan shows it there.
func TestTheUpcomingPlanPutsAPlannedPortionInASlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	s.ApprovesPlan(afterFriday, apptest.Plan{
		PrepSessions: yogurtSetOut([]string{"2026-11-07", "2026-11-08"}, "2026-11-07 dinner"),
		Portions:     []apptest.PortionInSlot{{Portion: "Rice bowl, freezer", At: "2026-11-07 dinner"}},
	})
	s.OpensUpcomingCycle()
	s.Sees("Rice bowl 438 kcal · 9 g protein Dinner already in the kitchen")

	s.At("Sat 13:05")
	s.Open("/kitchen")
	s.SeesInSection("Fridge", "Rice bowl")
	s.At("Sat 20:05")
	s.Open("/kitchen")
	s.DoesNotSee("Rice bowl")
}

// The planner is told by name a Portion carried over from a Cycle long closed, put in a
// Slot while still a Planned Portion: the Rice bowl Friday's lunch freezes, eaten at the
// next Cycle's last dinner, nine days later. One discarded before then isn't named. It is
// so planning the Cycle after that before its Delivery, or late, when the Cycle that ate
// it has closed too. It is told nothing more than three days before its first Slot's day.
func TestThePlannerIsToldByNameAPortionCarriedOverFromAnEarlierCycle(t *testing.T) {
	t.Parallel()
	const bowl = "- dinner on Sun 15 Nov: Rice bowl"
	for _, tt := range []struct {
		name, at, firstDay, dayBefore string
		discarded                     bool
	}{
		{"before the Delivery", "2026-11-15 12:00", "Fri 13 Nov", "Thu 12 Nov", false},
		{"before the Delivery, discarded", "2026-11-15 12:00", "Fri 13 Nov", "Thu 12 Nov", true},
		{"late", "2026-11-17 09:00", "Sat 14 Nov", "Fri 13 Nov", false},
		{"late, discarded", "2026-11-17 09:00", "Sat 14 Nov", "Fri 13 Nov", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.Counts("yogurt", "", "20000", "")
			approvesFriday(t, s)
			s.At("Thu 20:00")
			var days []string
			for d := 7; d <= 15; d++ {
				days = append(days, fmt.Sprintf("2026-11-%02d", d))
			}
			s.ApprovesPlan(apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "9pm", DeliveryTo: "10pm", Ends: "11/15/2026"}, apptest.Plan{
				PrepSessions: yogurtSetOut(days, "2026-11-15 dinner"),
				Portions:     []apptest.PortionInSlot{{Portion: "Rice bowl, freezer", At: "2026-11-15 dinner"}},
			})
			if tt.discarded {
				s.At("2026-11-08 12:00")
				s.Discards("Discard Rice bowl in the freezer", "1", "")
			}
			s.At("2026-11-15 11:00")
			s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/15/2026", DeliveryFrom: "9pm", DeliveryTo: "10pm", Ends: "11/18/2026"})
			s.At(tt.at)
			s.Model.Script(fakellm.Hang())
			s.Open("/plan/cycles/3/check")
			s.StartsPlanning()
			want, absent := []string{"some maybe still to come:\n- breakfast on " + tt.firstDay + ": yogurt\n"}, []string{"on " + tt.dayBefore + ":"}
			if tt.discarded {
				absent = append(absent, bowl)
			} else {
				want = append(want, bowl)
			}
			lastPromptHolds(t, s, want, absent...)
		})
	}
}

// A Cycle closed early by the next Delivery eats nothing after it: planning that next
// Cycle late, the planner isn't told the closed Plan's Slots since the Delivery as eaten.
func TestThePlannerIsntToldWhatAClosedPlanHadAfterTheNextDelivery(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Fri 21:00")
	s.OpensCycle(closesWeekend)
	s.At("Sun 09:00")
	s.Model.Script(fakellm.Hang())
	s.Open("/plan/cycles/2/check")
	s.StartsPlanning()
	lastPromptHolds(t, s, []string{"- dinner on Fri 6 Nov: Rice bowl\n- breakfast on Sat 7 Nov: yogurt"},
		"- lunch on Sat 7 Nov: yogurt", "- dinner on Sat 7 Nov: yogurt", "- breakfast on Sun 8 Nov: yogurt")
}

// The upcoming Cycle waits its turn: while the current Cycle's Plan Proposal is pending,
// planning it is refused, and once that is decided, here rejected (approving it, needing
// what its Delivery didn't bring, is refused), it can be planned.
func TestPlanningTheUpcomingCycleWaitsForTheCurrentPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Rice bowls for Friday.")
	s.At("Thu 20:00")

	s.OpensCycle(afterFriday)
	check := s.Page().Path
	s.StartsPlanning()
	if s.Page().StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("planning the upcoming Cycle while the current one's Plan Proposal is pending = %d, want %d", s.Page().StatusCode, http.StatusUnprocessableEntity)
	}
	s.Sees("Another planning Run is going, or a Plan Proposal is waiting for you.")

	s.Open("/plan/cycles/1")
	s.RejectsPlanProposal("")
	s.Model.Script(fakellm.Hang())
	s.Open(check)
	s.StartsPlanning()
	s.Sees("Status Going")
}

// afterWeekend is a Cycle whose Delivery comes on Sunday 8 November between 9 and 10 pm,
// after weekend's last dinner, ending on Tuesday 10.
var afterWeekend = apptest.CycleFormValues{DeliveryOn: "11/08/2026", DeliveryFrom: "9pm", DeliveryTo: "10pm", Ends: "11/10/2026"}

// afterWeekendPlan is a Plan of afterWeekend: the first lasagne at Tuesday's dinner, and
// yogurt at every other Slot it plans.
var afterWeekendPlan = apptest.Plan{
	PrepSessions: yogurtSetOut([]string{"2026-11-09", "2026-11-10"}, "2026-11-10 dinner"),
	Portions:     []apptest.PortionInSlot{{Portion: "lasagne", At: "2026-11-10 dinner"}},
}

// sundayReplan is a Plan of weekend from Sunday's breakfast: its Rice bowl at lunch
// again, the first lasagne at dinner when `takesLasagne`, and yogurt at every other Slot.
func sundayReplan(takesLasagne bool) apptest.Plan {
	kept := []apptest.PortionInSlot{{Portion: "Rice bowl, fridge", At: "2026-11-08 lunch"}}
	except := []string{"2026-11-08 lunch"}
	if takesLasagne {
		kept = append(kept, apptest.PortionInSlot{Portion: "lasagne", At: "2026-11-08 dinner"})
		except = append(except, "2026-11-08 dinner")
	}
	return apptest.Plan{PrepSessions: yogurtSetOut([]string{"2026-11-08"}, except...), Portions: kept}
}

// replansSunday plans weekend and then afterWeekend, and on Saturday night, before
// Sunday's Slots and after Saturday's, replans weekend as sundayReplan(`takesLasagne`).
func replansSunday(t *testing.T, takesLasagne bool) *apptest.Scenario {
	t.Helper()
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	s.ApprovesPlan(afterWeekend, afterWeekendPlan)
	s.Open("/")
	s.Sees("Order the next Delivery")
	s.DoesNotSee("Plan again")

	s.At("Sat 20:30")
	s.DraftsPlan(sundayReplan(takesLasagne), "Sunday again.")
	s.Open("/plan/cycles/1")
	s.AsksForChanges("Something else on Sunday.")
	s.Settle()
	s.Open("/plan/cycles/1")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	return s
}

// A replan of the current Cycle that takes the lasagne the upcoming Plan puts in a Slot
// leaves that Plan out of date: Today and its page say to plan it again, and its Grocery
// List warns beside Mark ordered, which still works. A rejected Plan Proposal leaves it
// so; planning it again, with no Kitchen Check nor Planning Note, and approving
// clears it.
func TestACurrentReplanTakingWhatCarriesOverLeavesTheUpcomingPlanOutOfDate(t *testing.T) {
	s := replansSunday(t, true)
	s.Sees("Out of date") // on the link to the upcoming Cycle

	s.Open("/")
	s.Sees("What carries over changed: plan the next Cycle again")
	s.DoesNotSee("Order the next Delivery")
	s.Open("/plan/cycles/2")
	s.Sees("What carries over into this Cycle has changed since it was planned. Plan it again.")
	s.Open("/plan/cycles/2/grocery-list")
	s.Sees("This list follows a Plan that is out of date")
	s.Submits("mark-ordered")
	s.SeesNotice("Delivery marked ordered.")
	s.DoesNotSee("out of date")
	s.Submits("undo-ordered")

	s.DraftsPlan(afterWeekendPlan, "Another lasagne.")
	s.Open("/plan/cycles/2")
	s.SubmitsWith("plan-again-note", map[string]string{"note": "Keep the lasagne."})
	s.IsAt("/runs/4")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from breakfast on Mon 9 Nov on.", "because what carries over into the Cycle changed", "<note>\nKeep the lasagne.\n</note>"})
	s.Open("/")
	s.DoesNotSee("plan the next Cycle again") // a Plan Proposal is waiting
	s.Open("/plan/cycles/2")
	s.RejectsPlanProposal("")
	s.Sees("Plan it again.")

	s.DraftsPlan(afterWeekendPlan, "Another lasagne.")
	s.Open("/")
	s.Submits("plan-again-2")
	s.IsAt("/runs/5")
	s.Settle()
	s.Open("/plan/cycles/2")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.DoesNotSee("Out of date")
	s.Open("/")
	s.Sees("Order the next Delivery")
	s.DoesNotSee("Plan again")
	s.Open("/plan/cycles/2/grocery-list")
	s.DoesNotSee("out of date")
	if got := s.PostForm(t, "/plan/cycles/2/again", nil); got.StatusCode != http.StatusNotFound {
		t.Errorf("planning again a Plan that needs no new Plan Proposal = %d, want %d", got.StatusCode, http.StatusNotFound)
	}
}

// A replan of the current Cycle that changes nothing that carries over leaves the
// upcoming Plan as it is.
func TestACurrentReplanLeavingWhatCarriesOverMarksNothing(t *testing.T) {
	s := replansSunday(t, false)
	s.DoesNotSee("Out of date")
	s.Open("/")
	s.Sees("Order the next Delivery")
	s.DoesNotSee("Plan again")
	s.Open("/plan/cycles/2")
	s.DoesNotSee("Plan it again.")
	s.Open("/plan/cycles/2/grocery-list")
	s.DoesNotSee("out of date")
}

// Out of date when its Delivery arrives, the Plan stays so as the current Cycle's, until
// planned again from the first Slot still to come.
func TestAPlanOutOfDateStaysSoOnceItsDeliveryArrives(t *testing.T) {
	s := replansSunday(t, true)
	s.At("Mon 21:00")
	s.Open("/")
	s.Sees("What carried over changed: plan the current Cycle again")

	s.DraftsPlan(apptest.Plan{PrepSessions: yogurtSetOut([]string{"2026-11-10"})}, "Yogurt on Tuesday.")
	s.Submits("plan-again-2")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from breakfast on Tue 10 Nov on."})
	s.Open("/plan/cycles/2")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.DoesNotSee("Plan it again.")
	s.Open("/")
	s.DoesNotSee("plan the current Cycle again")
}

// Once every Slot of a Cycle has passed there is nothing left to plan again, so its Plan
// out of date is no longer said to be.
func TestAPlanOutOfDateIsntToPlanAgainOnceItsSlotsHavePassed(t *testing.T) {
	s := replansSunday(t, true)
	s.At("2026-11-10 21:00")
	s.Open("/")
	s.DoesNotSee("plan the current Cycle again")
	s.DoesNotSee("Plan again")
	s.Open("/plan/cycles/2")
	s.DoesNotSee("Plan it again.")
}
