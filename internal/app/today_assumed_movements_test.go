package app_test

import (
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// todaySinceThursday lists what was assumed from Thursday 5 November on, however often
// Today was opened since.
const todaySinceThursday = "/?since=1793836800"

// Once a day's Slots pass, the board stamps each assumed, with what Dandori assumed there
// in the sheet its pencil opens, and "Since you last looked" lists what the board doesn't
// show: Thursday evening's thaw of the lasagne. Thursday's Delivery isn't there: the
// put-away list shows it.
func TestTodayListsWhatWasAssumedByDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 21:00")
	s.Open("/")
	s.Sees("Since you last looked Thursday, November 5 Out of the freezer: lasagne Dinner 8:00 pm for tomorrow lasagne × 1 Thawed in the fridge")
	s.DoesNotSee("Friday, November 6")
	s.Sees("8:00 am yogurt Breakfast assumed")
	s.Sees("1:00 pm Rice bowl Lunch assumed")
	s.Sees("5:00 pm lasagne Snack assumed")
	s.Sees("8:00 pm Rice bowl Dinner · from lunch, in the fridge")
	s.DoesNotSee("Delivered")
	for _, c := range []struct{ slot, assumed string }{
		{"breakfast", "Assumed Used yogurt 150 g Portions 1 prepared, 1 eaten Not prepared…"},
		{"lunch", "Assumed Used rice 375 g Portions 3 prepared, 1 eaten, 2 kept Not prepared…"},
		{"snack", "Assumed Portions 1 eaten"},
	} {
		s.Open("/")
		s.Follows("Report a change: " + c.slot)
		s.Sees(c.assumed)
	}
}

func TestASlotToComeHasNothingAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 09:00")
	s.Open("/")
	s.Follows("Report a change: lunch")
	s.DoesNotSee("Assumed")
}

// Friday's snack ate a lasagne from the freezer. A Meal Out logged there leaves it
// uneaten, and it is all that was assumed there.
func TestASlotWithNothingLeftAssumedDoesNotSayAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 18:00")
	s.Open("/")
	s.Follows("Report a change: snack")
	s.Sees("Assumed Portions 1 eaten")
	s.Submits("log-meal-out")
	s.Follows("Change what you reported: snack")
	s.Sees("Meal Out · 1000 kcal")
	s.DoesNotSee("Assumed")
}

// Friday's breakfast ate a lasagne before the next Cycle's Delivery arrived, with no Plan
// yet. With a Meal Out logged there, no Plan fills any of Friday's Slots.
func TestTodayWithNoPlanListsWhatWasAssumedToday(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(friday, fridayFromTheFreezer)
	s.At("Thu 21:00")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "9am", DeliveryTo: "10am", Ends: "11/08/2026"})
	s.At("Fri 11:00")
	s.Open("/")
	s.Follows("Report a change: breakfast")
	s.Submits("log-meal-out")
	s.Open("/")
	s.Sees("No Plan yet")
	s.SeesInSection("Since you last looked", "Friday, November 6 Meal Out · 1000 kcal Breakfast 8:00 am")
}

// Visiting again lists only what was assumed since, and the day's own stays on the board:
// on Friday afternoon Thursday's thaw is gone, also on a reload.
func TestTodayListsWhatWasAssumedSinceTheLastVisit(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 09:00")
	s.Open("/")
	s.Sees("Out of the freezer: lasagne")
	s.At("Fri 14:00")
	for range 2 { // the second a reload
		s.Open("/")
		s.DoesNotSee("Thursday, November 5")
		s.DoesNotSee("Since you last looked")
		s.Sees("8:00 am yogurt Breakfast assumed")
	}
}

// After three days without a visit, the two before are listed and today's are on the
// board: the Cycle from Thursday's Delivery to Sunday sets out yogurt at every Slot.
func TestTodayListsEveryDayAssumedWhileAway(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(weekend, apptest.Plan{PrepSessions: yogurtSetOut([]string{"2026-11-06", "2026-11-07", "2026-11-08"})})

	s.At("Thu 21:00")
	s.Open("/")
	s.DoesNotSee("Since you last looked")
	s.At("Sun 21:00")
	s.Open("/")
	s.Sees("Since you last looked Friday, November 6 yogurt prepared, 1 eaten Breakfast 8:00 am")
	s.Sees("Saturday, November 7 yogurt prepared, 1 eaten Breakfast")
	s.DoesNotSee("Sunday, November 8")
	s.Sees("8:00 am yogurt Breakfast assumed")
}

// Each Movement listed links to its Stock Item or Portion Lot on the Kitchen page.
func TestWhatTodayListsAsAssumedLinksToTheKitchen(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	followsAssumed := func(name string, past ...string) { // past links of the same name
		t.Helper()
		rest := s.Page().Body
		for _, p := range past {
			_, after, ok := strings.Cut(rest, p)
			if !ok {
				t.Fatalf("Today doesn't show %q", p)
			}
			rest = after
		}
		s.Open(apptest.Link(t, rest, name))
	}

	s.At("Fri 09:00")
	s.Open("/")
	followsAssumed("lasagne", "Since you last looked")
	s.Sees("lasagne · Fridge")
	s.Sees("Movements Thawed 0 → 1 Thu, Nov 5 · 8:00 pm")
	s.At("Sat 09:00")
	s.Open(todaySinceThursday)
	followsAssumed("rice", "Rice bowl prepared")
	s.Sees("rice · Pantry 425 g")
	s.Sees("Pantry Fridge Freezer Used up 800 g → 425 g Fri, Nov 6 · 1:00 pm")
	s.Open(todaySinceThursday)
	followsAssumed("Rice bowl", "Rice bowl prepared", "Used up") // the two prepared in the fridge, both eaten since
	s.Sees("Rice bowl · Fridge")
	s.Sees("Prepared 0 → 2 Fri, Nov 6 · 1:00 pm")
	s.Open(todaySinceThursday)
	followsAssumed("lasagne", "lasagne eaten") // eaten at the snack: its Lot holds none, yet shows its last stretch
	s.Sees("lasagne · Fridge")
	s.Sees("Movements Eaten 1 → 0")
	s.Sees("Thawed 0 → 1 Thu, Nov 5 · 8:00 pm")
}

// In a browser, a Slot that has passed opens its steps from its row, and what was assumed
// from its pencil, in the sheet that reports a change; the row then shows it, its steps
// still a press away.
func TestBrowserASlotPassedOpensItsStepsAndWhatWasAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 18:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")

	expect := playwright.NewPlaywrightAssertions()
	lunch := b.Locator("#today-plan .row-split").Nth(1)
	steps, report := b.Locator("#prep-session:modal"), b.Locator("#slot-deviation:modal")
	opensSteps := func() {
		t.Helper()
		if err := lunch.Locator(".board-link").Click(); err != nil {
			t.Fatalf("press the lunch's row: %v", err)
		}
		if err := expect.Locator(steps).ToContainText("Rinse the rice."); err != nil {
			t.Errorf("the lunch's row doesn't open its steps: %v", err)
		}
		if err := b.Keyboard().Press("Escape"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(steps).Not().ToBeVisible(); err != nil {
			t.Fatalf("the steps stay open: %v", err)
		}
	}
	opensSteps()
	if err := lunch.Locator(".row-split-edit").Click(); err != nil {
		t.Fatalf("press the lunch's pencil: %v", err)
	}
	if err := expect.Locator(report.Locator(".assumed-facts")).ToContainText("3 prepared, 1 eaten, 2 kept"); err != nil {
		t.Errorf("the lunch's sheet doesn't say what was assumed: %v", err)
	}
	b.Shot(t, "today-assumed")
	if err := report.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Log a Meal Out"}).Click(); err != nil {
		t.Fatalf("log the Meal Out: %v", err)
	}
	if err := expect.Locator(lunch).ToContainText("Meal Out · 1000 kcal"); err != nil {
		t.Errorf("the lunch's row doesn't show its Meal Out: %v", err)
	}
	opensSteps()
}
