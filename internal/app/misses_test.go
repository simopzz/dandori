package app_test

import (
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// Friday under fridayDraftPlan eats yogurt (90 kcal, 15 g protein, its fibre and sugar
// unknown), two Rice bowls at 1.25× (438 kcal, 9 g protein, nothing known of their fibre
// or sugar) and lasagne (620 kcal, 32 g protein, 4 g fibre, 8 g sugar): 1586 kcal, 65 g
// protein, at least 4 g fibre and at least 8 g sugar, against 2024–2376 kcal, at least
// 130 g protein and 30 g fibre, at most 50 g sugar.

// A Plan submitted is stored with its soft misses. The Plan Proposal shows its grid: each
// Slot's Portion, one eaten back to back marked so and a Prep Session's Slot marked prep,
// then each Target's row, its head the unit, bounds and average, then the day's value,
// each miss marked under or over and a floor written "4+"; its soft misses the grid
// doesn't show under it, a Portion left unused linking the Kitchen searched for it; and
// the day open in its panel, with its Slots, the Prep Sessions it holds and its values
// against the Targets.
func TestAPlanProposalShowsItsSoftMissesAndItsDays(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")

	s.Open("/plan")
	s.Sees("Plan Proposal Waiting for you Read the planner's note Friday.")
	s.Sees("Breakfast yogurt in the fridge Lunch Rice bowl eaten back to back cooked Snack lasagne thawed, from the freezer Dinner Rice bowl eaten back to back cooked")
	s.Sees(fridayFit)
	s.Sees("lasagne: 2 of 3 left unused, in the freezer Rice bowl: 1 made for after the Cycle, in the freezer")
	s.Sees("Friday, November 6 Slots yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.Sees("Prep Sessions Rice bowl 3 at 1.25× 25 min · 10 active Ingredients rice 375 g")
	s.Sees("Against your Targets Calories, kcal 2024–2376 1586 under Protein, g ≥ at least 130 65 under " +
		"Fibre, g ≥ at least 30 at least 4 + Sugar, g ≤ at most 50 at least 8 +")

	s.Follows("lasagne: 2 of 3 left unused, in the freezer")
	s.IsAt("/kitchen")
	s.Sees("Search your kitchen Freezer lasagne × 3 Count")
}

// fridayFit are the rows of fridayDraftPlan's Targets in its grid, under targets: each
// names its Target's unit, bounds and average, then gives Friday's value, each more than
// 25% off marked.
const fridayFit = "Calories, kcal 2024–2376 Average 1586 under calories 1586 under " +
	"Protein, g ≥ at least 130 Average 65 under protein 65 under " +
	"Fibre, g ≥ at least 30 Average at least 4 + fibre at least 4 + " +
	"Sugar, g ≤ at most 50 Average at least 8 + sugar at least 8 +"

// Changing the Targets once a Plan Proposal is made leaves what it shows unchanged: it
// keeps the Targets it aimed at.
func TestChangingTheTargetsLeavesAPlanProposalUnchanged(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")
	s.Open("/profile")
	s.SavesTargets(apptest.TargetsFormValues{Kcal: "1500", Protein: "60", Fibre: "3", Sugar: "100", Tolerance: "10"})

	s.Open("/plan")
	s.Sees(fridayFit)
}

// The planner is told the seven days before a Plan Proposal, with what an approved Plan
// put in them.
func TestTheSevenDaysBeforeAPlanProposalShowTheApprovedPlan(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 21:00")

	scriptsPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		eaten := func(kind string) map[string]any {
			return map[string]any{"location": "fridge", "eat_on": "2026-11-07", "eat_kind": kind}
		}
		return map[string]any{"prep_sessions": []map[string]any{{
			"on": "2026-11-07", "kind": "breakfast", "ingredient_id": idIn(t, req, `Ingredient (\d+): yogurt`), "quantity": 150,
			"portions": []map[string]any{eaten("breakfast"), eaten("lunch"), eaten("snack"), eaten("dinner")},
		}}}
	}, "Saturday.")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "6pm", DeliveryTo: "8pm", Ends: "11/07/2026"})
	s.PlansCycle()
	s.Sees("Status Succeeded")
	reqs := s.Model.Requests()
	if p := firstTurn(reqs[len(reqs)-3]); !strings.Contains(p, "- Fri 6 Nov: 1586 kcal, 65 g protein, at least 4 g fibre, at least 8 g sugar") ||
		!strings.Contains(p, "- Thu 5 Nov: no Plan") {
		t.Errorf("the planner isn't told the seven days before:\n%s", p)
	}

	s.OpensUpcomingCycle()
	s.Sees("Saturday, November 7 Slots yogurt")
}

// A day a little under a Target is no soft miss, so its row leaves it unmarked; the
// average missing it is marked. Friday's 65 g of protein is 7% under 70 g.
func TestADayALittleUnderATargetIsUnmarked(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/profile")
	s.SavesTargets(apptest.TargetsFormValues{Kcal: "1600", Protein: "70", Fibre: "30", Sugar: "50", Tolerance: "5"})
	plansFriday(t, s, "Friday.")

	s.Open("/plan")
	s.Sees("Calories, kcal 1520–1680 Average 1586 calories 1586 Protein, g ≥ at least 70 Average 65 under protein 65 Fibre")
	s.Sees("Against your Targets Calories, kcal 1520–1680 1586 Protein, g ≥ at least 70 65 Fibre")
}

// halvesTheRiceBowl edits the Rice bowl to make 4 Portions of its 200 g of rice, not 2:
// 175 kcal and 3.5 g protein a Portion, 219 kcal at 1.25×.
func halvesTheRiceBowl(s *apptest.Scenario) {
	s.Open("/recipes")
	s.Follows("Rice bowl")
	s.Follows("Edit")
	r := riceBowl()
	r.PortionsAsWritten = "4"
	s.PostsRecipeForm(r)
	s.SeesNotice("Saved Rice bowl.")
}

// A pending Plan Proposal keeps the days and soft misses it was judged with when a Recipe
// it prepares is edited: they are what the User weighs approving it.
func TestAPendingPlanProposalKeepsItsVerdictWhenARecipeIsEdited(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")
	halvesTheRiceBowl(s)

	s.Open("/plan")
	s.Sees(fridayFit)
	s.Sees("Lunch Rice bowl eaten back to back cooked")
}

// An approved Plan's days follow an edit to a Recipe it has yet to prepare: editing a
// Recipe changes only what is yet to be recorded.
func TestAnApprovedPlansDaysFollowAnEditedRecipe(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")
	s.Open("/plan")
	s.Submits("approve")
	halvesTheRiceBowl(s)

	s.Open("/plan")
	s.Sees("Calories, kcal 2024–2376 Average 1148 under calories 1148 under Protein, g ≥ at least 130 Average 55 under")
}

// A Plan whose first day another approved Plan fills from breakfast, it from lunch on,
// counts that breakfast in its first day, pending and approved alike: Friday is the
// Friday Plan's yogurt and three Portions of yogurt, 360 kcal.
func TestAPartlyPlannedFirstDayReadsTheSamePendingAndApproved(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 21:00")

	scriptsPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		var portions []map[string]any
		for _, slot := range [][2]string{{"2026-11-06", "lunch"}, {"2026-11-06", "snack"}, {"2026-11-06", "dinner"},
			{"2026-11-07", "breakfast"}, {"2026-11-07", "lunch"}, {"2026-11-07", "snack"}, {"2026-11-07", "dinner"}} {
			portions = append(portions, map[string]any{"location": "fridge", "eat_on": slot[0], "eat_kind": slot[1]})
		}
		return map[string]any{"prep_sessions": []map[string]any{{
			"on": "2026-11-06", "kind": "lunch", "ingredient_id": idIn(t, req, `Ingredient (\d+): yogurt`), "quantity": 150,
			"portions": portions,
		}}}
	}, "Yogurt.")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "10am", DeliveryTo: "12pm", Ends: "11/07/2026"})
	s.PlansCycle()
	s.Sees("Status Succeeded")

	friday := "Friday, November 6, from lunch Slots yogurt"
	s.OpensUpcomingCycle()
	s.Sees(friday)
	s.Sees("Against your Targets Calories, kcal 2024–2376 360 Protein, g ≥ at least 130 60 Fibre")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Sees(friday)
	s.Sees("Against your Targets Calories, kcal 2024–2376 360 Protein, g ≥ at least 130 60 Fibre")
}
