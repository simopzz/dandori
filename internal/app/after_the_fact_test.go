package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/domain"
)

// seesBowlMovements opens the Movements of the Rice bowls in the fridge and sees `text`.
func seesBowlMovements(s *apptest.Scenario, text string) {
	s.Open("/kitchen")
	s.Follows("Rice bowl")
	s.Sees(text)
}

// linkAfter is where the first "It went otherwise…" after `text` on the page leads.
func linkAfter(t *testing.T, s *apptest.Scenario, text string) string {
	t.Helper()
	_, after, ok := strings.Cut(s.Page().Body, text)
	if !ok {
		t.Fatalf("the page doesn't show %q", text)
	}
	return apptest.Link(t, after, "It went otherwise…")
}

// A Meal Out logged from what Dandori assumed, on the dinner that cooked, holds its Rice
// bowl again in the fridge, without a Slot, and counts with its own values. What the
// dinner prepared stays, for Sunday's lunch too. Removed from its row, the bowl is eaten
// again, and nothing is deleted.
func TestAMealOutAfterTheFactHoldsThePortionAgain(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open("/")
	s.Sees("Rice bowl prepared, 1 eaten, 2 kept Dinner 8:00 pm")
	s.Open(linkAfter(t, s, "Rice bowl prepared"))
	s.Sees("it goes back in the kitchen, without a Slot")
	s.SubmitsWith("log-meal-out", map[string]string{"kcal": "1300"})
	s.SeesNotice("Meal Out logged for dinner on Fri, Nov 6.")
	s.Sees("8:00 pm Dinner Meal Out · 1300 kcal · Rice bowl")
	s.Sees("Meal Out · 1300 kcal; Rice bowl prepared, 3 kept Dinner 8:00 pm")
	s.Sees("1 reported change awaits a Plan Proposal")

	s.Open(cyclePath("2026-11-06"))
	s.Sees("Meal Out · 1300 kcal Dinner")
	s.Sees("Calories, kcal 2024–2376 1570") // three yogurts of 90 kcal, and the Meal Out
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 2")
	seesBowlMovements(s, "Not eaten 1 → 2 Fri, Nov 6 · 8:00 pm Dinner on Fri, Nov 6 Eaten 2 → 1")

	s.Follows("Dinner on Fri, Nov 6")
	s.IsAt(fridaysDinner)
	s.Open("/")
	s.Open(linkAfter(t, s, "Rice bowl prepared"))
	s.Submits("remove-deviation")
	s.SeesNotice("Reported change removed from dinner on Fri, Nov 6.")
	s.Sees("Rice bowl prepared, 1 eaten, 2 kept Dinner 8:00 pm")
	s.DoesNotSee("reported change awaits")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")
	seesBowlMovements(s, "Undone 2 → 1 Fri, Nov 6 · 8:00 pm Dinner on Fri, Nov 6 Not eaten 1 → 2")
}

// Skipping Friday's breakfast on Sunday keeps the days Today lists as assumed, so the
// User goes on correcting them.
func TestCorrectingADayKeepsWhatTodayListsAsAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Thu 21:00")
	s.Open("/")
	s.At("Sun 09:00")
	s.Open("/")
	s.Sees("Friday, November 6 yogurt prepared, 1 eaten Breakfast")
	s.Open(linkAfter(t, s, "Friday, November 6"))
	s.Submits("log-skipped")
	s.SeesNotice("Breakfast on Fri, Nov 6 skipped.")
	s.Sees("Friday, November 6 Skipped; yogurt prepared, 1 kept Breakfast")
	s.Sees("Saturday, November 7 yogurt prepared, 1 eaten Breakfast")
}

// closesWeekend is a Cycle whose Delivery closes weekend at noon on Saturday 7 November.
var closesWeekend = apptest.CycleFormValues{DeliveryOn: "11/07/2026", DeliveryFrom: "10am", DeliveryTo: "12pm", Ends: "11/08/2026"}

// nextYogurt drafts a Plan of closesWeekend from Saturday's snack: yogurt at every Slot.
func nextYogurt(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	return map[string]any{"prep_sessions": yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-07", "2026-11-08"}, "2026-11-07 breakfast", "2026-11-07 lunch")}
}

// The Cycle of Friday's dinner closed at Saturday noon, as the next one's Delivery came.
// A Meal Out logged on that dinner after corrects the kitchen, and the new Cycle's Plan,
// which didn't count on the Rice bowl, awaits nothing. Once that Plan puts the bowl in a
// Slot, removing the Meal Out takes it away, and only then the Plan awaits a Plan
// Proposal. Bowls counted since stay as counted, and the Plan awaits nothing.
func TestADeviationOnAClosedCyclesSlot(t *testing.T) {
	for _, tt := range []struct {
		name    string
		counted bool
		bowls   string
	}{
		{"not counted since", false, "Fridge Rice bowl × 1"},
		{"counted since", true, "Fridge Rice bowl × 2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.Counts("yogurt", "", "5000", "")
			approvesWeekend(t, s)
			s.At("Fri 21:30")
			s.OpensCycle(closesWeekend)

			s.At("Sat 14:00")
			approvesPlanProposal(t, s, nextYogurt, func() { s.Open("/plan"); s.Follows("Plan the Cycle"); s.PlansCycle() })

			s.Open(fridaysDinner)
			s.Submits("log-meal-out")
			s.SeesNotice("Meal Out logged for dinner on Fri, Nov 6.")
			s.DoesNotSee("awaits a Plan Proposal")
			s.Open("/kitchen")
			s.Sees("Fridge Rice bowl × 2")

			scriptsPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
				bowls := idsIn(t, req, `Portion (\d+): Rice bowl, fridge`)
				return map[string]any{
					"prep_sessions":      yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-07", "2026-11-08"}, "2026-11-07 breakfast", "2026-11-07 lunch", "2026-11-08 lunch", "2026-11-08 dinner"),
					"unslotted_portions": []map[string]any{{"portion_id": bowls[0], "on": "2026-11-08", "kind": "lunch"}, {"portion_id": bowls[1], "on": "2026-11-08", "kind": "dinner"}},
				}
			}, "The bowls on Sunday.")
			s.Open("/plan")
			s.SubmitsWith("ask-for-changes", map[string]string{"note": "Use the Rice bowls."})
			s.Settle()
			s.Open("/plan")
			s.Submits("approve")
			s.SeesNotice("Plan approved.")

			if tt.counted {
				s.CountsPortions("Count Rice bowl in the fridge", "2", "")
			}
			s.Open(fridaysDinner)
			s.Submits("remove-deviation")
			s.Open("/plan")
			if tt.counted {
				s.DoesNotSee("awaits a Plan Proposal")
			} else {
				s.Sees("1 reported change awaits a Plan Proposal.")
			}
			s.Open("/kitchen")
			s.Sees(tt.bowls)
		})
	}
}

// On a closed Cycle's Slot, what is pending is replaced only when the correction changes
// what the kitchen holds: the Meal Out does, and changing it to skipped doesn't.
func TestADeviationOnAClosedCyclesSlotEndsPlanningWhenTheKitchenChanges(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.OpensCycle(closesWeekend)
	s.At("Sat 14:00")
	proposes := func() {
		scriptsPlanProposal(t, s, nextYogurt, "Yogurt.")
		s.Open("/plan")
		s.Follows("Plan the Cycle")
		s.PlansCycle()
	}
	proposes()
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.SeesNotice("Meal Out logged for dinner on Fri, Nov 6. The Plan Proposal waiting for you was replaced.")
	proposes()
	s.Open(fridaysDinner)
	s.Submits("log-skipped")
	s.SeesNotice("Dinner on Fri, Nov 6 skipped.")
	s.Open("/plan")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
}

// Any Slot of the trailing seven days can be corrected, one between Cycles too, and one
// eight days back can't: neither logged on, nor what stands on it removed.
func TestASlotOlderThanSevenDaysIsRefused(t *testing.T) {
	const thursdaysLunch = "/plan/slots/2026-11-05/lunch/deviation" // before the Cycle
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("2026-11-12 23:00")
	skips(s, thursdaysLunch)
	s.SeesNotice("Lunch on Thu, Nov 5 skipped.")
	s.Open(thursdaysLunch)
	remove := apptest.Form(t, s.Page().Body, "remove-deviation")
	log := apptest.Form(t, s.Page().Body, "log-meal-out")

	s.At("2026-11-13 00:00")
	s.Open(thursdaysLunch)
	s.Sees("This Slot is more than seven days old")
	for _, f := range []apptest.FormData{log, remove} {
		for _, post := range []apptest.Response{s.PostForm(t, f.Action, f.Values), s.HTMXPostForm(t, f.Action, f.Values)} {
			if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "more than seven days old") {
				t.Errorf("posting %s eight days later answers %d %s", f.Action, post.StatusCode, apptest.Text(post.Body))
			}
		}
	}
	if n := countMovements(t, s, domain.NotEaten); n != 0 {
		t.Errorf("%d Movements of Portions not eaten, want none", n)
	}
}

// In a browser, logging a Meal Out from what Dandori assumed closes the sheet and shows
// it there and on the board, the days before still listed, and removing it from the same
// row shows the dinner eaten again.
func TestBrowserCorrectsWhatWasAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Thu 21:00")
	s.Open("/")
	s.At("Sat 09:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	assumed, sheet := b.Locator("#today-assumed"), b.Locator("#slot-deviation")
	dinner := assumed.Locator(".fold-row", playwright.LocatorLocatorOptions{HasText: "Rice bowl prepared"})
	for _, step := range []struct{ button, then, shot string }{
		{"Log a Meal Out", "Meal Out · 1000 kcal; Rice bowl prepared, 3 kept", "assumed-meal-out"},
		{"Remove", "Rice bowl prepared, 1 eaten, 2 kept", "assumed-removed"},
	} {
		link := dinner.GetByText("It went otherwise…")
		if open, err := link.IsVisible(); err != nil {
			t.Fatal(err)
		} else if !open {
			if err := dinner.Locator("summary").Click(); err != nil {
				t.Fatalf("open the dinner's row: %v", err)
			}
		}
		if err := link.Click(); err != nil {
			t.Fatalf("press It went otherwise…: %v", err)
		}
		if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: step.button}).Click(); err != nil {
			t.Fatalf("press %s: %v", step.button, err)
		}
		if err := expect.Locator(dinner).ToContainText(step.then); err != nil {
			t.Errorf("the dinner's row doesn't show %q: %v", step.then, err)
		}
		if err := expect.Locator(assumed).ToContainText("yogurt prepared, 1 eaten"); err != nil {
			t.Errorf("the other Slots are no longer listed: %v", err)
		}
		if err := expect.Locator(sheet).Not().ToBeVisible(); err != nil {
			t.Errorf("the sheet stays open: %v", err)
		}
		b.Shot(t, step.shot)
	}
}
