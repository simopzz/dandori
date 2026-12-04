package app_test

import (
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// Today shows each of the day's Slots with its time, the Portion filling it and where it
// comes from: the yogurt set out at breakfast, the Rice bowl cooked then at lunch and
// eaten again at dinner from the fridge, and the lasagne already in the kitchen.
func TestTodayShowsEachSlotsPortionAndWhereItComesFrom(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 07:00")
	s.Open("/")
	s.Sees("8:00 am Next · breakfast · in 1 h yogurt set out 150 g yogurt")
	s.Sees("8:00 am Breakfast yogurt · set out 150 g yogurt")
	s.Sees("1:00 pm Lunch Rice bowl · cooked then · start at 12:35 pm")
	s.Sees("5:00 pm Snack lasagne · already in the kitchen")
	s.Sees("8:00 pm Dinner Rice bowl · from lunch, in the fridge")
	s.DoesNotSee("preparing")
}

// Opened, a Prep Session of a Recipe lists its Ingredients scaled to it, each with where
// it is taken from, and links to the Recipe for its steps.
func TestTodaysPrepSessionOpensToItsIngredientsAndRecipe(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 07:00")
	s.Open("/")
	s.Sees("Rice bowl rice 375 g in the pantry The Recipe's steps")
	s.Follows("The Recipe's steps")
	s.Sees("Rinse the rice. Cook it.")

	s.At("Fri 13:05") // lunch is now: its Prep Session took the rice
	s.Open("/")
	s.Sees("Rice bowl rice 375 g The Recipe's steps")
	s.DoesNotSee("not in the kitchen")
}

// A Slot whose Prep Session cooks only for later still says when to start it and opens to
// its Ingredients: Friday's dinner eats yogurt while a Rice bowl is cooked for
// the freezer.
func TestATodaySlotCookingForLaterSaysWhenToStart(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		sessions := yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-06"})
		sessions = append(sessions, map[string]any{"on": "2026-11-06", "kind": "dinner", "recipe_id": idIn(t, req, `Recipe (\d+): Rice bowl`), "size": 1,
			"portions": []map[string]any{{"location": "freezer"}, {"location": "freezer"}}})
		return map[string]any{"prep_sessions": sessions}
	}, func() { s.OpensCycle(friday); s.PlansCycle() })

	s.At("Fri 19:40")
	s.Open("/")
	s.Sees("8:00 pm Now · preparing for dinner Rice bowl For dinner at 8:00 pm · 25 min Open the steps")
	s.Sees("8:00 pm Dinner yogurt · set out 150 g yogurt · start at 7:35 pm Rice bowl rice 200 g in the pantry")
}

// From a Prep Session's start time until its Slot's, Today sets its Slot's time large,
// being prepared, also while another Slot is now: with breakfast at 12:20, lunch's Rice
// bowl starts at 12:35 while breakfast is now.
func TestTodaySaysToStartPreparingFromTheStartTimeToTheSlots(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/profile")
	s.SavesSlotTimes(apptest.SlotTimesFormValues{Breakfast: "12:20", Lunch: "13:00", Snack: "17:00", Dinner: "20:00"})
	approvesFriday(t, s)

	s.At("Fri 12:34")
	s.Open("/")
	s.Sees("12:20 pm Now · breakfast yogurt")
	s.DoesNotSee("preparing")
	s.At("Fri 12:35")
	s.Open("/")
	s.Sees("1:00 pm Now · preparing for lunch Rice bowl For lunch at 1:00 pm · 25 min")
	s.Sees("12:20 pm Breakfast yogurt · set out 150 g yogurt")
	s.At("Fri 13:00")
	s.Open("/")
	s.DoesNotSee("preparing")
}

// A Slot whose Portion the kitchen no longer holds says so: the lasagne counted away
// isn't in the kitchen for the snack.
func TestATodaySlotWhosePortionWasCountedAwayIsNotInTheKitchen(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.CountsPortions(countLasagne, "0", "")
	s.At("Fri 07:00")
	s.Open("/")
	s.Sees("5:00 pm Snack lasagne · not in the kitchen")
	s.DoesNotSee("already in the kitchen")
}

// Today's main path in a browser: the lunch being prepared, set large with the way to its
// Recipe's steps, and its Slot on the board, opening to its Ingredients and where each is
// taken from, with a link to the Recipe.
func TestBrowserOpensTodaysPrepSession(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 12:40")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	b.SeesInTurn(t, "1:00 pm", "NOW · PREPARING FOR LUNCH", "Rice bowl", "Open the steps", "Lunch", "Rice bowl · cooked then · start at 12:35 pm")

	expect := playwright.NewPlaywrightAssertions()
	pantry := b.GetByText("in the pantry")
	if err := expect.Locator(pantry).Not().ToBeVisible(); err != nil {
		t.Errorf("the Prep Session's Ingredients show before it is opened: %v", err)
	}
	if err := b.Locator("summary", playwright.PageLocatorOptions{HasText: "cooked then"}).Click(); err != nil {
		t.Fatalf("open the lunch's Slot: %v", err)
	}
	if err := expect.Locator(pantry).ToBeVisible(); err != nil {
		t.Errorf("opened, the lunch's Slot doesn't show where the rice is taken from: %v", err)
	}
	b.Shot(t, "today-prep-session")
	if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: "The Recipe's steps"}).Click(); err != nil {
		t.Fatalf("follow the link to the Recipe: %v", err)
	}
	b.IsAt(t, "/recipes/1")
	b.SeesInTurn(t, "Steps", "Rinse the rice.", "Cook it.")
}
