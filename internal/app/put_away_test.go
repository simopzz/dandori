package app_test

import (
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// plansFridaySplitting opens friday, plans it as fridayDraftPlan with 100 g of yogurt and
// 400 g of chicken breast, which it adds and no Prep Session uses, split to the freezer,
// and approves it. Its Grocery List buys 150 g of yogurt. Dinner is at 7 pm, so Thursday
// evening's thaw comes before the Delivery's frozen yogurt does.
func plansFridaySplitting(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	s.Open("/profile")
	s.SavesTimesOfDay(apptest.TimesOfDay{Breakfast: "8:00", Lunch: "13:00", Snack: "17:00", Dinner: "19:00"})
	s.AddsIngredient(chicken)
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step {
			d := fridayDraftPlan(t, req)
			d["freezer_splits"] = []map[string]any{
				{"ingredient_id": idIn(t, req, `Ingredient (\d+): yogurt`), "quantity": 100},
				{"ingredient_id": idIn(t, req, `Ingredient (\d+): chicken breast`), "quantity": 400},
			}
			return fakellm.CallTool("check_plan", d)
		}),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply("Rice bowls, and some yogurt frozen."),
	)
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Open("/plan")
	s.Submits("approve")
	s.IsConfirmed("Plan approved.")
}

// At the end of the Delivery's window its Grocery List becomes Stock Items: yogurt in the
// fridge but for the 100 g its freezer split sends to the freezer, and no chicken, which
// the list doesn't buy. Their Movements say delivered. The current Cycle's list stays as
// it arrived, saying "Delivered on" its day, with neither the hint to fill the cart nor
// checkboxes, offering neither marking ordered nor undoing it, which are refused,
// saying why.
func TestTheDeliveryIsPutAwayWhenItArrives(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridaySplitting(t, s)
	s.Follows("Grocery List")
	s.Sees("01 To buy yogurt (150 g)")
	mark := apptest.Form(t, s.Page().Body, "mark-ordered")
	s.Submits("mark-ordered")
	undo := apptest.Form(t, s.Page().Body, "undo-ordered")

	s.At("Thu 20:00")
	s.Open("/kitchen")
	s.Sees("Move lasagne in the fridge yogurt 50 g Count yogurt in the fridge Move yogurt in the fridge")
	s.Sees("Move lasagne in the freezer yogurt 100 g Count yogurt in the freezer Move yogurt in the freezer")
	s.DoesNotSee("Count chicken breast")
	s.Open("/kitchen/movements?location=freezer&ingredient=" + ingredientID(t, s, "yogurt"))
	s.Sees("Delivered 0 g → 100 g Thu, Nov 5 · 8:00 pm")

	s.Open("/plan/cycles/1")
	s.Sees("Delivered on Thu, Nov 5")
	s.DoesNotSee("Never marked ordered")
	s.Follows("Grocery List")
	s.Sees("Delivered on Thu, Nov 5")
	s.Sees("01 To buy yogurt 150 g")
	s.DoesNotSee("Tick each line as you fill the cart.")
	if strings.Contains(s.Page().Body, `type="checkbox"`) {
		t.Error("the Grocery List of a Delivery put away has a checkbox")
	}
	s.DoesNotSee("Mark ordered")
	s.DoesNotSee("Undo ordered")
	const arrived = "The Delivery has arrived: its Grocery List stays as it came."
	refusedWith(t, s.PostForm(t, mark.Action, mark.Values), arrived)
	refusedWith(t, s.PostForm(t, undo.Action, undo.Values), arrived)

	// A replan approved after arrival leaves the list as it arrived.
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply("Rice bowls again."),
	)
	s.Open("/plan/cycles/1")
	s.AsksForChanges("Again.")
	s.Settle()
	s.Open("/plan/cycles/1")
	s.Submits("approve")
	s.IsConfirmed("Plan approved.")
	s.Follows("Grocery List")
	s.Sees("01 To buy yogurt 150 g")
}

// A Delivery has arrived once its window has ended, by the clock, even before it is put
// away: its Cycle and Grocery List say it was delivered, and marking it ordered is
// refused, saying why.
func TestADeliveryHasArrivedByTheClockBeforeItIsPutAway(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridaySplitting(t, s)
	s.Follows("Grocery List")
	mark := apptest.Form(t, s.Page().Body, "mark-ordered")

	// Stands in for a Delivery not put away yet: its stored state stays as it was, though
	// the kitchen is brought up to now.
	s.Exec(t, `
		CREATE FUNCTION keep_from_put_away() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RETURN NULL;
		END $$;
		CREATE TRIGGER keep_from_put_away BEFORE UPDATE ON cycle FOR EACH ROW
			WHEN (OLD.put_away_at IS NULL AND NEW.put_away_at IS NOT NULL) EXECUTE FUNCTION keep_from_put_away();`)
	s.At("Thu 20:00")

	s.Open("/plan/cycles/1")
	s.Sees("Delivered on Thu, Nov 5 Never marked ordered")
	s.DoesNotSee("Tentative")
	s.Follows("Grocery List")
	s.Sees("Delivered on Thu, Nov 5")
	if strings.Contains(s.Page().Body, `type="checkbox"`) {
		t.Error("the Grocery List of a Delivery arrived has a checkbox")
	}
	s.DoesNotSee("Mark ordered")
	refusedWith(t, s.PostForm(t, mark.Action, mark.Values), "The Delivery has arrived: its Grocery List stays as it came.")
}

// A Delivery is put away once, however many beats and requests pass its window's end.
func TestADeliveryIsPutAwayOnce(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridaySplitting(t, s)
	s.At("Thu 19:58")
	s.Open("/kitchen")
	s.DoesNotSee("Count yogurt")
	s.At("Thu 20:00")
	s.Open("/kitchen")
	s.At("Thu 20:01")
	s.Open("/kitchen")
	s.At("Thu 21:30")
	s.Open("/kitchen")
	s.Open("/kitchen/movements?location=fridge&ingredient=" + ingredientID(t, s, "yogurt"))
	s.Sees("Delivered 0 g → 50 g Thu, Nov 5 · 8:00 pm")
	s.DoesNotSee("Delivered 50 g")
}

// A Delivery never marked ordered delivers its Grocery List as the Plan had it at
// arrival, and its Cycle page and list say it was never marked ordered.
func TestADeliveryNeverMarkedOrderedIsPutAwayAllTheSame(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridaySplitting(t, s)
	s.At("Thu 20:05")
	s.Open("/kitchen")
	s.Sees("Move lasagne in the fridge yogurt 50 g")
	s.Open("/plan/cycles/1")
	s.Sees("Delivered on Thu, Nov 5 Never marked ordered")
	s.Follows("Grocery List")
	s.Sees("Delivered on Thu, Nov 5 Never marked ordered")
	s.Sees("01 To buy yogurt 150 g")
}

// A Cycle whose Delivery arrives without a Plan delivers nothing.
func TestACycleWhoseDeliveryArrivesWithoutAPlanDeliversNothing(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(friday)
	s.At("Thu 20:05")
	s.Open("/kitchen")
	s.Sees("rice 800 g")
	s.DoesNotSee("Count yogurt")
	s.Open("/plan/cycles/1")
	s.Sees("Delivered on Thu, Nov 5 Never marked ordered")
}

// A Delivery never marked ordered brings its Grocery List as it stood when it arrived,
// however late the step runs. The clock jumps from Thursday evening to Saturday after
// Sunday's Delivery has arrived, so one step brings in both Friday's lunch, which uses up
// 375 g of rice, and that Delivery: it still fixes the 25 g of rice the page
// showed before.
func TestALatePutAwayTakesTheGroceryListAsItStoodAtArrival(t *testing.T) {
	s := sundayAfterFriday(t, 1.5)
	s.Follows("Grocery List")
	s.Sees("01 To buy rice (25 g) yogurt (250 g)")
	s.At("Sat 20:05")
	s.Open("/plan/cycles/2/grocery-list")
	s.Sees("Delivered on Sat, Nov 7 Never marked ordered")
	s.Sees("01 To buy rice 25 g yogurt 250 g")
}
