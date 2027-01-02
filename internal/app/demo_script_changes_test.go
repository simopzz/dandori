package app_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

const (
	currentDelivery  = "2026-11-22"
	upcomingDelivery = "2026-11-29"
	// upcomingSlots run from Sunday's lunch to Saturday's dinner.
	upcomingSlots = 27
)

func (k lentKitchen) readyMadeName() string {
	return k.in("Potatoes with spinach, chickpeas and feta", "Patate con spinaci, ceci e feta")
}

func cyclePathOf(t *testing.T, s *apptest.Scenario, k lentKitchen, deliveryOn string) string {
	t.Helper()
	var id int64
	s.Scan(t, &id, `SELECT id FROM cycle WHERE user_id = $1 AND delivery_on = $2`, k.userID, deliveryOn)
	return fmt.Sprintf("/plan/cycles/%d", id)
}

// proposedNames is the name of what the Cycle's latest Plan Proposal puts in each Slot.
func proposedNames(t *testing.T, s *apptest.Scenario, k lentKitchen, deliveryOn string) map[string]string {
	t.Helper()
	names := map[string]string{}
	for _, p := range latestProposal(t, s.Harness, k.userID, deliveryOn, "") {
		if p.Eaten != "" {
			names[p.Eaten] = p.Name
		}
	}
	return names
}

// proposes waits for the Run going, checks that its Plan Proposal fills `slots` Slots,
// and holds the ready-made Recipe or doesn't, and is the names it proposes.
func proposes(t *testing.T, s *apptest.Scenario, k lentKitchen, deliveryOn string, slots int, readyMade bool) map[string]string {
	t.Helper()
	s.Settle()
	s.Open(cyclePathOf(t, s, k, deliveryOn))
	apptest.Form(t, s.Page().Body, "approve")
	names := proposedNames(t, s, k, deliveryOn)
	if len(names) != slots {
		t.Errorf("the Plan Proposal fills %d Slots, want %d: %v", len(names), slots, names)
	}
	if has := slices.Contains(slices.Collect(maps.Values(names)), k.readyMadeName()); has != readyMade {
		t.Errorf("the Plan Proposal has the ready-made Recipe: %t, want %t: %v", has, readyMade, names)
	}
	return names
}

func differ(t *testing.T, was, is map[string]string) {
	t.Helper()
	if maps.Equal(was, is) {
		t.Errorf("the new Plan Proposal is the one before again: %v", is)
	}
}

func approvesProposal(s *apptest.Scenario, k lentKitchen) {
	s.Submits("approve")
	s.SeesNotice(k.in("Plan approved.", "Piano approvato."))
}

func (k lentKitchen) note() string {
	return k.in("Something else, please.", "Qualcos'altro, per favore.")
}

func TestTheDemoScriptPlansTheUpcomingCycleFromTheLibraryAfterAMealOut(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		aroundFridaysDinner(t, s, k) // replaces next week's Plan Proposal, rejecting nothing
		approvesProposal(s, k)
		s.Open(cyclePathOf(t, s, k, upcomingDelivery) + "/check")
		s.StartsPlanning()
		proposes(t, s, k, upcomingDelivery, upcomingSlots, false)
		approvesProposal(s, k)
	})
}

func TestRejectingTheUpcomingPlanProposalBringsTheReadyMadeRecipe(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		s.Open("/recipes")
		s.DoesNotSee(k.readyMadeName())
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		first := proposedNames(t, s, k, upcomingDelivery)
		s.RejectsPlanProposal(k.note())
		second := proposes(t, s, k, upcomingDelivery, upcomingSlots, true)
		differ(t, first, second)
		s.RejectsPlanProposal(k.note())
		third := proposes(t, s, k, upcomingDelivery, upcomingSlots, true)
		differ(t, second, third)
		s.Sees(k.in(
			"Potatoes with spinach, chickpeas and feta is a new Recipe: approving the Plan adds it to the Recipe Library.",
			"Ricetta nuova: patate con spinaci, ceci e feta. Approvando il Piano entra nel Ricettario."))
		approvesProposal(s, k)
		s.Open("/recipes")
		s.Sees(k.readyMadeName())

		// In the library now, it isn't drafted again: the Plan changes another way.
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.AsksForChanges(k.note())
		run := s.Page().Path
		s.Settle()
		s.Open(run)
		s.DoesNotSee(k.in("is a new Recipe", "Ricetta nuova:"))
		differ(t, third, proposes(t, s, k, upcomingDelivery, upcomingSlots, true))
	})
}

func TestRejectingTheUpcomingPlanProposalWithNoNoteBringsTheReadyMadeRecipeOncePlannedAgain(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		first := proposedNames(t, s, k, upcomingDelivery)
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.RejectsPlanProposal("")
		s.Open(cyclePathOf(t, s, k, upcomingDelivery) + "/check")
		s.StartsPlanning()
		differ(t, first, proposes(t, s, k, upcomingDelivery, upcomingSlots, true))
	})
}

func TestTheReadyMadeRecipeIsLeftOutWhenTheProfileExcludesAFoodInIt(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		s.Open("/profile")
		s.SavesDietaryRestrictions("", k.in("spinach", "spinaci"))
		first := proposedNames(t, s, k, upcomingDelivery)
		for range 3 {
			s.Open(cyclePathOf(t, s, k, upcomingDelivery))
			s.RejectsPlanProposal(k.note())
			next := proposes(t, s, k, upcomingDelivery, upcomingSlots, false)
			differ(t, first, next)
			first = next
		}
	})
}

// Monday's Meal Out still awaits a Plan, so what comes before its approval is a repair,
// notes or not.
func TestAskingForChangesToTheCurrentPlanBringsTheReadyMadeRecipeAndARepairDoesNot(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.RejectsPlanProposal("") // one Plan Proposal is pending at a time
		s.Open(cyclePathOf(t, s, k, currentDelivery))
		s.SubmitsWith("plan-around-it-note", map[string]string{"note": k.note()})
		slots := len(slotsToCome())
		repaired := proposes(t, s, k, currentDelivery, slots, false)
		for range 3 {
			s.RejectsPlanProposal(k.note())
			again := proposes(t, s, k, currentDelivery, slots, false)
			differ(t, repaired, again)
			repaired = again
		}
		approvesProposal(s, k)

		s.Open(cyclePathOf(t, s, k, currentDelivery))
		s.AsksForChanges(k.note())
		changed := proposes(t, s, k, currentDelivery, slots, true)
		differ(t, repaired, changed)
		s.RejectsPlanProposal(k.note())
		again := proposes(t, s, k, currentDelivery, slots, true)
		differ(t, changed, again)
		differ(t, repaired, again)
		approvesProposal(s, k)
		s.Open("/recipes")
		s.Sees(k.readyMadeName())
	})
}

// The Meal Out replaces the second Plan Proposal, but the first stays rejected.
func TestARejectionStandsOnceTheNextPlanProposalIsReplaced(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		rejected := proposedNames(t, s, k, upcomingDelivery)
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.RejectsPlanProposal(k.note())
		s.Settle()
		aroundFridaysDinner(t, s, k)
		approvesProposal(s, k)
		s.Open(cyclePathOf(t, s, k, upcomingDelivery) + "/check")
		s.StartsPlanning()
		differ(t, rejected, proposes(t, s, k, upcomingDelivery, upcomingSlots, true))
	})
}

// Friday's Meal Out changes what carries over into the approved Plan, which planning
// again repairs from the library: rejecting that is asking for another.
func TestRejectingTheUpcomingPlanPlannedAgainBringsTheReadyMadeRecipe(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		approvesProposal(s, k)
		aroundFridaysDinner(t, s, k)
		approvesProposal(s, k)
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.Submits("plan-again")
		again := proposes(t, s, k, upcomingDelivery, upcomingSlots, false)
		s.RejectsPlanProposal(k.note())
		differ(t, again, proposes(t, s, k, upcomingDelivery, upcomingSlots, true))
	})
}
