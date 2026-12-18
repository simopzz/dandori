package app_test

import (
	"testing"

	"github.com/mxschmitt/playwright-go"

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
	s.Sees("Next · breakfast · in 1 h @ 8:00 am yogurt set out 150 g")
	s.Sees("8:00 am yogurt Breakfast · set out 150 g")
	s.Sees("1:00 pm Rice bowl Lunch · start at 12:35 pm")
	s.Sees("5:00 pm lasagne Snack · already in the kitchen")
	s.Sees("8:00 pm Rice bowl Dinner · from lunch, in the fridge")
	s.DoesNotSee("preparing")
}

// A Slot whose Prep Session cooks only for later still says when to start it and opens to
// the Prep Session: Friday's dinner eats yogurt while a Rice bowl is cooked for
// the freezer.
func TestATodaySlotCookingForLaterSaysWhenToStart(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(friday, apptest.Plan{PrepSessions: append(yogurtSetOut([]string{"2026-11-06"}),
		apptest.PrepSession{At: "2026-11-06 dinner", Recipe: "Rice bowl", Size: 1, Portions: []apptest.PlannedPortion{portion("freezer", ""), portion("freezer", "")}},
	)})

	s.At("Fri 19:40")
	s.Open("/")
	s.Sees("Now · preparing for 8:00 pm @ 8:00 pm Rice bowl For dinner at 8:00 pm · 25 min Open the steps")
	s.Sees("8:00 pm yogurt Dinner · set out 150 g Rice bowl start at 7:35 pm Report a change: dinner")
	s.Follows("Rice bowl start at 7:35 pm")
	s.Sees("Rice bowl Back to Today 2 at 1× · 25 min · 10 active")
}

// A dish's row opens its steps in one press all day: while it is prepared, at its Slot,
// and once the Slot has passed.
func TestATodaySlotOpensItsStepsAllDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	for _, at := range []struct{ time, row string }{
		{"Fri 07:00", "1:00 pm Rice bowl Lunch · start at 12:35 pm"},
		{"Fri 12:40", "1:00 pm Rice bowl Lunch · start at 12:35 pm"},
		{"Fri 13:10", "1:00 pm Rice bowl Lunch · start at 12:35 pm"},
		{"Fri 21:00", "1:00 pm Rice bowl Lunch · start at 12:35 pm assumed"},
	} {
		s.At(at.time)
		s.Open("/")
		s.Follows(at.row)
		s.Sees("Steps")
		s.Sees("Rinse the rice. Cook it.")
	}
}

// With two Prep Sessions at a Slot, the dish eaten there and the longer one, for the
// freezer, each say their own start and open their own steps.
func TestATodaySlotWithTwoPrepSessionsSaysWhenToStartEach(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	stew := riceBowl()
	stew.Name, stew.TotalMinutes = "Rice stew", "90"
	s.WritesRecipe(stew)
	s.ApprovesPlan(friday, apptest.Plan{PrepSessions: append(yogurtSetOut([]string{"2026-11-06"}, "2026-11-06 dinner"),
		apptest.PrepSession{At: "2026-11-06 dinner", Recipe: "Rice bowl", Size: 1, Portions: []apptest.PlannedPortion{portion("fridge", "2026-11-06 dinner"), portion("freezer", "")}},
		apptest.PrepSession{At: "2026-11-06 dinner", Recipe: "Rice stew", Size: 1, Portions: []apptest.PlannedPortion{portion("freezer", ""), portion("freezer", "")}},
	)})

	s.At("Fri 07:00")
	s.Open("/")
	s.Sees("8:00 pm Rice bowl Dinner · start at 7:35 pm Rice stew start at 6:30 pm")
	s.Follows("8:00 pm Rice bowl Dinner · start at 7:35 pm")
	s.Sees("Rice bowl Back to Today 2 at 1×")
	s.Open("/")
	s.Follows("Rice stew start at 6:30 pm")
	s.Sees("Rice stew Back to Today 2 at 1×")

	s.At("Fri 21:00")
	s.Open("/")
	s.Follows("Report a change: dinner")
	s.Sees("Assumed Used rice 400 g Portions Rice bowl: 2 prepared, 1 eaten, 1 kept; Rice stew: 2 prepared, 2 kept Rice bowl not prepared… Rice stew not prepared…")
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
	s.Sees("Now · breakfast @ 12:20 pm yogurt")
	s.DoesNotSee("preparing")
	s.At("Fri 12:35")
	s.Open("/")
	s.Sees("Now · preparing for 1:00 pm @ 1:00 pm Rice bowl For lunch at 1:00 pm · 25 min")
	s.Sees("12:20 pm yogurt Breakfast · set out 150 g")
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
	s.Sees("5:00 pm lasagne Snack · not in the kitchen")
	s.DoesNotSee("already in the kitchen")
}

// Today's main path in a browser: the lunch being prepared, set large with the way to its
// Prep Session, and its Slot's row on the board, opening the same, whose sheet lists its
// Ingredients and steps, with a link to the Recipe.
func TestBrowserOpensTodaysPrepSession(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 12:40")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	b.SeesInTurn(t, "NOW · PREPARING FOR 1:00 PM", "1:00 pm", "Rice bowl", "Open the steps", "Rice bowl", "Lunch · start at 12:35 pm")

	if err := b.Locator("a[data-sheet=prep-session]", playwright.PageLocatorOptions{HasText: "start at 12:35 pm"}).Click(); err != nil {
		t.Fatalf("open the lunch's Prep Session: %v", err)
	}
	sheet := b.Locator("#prep-session")
	if err := playwright.NewPlaywrightAssertions().Locator(sheet).ToContainText("rice 375 g"); err != nil {
		t.Errorf("the Prep Session's sheet doesn't list its rice scaled: %v", err)
	}
	b.Shot(t, "today-prep-session")
	if err := sheet.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "The Recipe as written"}).Click(); err != nil {
		t.Fatalf("follow the link to the Recipe: %v", err)
	}
	b.IsAt(t, "/recipes/1")
	b.SeesInTurn(t, "Steps", "Rinse the rice.", "Cook it.")
}
