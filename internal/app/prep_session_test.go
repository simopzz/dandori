package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// friedRice is written for four Portions, of 400 g rice and three eggs.
func friedRice() apptest.RecipeFormValues {
	r := riceBowl()
	r.Name, r.PortionsAsWritten, r.Steps = "Fried rice", "4", []string{"Cook 400 g of rice.", "Fry it with the eggs."}
	r.Ingredients = append(r.Ingredients, apptest.RecipeIngredientFormValues{IngredientFormValues: apptest.IngredientFormValues{Name: "egg"}, Quantity: "3"})
	r.Ingredients[0].Quantity = "400"
	return r
}

// plannerCookingFriedRice approves Friday's lunch cooking Fried rice for lunch, dinner
// and the freezer, each Portion at `size`, and for `more` Portions besides, beside
// fridayPlan's yogurt and lasagne.
func plannerCookingFriedRice(t *testing.T, size float64, more ...apptest.PlannedPortion) *apptest.Scenario {
	t.Helper()
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/ingredients")
	s.AddsIngredient(egg)
	s.WritesRecipe(friedRice())
	s.ApprovesPlan(friday, apptest.Plan{Portions: fridayPlan.Portions, PrepSessions: []apptest.PrepSession{
		fridayPlan.PrepSessions[0],
		{At: "2026-11-06 lunch", Recipe: "Fried rice", Size: size, Portions: append([]apptest.PlannedPortion{
			portion("fridge", "2026-11-06 lunch"), portion("fridge", "2026-11-06 dinner"), portion("freezer", ""),
		}, more...)},
	}})
	return s
}

// Today's button opens the Prep Session, not the Recipe: its Ingredients scaled to three
// Portions at 1¼ of a Recipe written for four, the eggs whole, and its steps as written,
// saying so. Once prepared, it can be logged not prepared from there, and then keeps
// its sheet.
func TestTodayOpensThePrepSessionScaledToThePlan(t *testing.T) {
	s := plannerCookingFriedRice(t, 1.25)

	s.At("Fri 12:40")
	s.Open("/")
	s.Follows("Open the steps")
	s.Sees("Fried rice Back to Today 3 at 1.25× · 25 min · 10 active")
	s.Sees("rice 375 g egg 3 pieces")
	s.Sees("Steps as written for 4 Portions Cook 400 g of rice. Fry it with the eggs.")
	s.Sees("Eaten later After the Cycle In the freezer")
	s.Follows("The Recipe as written")
	s.IsAt("/recipes/2")
	s.Sees("rice 400 g")

	s.DoesNotSee("Not prepared…")

	s.At("Fri 13:05")
	s.Open("/")
	s.Follows("Open the steps")
	s.Sees("rice 375 g egg 3 pieces")
	s.IsAt("/plan/prep-sessions/2")
	s.Follows("Not prepared…")
	s.SubmitsWith("log-not-prepared", map[string]string{"2026-11-06_lunch_kind": "skipped"})
	s.Open("/plan/prep-sessions/2")
	s.Sees("Fried rice not prepared")
	s.Sees("rice 375 g egg 3 pieces")
	s.DoesNotSee("Not prepared…")
}

// The Cycle page's day panel lists the Prep Session as one row opening the same sheet;
// four Portions at 1× of a Recipe written for four need no note on the steps.
func TestTheCyclePageOpensThePrepSession(t *testing.T) {
	s := plannerCookingFriedRice(t, 1, portion("freezer", ""))

	s.Open("/plan/cycles/1?day=2026-11-06")
	s.DoesNotSee("Ingredients rice")
	s.Follows("Fried rice 4 at 1×")
	s.Sees("rice 400 g egg 3 pieces")
	s.Sees("Steps Cook 400 g of rice.")
	s.DoesNotSee("as written for")
}
