package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// kitchenWithFrozenRice is ada's kitchen with friday approved as approvesFriday does, and
// 600 g of the pantry's rice moved to the freezer on Thursday morning: of the 375 g
// Friday's lunch needs, the pantry holds 200 g, so 175 g is thawed on Thursday evening,
// with the lasagne filling the snack.
func kitchenWithFrozenRice(t *testing.T) *apptest.Scenario {
	t.Helper()
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 09:00")
	s.Moves("Move rice in the pantry", "600", "freezer", "")
	return s
}

// After the previous day's dinner, the Kitchen page shows the frozen food the next day
// needs in the fridge, each with its Movement saying thawed.
func TestTheEveningBeforeThawsIntoTheFridge(t *testing.T) {
	s := kitchenWithFrozenRice(t)
	s.At("Thu 19:59")
	s.Open("/kitchen")
	s.Sees("Freezer lasagne × 3")
	s.DoesNotSee("Count rice in the fridge")
	s.At("Thu 20:05")
	s.Open("/kitchen")
	s.Sees("Fridge lasagne × 1")
	s.Sees("Freezer lasagne × 2")
	s.Sees("rice 175 g")
	s.Open("/kitchen/movements?location=fridge&ingredient=" + ingredientID(t, s, "rice"))
	s.Sees("Thawed 0 g → 175 g Thu, Nov 5 · 8:00 pm")
	s.Open("/kitchen/movements?location=freezer&ingredient=" + ingredientID(t, s, "rice"))
	s.Sees("Thawed 600 g → 425 g Thu, Nov 5 · 8:00 pm")
	s.Open("/kitchen")
	s.Follows("lasagne")
	s.Sees("lasagne · Fridge")
	s.Sees("Movements Thawed 0 → 1 Thu, Nov 5 · 8:00 pm")
}

// Through the day Today lists tonight's thaws, what, how much and the Slot each is for:
// worked out on the kitchen as it holds now, and once dinner has passed, those made. With
// no Plan for the day after, it lists none.
func TestTodayListsTonightsThaws(t *testing.T) {
	s := kitchenWithFrozenRice(t)
	const tonight = "8:00 pm Out of the freezer tonight rice 175 g, for lunch tomorrow 8:00 pm Out of the freezer tonight lasagne, for snack tomorrow"
	s.Open("/")
	s.Sees(tonight)
	s.At("Thu 21:00")
	s.Open("/")
	s.Sees(tonight)
	s.At("Fri 09:00")
	s.Open("/")
	s.DoesNotSee("Out of the freezer tonight")
}

// On the current Cycle's last evening the thaw is from the upcoming Cycle's Plan, before
// its Delivery arrives: friday ends on Friday, and afterFriday's Plan keeps a lasagne for
// Saturday's lunch, which Friday evening thaws and Today lists that day.
func TestTheLastEveningThawsForTheUpcomingCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	approvesPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		return map[string]any{
			"prep_sessions":      yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-07", "2026-11-08"}, "2026-11-07 lunch"),
			"unslotted_portions": []map[string]any{{"portion_id": idIn(t, req, `Portion (\d+): lasagne`), "on": "2026-11-07", "kind": "lunch"}},
		}
	}, func() { s.OpensCycle(afterFriday); s.PlansCycle() })

	s.At("Fri 18:00") // the snack ate the lasagne Thursday thawed
	s.Open("/")
	s.Sees("Out of the freezer tonight lasagne, for lunch tomorrow")
	s.At("Fri 20:05")
	s.Open("/kitchen")
	s.Sees("Fridge lasagne × 1")
	s.Sees("Freezer lasagne × 1")
}

// The Plan's day panel lists what its evening thaws for the next day: an Ingredient a
// Prep Session needs out of the freezer, how much, and the Slot it is for, as Today does.
func TestThePlanListsEachEveningsThaws(t *testing.T) {
	s := kitchenWithFrozenRice(t)
	s.Open("/plan?day=2026-11-05")
	s.Sees("Thaw tonight rice 175 g for lunch tomorrow lasagne for snack tomorrow")
}

// The current Cycle's last day lists what its evening thaws for the upcoming Cycle's
// first: friday's Plan page shows Friday evening's thaw of the lasagne afterFriday's Plan
// keeps for Saturday's lunch.
func TestThePlansLastDayListsTheUpcomingCyclesThaws(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	approvesPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		return map[string]any{
			"prep_sessions":      yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-07", "2026-11-08"}, "2026-11-07 lunch"),
			"unslotted_portions": []map[string]any{{"portion_id": idIn(t, req, `Portion (\d+): lasagne`), "on": "2026-11-07", "kind": "lunch"}},
		}
	}, func() { s.OpensCycle(afterFriday); s.PlansCycle() })

	s.At("Fri 18:00")
	s.Open("/plan?day=2026-11-06")
	s.Sees("Thaw tonight lasagne for lunch tomorrow")
}

// plansFridayFreezingYogurt plans friday with dinner at 9 pm, after its Delivery: its
// Grocery List buys 150 g of yogurt, sends 100 g of it to the freezer at put-away and
// sets it out at Friday's breakfast, and it keeps a lasagne from the freezer for
// Thursday's dinner, the Delivery's day.
func plansFridayFreezingYogurt(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	s.Open("/profile")
	s.SavesSlotTimes(apptest.SlotTimesFormValues{Breakfast: "8:00", Lunch: "13:00", Snack: "17:00", Dinner: "21:00"})
	scriptsPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		d := fridayDraftPlan(t, req)
		d["freezer_splits"] = []map[string]any{{"ingredient_id": idIn(t, req, `Ingredient (\d+): yogurt`), "quantity": 100}}
		d["unslotted_portions"] = append(d["unslotted_portions"].([]map[string]any), map[string]any{"portion_id": idsIn(t, req, `Portion (\d+): lasagne`)[1], "on": "2026-11-05", "kind": "dinner"})
		return d
	}, "Rice bowls, and some yogurt frozen.")
	s.OpensCycle(friday)
	s.PlansCycle()
}

// A pending Plan Proposal lists the thaws of what its Delivery brings and splits to the
// freezer: Thursday evening, after the Delivery, thaws the 100 g of yogurt the fridge
// lacks for Friday's breakfast.
func TestAPlanProposalThawsWhatItsDeliveryFreezes(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayFreezingYogurt(t, s)
	s.Open("/plan?day=2026-11-05")
	s.Sees("Thaw tonight yogurt 100 g for breakfast tomorrow")
}

// A Portion eaten on the Delivery's day is thawed the evening before the Cycle's first
// day, and its cell is marked thawed all the same, on the Plan Proposal and on the Plan.
func TestTheDeliverysDayMarksAPortionThawedTheEveningBefore(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayFreezingYogurt(t, s)
	s.Open("/plan")
	s.Sees("Dinner lasagne thawed, from the freezer Rice bowl")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Open("/plan")
	s.Sees("Dinner lasagne thawed, from the freezer Rice bowl")
}
