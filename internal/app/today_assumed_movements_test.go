package app_test

import (
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// Once a day's Slots pass, each sums up on the board what Dandori assumed and opens to
// its Movements, and "Since you last looked" lists what the board doesn't show: Thursday
// evening's thaw of the lasagne. Thursday's Delivery isn't there: the put-away list
// shows it.
func TestTodayListsWhatWasAssumedByDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 21:00")
	s.Open("/")
	s.Sees("Since you last looked Thursday, November 5 Out of the freezer: lasagne Dinner 8:00 pm for tomorrow lasagne × 1 Thawed in the fridge")
	s.DoesNotSee("Friday, November 6")
	s.Sees("8:00 am yogurt prepared, 1 eaten Breakfast assumed yogurt 150 g Used up in the fridge")
	s.Sees("1:00 pm Rice bowl prepared, 1 eaten, 2 kept Lunch assumed Rice bowl 3 at 1.25× 25 min · 10 active Open the steps rice 375 g Used up in the pantry Rice bowl × 2 Prepared in the fridge" +
		" Rice bowl × 1 Prepared in the freezer Rice bowl × 1 Eaten in the fridge")
	s.Sees("5:00 pm lasagne eaten Snack assumed")
	s.Sees("8:00 pm Rice bowl eaten Dinner")
	s.DoesNotSee("Delivered")
}

// Visiting again lists only what was assumed since, but never less than all of the day's:
// on Friday afternoon Thursday's thaw is gone and the breakfast stays, also on a reload.
func TestTodayListsWhatWasAssumedSinceTheLastVisitAndAllOfToday(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 09:00")
	s.Open("/")
	s.Sees("Out of the freezer: lasagne")
	s.Sees("yogurt prepared, 1 eaten")
	s.At("Fri 14:00")
	for range 2 { // the second a reload
		s.Open("/")
		s.DoesNotSee("Thursday, November 5")
		s.DoesNotSee("Since you last looked")
		s.Sees("8:00 am yogurt prepared, 1 eaten Breakfast")
		s.Sees("1:00 pm Rice bowl prepared, 1 eaten, 2 kept Lunch")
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
	s.Sees("8:00 am yogurt prepared, 1 eaten Breakfast assumed")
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
	s.At("Fri 14:00")
	s.Open("/")
	followsAssumed("rice", "Rice bowl prepared")
	s.Sees("rice · Pantry 425 g")
	s.Sees("Pantry Fridge Freezer Used up 800 g → 425 g Fri, Nov 6 · 1:00 pm")
	s.Open("/")
	followsAssumed("Rice bowl", "Rice bowl prepared", "Used up") // the two prepared in the fridge, one of them eaten at lunch
	s.Sees("Rice bowl · Fridge × 1")
	s.Sees("Movements Eaten 2 → 1 Fri, Nov 6 · 1:00 pm Prepared 0 → 2 Fri, Nov 6 · 1:00 pm")
	s.At("Fri 18:00")
	s.Open("/")
	followsAssumed("lasagne", "lasagne eaten") // eaten at the snack: its Lot holds none, yet shows its last stretch
	s.Sees("lasagne · Fridge")
	s.Sees("Movements Eaten 1 → 0")
	s.Sees("Thawed 0 → 1 Thu, Nov 5 · 8:00 pm")
}

// In a browser, an assumed Slot's row on the board opens to its Movements, and stays
// open, showing the change, once one is reported from it.
func TestBrowserOpensASlotWithAssumedMovements(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 14:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	b.SeesInTurn(t, "1:00 pm", "Rice bowl prepared, 1 eaten, 2 kept", "Lunch")

	expect := playwright.NewPlaywrightAssertions()
	usedUp := b.Locator("details", playwright.PageLocatorOptions{HasText: "Rice bowl prepared"}).GetByText("Used up")
	if err := expect.Locator(usedUp).Not().ToBeVisible(); err != nil {
		t.Errorf("the lunch's Movements show before it is opened: %v", err)
	}
	if err := b.Locator("summary", playwright.PageLocatorOptions{HasText: "Rice bowl prepared"}).Click(); err != nil {
		t.Fatalf("open the lunch's row: %v", err)
	}
	if err := expect.Locator(usedUp).ToBeVisible(); err != nil {
		t.Errorf("opened, the lunch's row doesn't show the rice used up: %v", err)
	}
	b.Shot(t, "today-assumed")

	lunch := b.Locator("#today-plan .fold-row", playwright.PageLocatorOptions{HasText: "Rice bowl prepared"})
	if err := lunch.GetByText("It went otherwise…").Click(); err != nil {
		t.Fatalf("press It went otherwise…: %v", err)
	}
	if err := b.Locator("#slot-deviation").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Log a Meal Out"}).Click(); err != nil {
		t.Fatalf("log the Meal Out: %v", err)
	}
	if err := expect.Locator(lunch).ToContainText("Meal Out · 1000 kcal; Rice bowl prepared, 3 kept"); err != nil {
		t.Errorf("the lunch's row doesn't show its Meal Out: %v", err)
	}
	if err := expect.Locator(usedUp).ToBeVisible(); err != nil {
		t.Errorf("the lunch's row closes once the Meal Out is logged: %v", err)
	}
}
