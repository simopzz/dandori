package app_test

import (
	"encoding/json"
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

func (k lentKitchen) readyMade() string {
	return k.in("Potatoes with spinach, chickpeas and feta", "Patate con spinaci, ceci e feta")
}

func cyclePathOf(t *testing.T, s *apptest.Scenario, k lentKitchen, deliveryOn string) string {
	t.Helper()
	var id int64
	s.Scan(t, &id, `SELECT id FROM cycle WHERE user_id = $1 AND delivery_on = $2`, k.userID, deliveryOn)
	return fmt.Sprintf("/plan/cycles/%d", id)
}

// proposedNames is the name of what the Cycle's latest Plan Proposal puts in each Slot
// from its first on.
func proposedNames(t *testing.T, s *apptest.Scenario, k lentKitchen, deliveryOn string) map[string]string {
	t.Helper()
	var doc string
	s.Scan(t, &doc, `
		WITH latest AS (
			SELECT p.id FROM plan_proposal p JOIN cycle_run cr ON cr.run_id = p.run_id JOIN cycle c ON c.id = cr.cycle_id
			WHERE p.user_id = $1 AND c.delivery_on = $2 ORDER BY p.id DESC LIMIT 1
		), made AS (
			SELECT pp.id, ps.plan_proposal_id, coalesce(r.name, i.name, d.document->>'name') AS name, pp.eat_on || ' ' || pp.eat_kind AS eaten
			FROM planned_portion pp JOIN prep_session ps ON ps.id = pp.prep_session_id
			LEFT JOIN recipe r ON r.id = ps.recipe_id LEFT JOIN ingredient i ON i.id = ps.ingredient_id
			LEFT JOIN proposal_recipe_draft d ON d.id = ps.draft_id
		)
		SELECT coalesce(json_object_agg(eaten, name), '{}')::text FROM (
			SELECT eaten, name FROM made WHERE plan_proposal_id = (SELECT id FROM latest) AND eaten IS NOT NULL
			UNION ALL
			SELECT k.eat_on || ' ' || k.eat_kind, coalesce(m.name, p.name)
			FROM kept_portion k LEFT JOIN made m ON m.id = k.planned_portion_id LEFT JOIN portion p ON p.id = k.portion_id
			WHERE k.plan_proposal_id = (SELECT id FROM latest)
		) x`, k.userID, deliveryOn)
	names := map[string]string{}
	if err := json.Unmarshal([]byte(doc), &names); err != nil {
		t.Fatal(err)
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
	if has := slices.Contains(slices.Collect(maps.Values(names)), k.readyMade()); has != readyMade {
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
		s.DoesNotSee(k.readyMade())
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		first := proposedNames(t, s, k, upcomingDelivery)
		s.RejectsPlanProposal(k.note())
		second := proposes(t, s, k, upcomingDelivery, upcomingSlots, true)
		differ(t, first, second)
		s.RejectsPlanProposal(k.note())
		third := proposes(t, s, k, upcomingDelivery, upcomingSlots, true)
		differ(t, second, third)
		approvesProposal(s, k)
		s.Open("/recipes")
		s.Sees(k.readyMade())

		// In the library now, it isn't drafted again: the Plan changes another way.
		s.Open(cyclePathOf(t, s, k, upcomingDelivery))
		s.AsksForChanges(k.note())
		run := s.Page().Path
		s.Settle()
		s.Open(run)
		s.DoesNotSee(k.in("is a new Recipe", "è una Ricetta nuova"))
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
		s.Sees(k.readyMade())
	})
}
