package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/domain"
)

// The Deviation pages of the Slots of weekend the tests log one on: Friday's dinner, at
// which its Plan cooks, and Sunday's lunch, which eats what that cooked.
const (
	fridaysDinner = "/plan/slots/2026-11-06/dinner/deviation"
	sundaysLunch  = "/plan/slots/2026-11-08/lunch/deviation"
)

// approvesWeekend plans weekend as weekendDraftPlan does and approves it.
func approvesWeekend(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	approvesPlanProposal(t, s, weekendDraftPlan, func() { s.OpensCycle(weekend); s.PlansCycle() })
}

// cyclePath is the page of the User's first Cycle, the day `day` open in its day panel.
func cyclePath(day string) string { return "/plan/cycles/1?day=" + day }

// A Meal Out logged ahead on the Slot that cooks empties it and the later Slot its Prep
// Session filled, on the Plan page and on Today, and counts in its day's values; once the
// Slot's time passes the kitchen holds nothing prepared, used up or eaten for it.
func TestAMealOutLoggedAheadEmptiesItsSlotAndThoseItsPrepSessionFilled(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)

	s.Open(cyclePath("2026-11-06"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Dinner cooked")
	s.Follows("Dinner cooked")
	s.IsAt(fridaysDinner)
	s.Sees("Dinner on Friday, November 6")
	s.Submits("log-meal-out")
	s.SeesNotice("Meal Out logged for dinner on Fri, Nov 6.")
	s.IsAt("/plan/cycles/1")
	s.Sees("Meal Out · 1000 kcal Dinner")
	s.DoesNotSee("Rice bowl")
	s.Sees("Calories, kcal 2024–2376 Average 633 under calories 1270") // three yogurts of 90 kcal, and the Meal Out

	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Lunch")

	s.At("Fri 12:00")
	s.Open("/")
	s.Sees("8:00 pm Dinner Meal Out · 1000 kcal")
	s.DoesNotSee("Rice bowl")

	s.At("Sun 13:30")
	s.Open("/")
	s.Sees("1:00 pm Lunch nothing planned")
	s.Open("/kitchen")
	s.Sees("rice 800 g")
	s.DoesNotSee("Rice bowl")
}

// A skipped Slot reads so, and counts as nothing toward its day.
func TestASkippedSlotReadsSkipped(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)

	s.Open(sundaysLunch)
	s.Submits("log-skipped")
	s.SeesNotice("Lunch on Sun, Nov 8 skipped.")
	s.Sees("Skipped Lunch")
	s.Sees("Calories, kcal 2024–2376 270")
	s.DoesNotSee("Rice bowl: 2 made for after the Cycle") // the Portion freed isn't one made for later

	s.At("Sun 14:00")
	s.Open("/kitchen")
	s.SeesInSection("Fridge", "Rice bowl") // cooked on Friday, and never eaten
}

// The Meal Out form opens with the Profile's estimate, refuses a bad value on its field
// with what was typed kept, and keeps the values it is given, fibre and sugar unknown
// when blank, whatever the Profile's estimate becomes.
func TestAMealOutKeepsTheValuesItWasLoggedWith(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open("/profile")
	s.SavesMealOutEstimate(apptest.MealOutEstimateFormValues{Kcal: "900", Protein: "40", Carbs: "100", Fat: "30"})

	s.Open(fridaysDinner)
	if f := apptest.Form(t, s.Page().Body, "log-meal-out"); f.Get("kcal") != "900" || f.Get("protein") != "40" || f.Get("fibre") != "" {
		t.Errorf("the Meal Out form opens with %v, want the Profile's estimate", f.Values)
	}
	s.SubmitsWith("log-meal-out", map[string]string{"kcal": "-5", "protein": "", "fat": "12.5"})
	s.IsRefused()
	s.Sees("Can't be below 0.")
	s.Sees("Required.")
	s.Sees("Type a whole number.")
	if f := apptest.Form(t, s.Page().Body, "log-meal-out"); f.Get("kcal") != "-5" || f.Get("fat") != "12.5" {
		t.Errorf("refused, the Meal Out form holds %v, want what was typed", f.Values)
	}

	s.SubmitsWith("log-meal-out", map[string]string{"kcal": "1300", "protein": "50", "fat": "60", "sugar": "20"})
	s.Sees("Meal Out · 1300 kcal Dinner")
	s.Open("/profile")
	s.SavesMealOutEstimate(defaultMealOut)
	s.Open(fridaysDinner)
	s.Sees("Meal Out · 1300 kcal")
	if f := apptest.Form(t, s.Page().Body, "log-meal-out"); f.Get("protein") != "50" || f.Get("sugar") != "20" || f.Get("fibre") != "" {
		t.Errorf("changing the Meal Out starts from %v, want the values it was logged with", f.Values)
	}
}

// Opened from its row, a Deviation can be changed to the other kind, and removed, which
// gives the Slot back to the Plan, Prep Session and later Slot included.
func TestADeviationIsChangedAndRemovedFromItsRow(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")

	s.Follows("Meal Out · 1000 kcal")
	s.IsAt(fridaysDinner)
	s.Submits("log-skipped")
	s.Sees("Skipped Dinner")
	s.DoesNotSee("Meal Out")

	s.At("Fri 12:00")
	s.Open("/")
	s.Follows("Skipped")
	s.Submits("remove-deviation")
	s.SeesNotice("Reported change removed from dinner on Fri, Nov 6.")
	s.IsAt("/")
	s.Sees("8:00 pm Dinner Rice bowl · cooked then")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch from Fri, Nov 6, in the fridge")
}

// Each form posted by htmx answers with a Notice, closing the sheet and telling the page
// to refresh what the Deviation changes; a refused one swaps the sheet's body.
func TestHTMXLogsChangesAndRemovesADeviation(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(cyclePath("2026-11-06"))
	sheet := s.HTMXGet(t, apptest.SheetSource(t, s.Page().Body, "Dinner cooked"))
	if strings.Contains(sheet.Body, "<main") {
		t.Errorf("the sheet's body is a whole page: %s", sheet.Body)
	}

	mealOut := apptest.Form(t, sheet.Body, "log-meal-out")
	mealOut.Values.Set("kcal", "")
	refused := s.HTMXPostForm(t, mealOut.Action, mealOut.Values)
	if refused.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(refused.Body, "Required.") || strings.Contains(refused.Body, "<main") {
		t.Errorf("a blank kcal answers %d %s, want 422 and the sheet's body saying so", refused.StatusCode, refused.Body)
	}

	mealOut.Values.Set("kcal", "800")
	skipped := apptest.Form(t, sheet.Body, "log-skipped")
	for _, step := range []struct {
		form         apptest.FormData
		notice, then string
	}{
		{mealOut, "Meal Out logged for dinner on Fri, Nov 6.", "Meal Out · 800 kcal Dinner"},
		{skipped, "Dinner on Fri, Nov 6 skipped.", "Skipped Dinner"},
	} {
		got := s.HTMXPostForm(t, step.form.Action, step.form.Values)
		if trigger := got.Header.Get("HX-Trigger"); got.StatusCode != http.StatusOK || trigger != "deviation-saved, close-sheet" || !strings.Contains(got.Body, step.notice) {
			t.Errorf("htmx posting %v answers %d, trigger %q: %s", step.form.Values, got.StatusCode, trigger, got.Body)
		}
		s.Open(cyclePath("2026-11-06"))
		s.Sees(step.then)
	}
	form := apptest.Form(t, s.HTMXGet(t, fridaysDinner+"/sheet").Body, "remove-deviation")
	if got := s.HTMXPostForm(t, form.Action, form.Values); got.Header.Get("HX-Trigger") != "deviation-saved, close-sheet" || !strings.Contains(got.Body, "Reported change removed from dinner on Fri, Nov 6.") {
		t.Errorf("htmx removing the Deviation answers %d %s", got.StatusCode, got.Body)
	}
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Dinner cooked")
}

// Logging ahead is refused outside an open Cycle. A Deviation logged ahead stands once
// its Slot has passed: it can be changed, which corrects nothing, but not removed, even
// once changed.
func TestADeviationLoggedAheadStandsOnceItsSlotHasPassed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	form := apptest.Form(t, s.Page().Body, "log-skipped")
	s.Submits("log-meal-out")
	s.Open(fridaysDinner)
	remove := apptest.Form(t, s.Page().Body, "remove-deviation")

	outside := s.PostForm(t, "/plan/slots/2026-11-09/lunch/deviation", form.Values)
	if text := apptest.Text(outside.Body); outside.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(text, "outside your open Cycles") {
		t.Errorf("a Slot outside the Cycle answers %d %s", outside.StatusCode, text)
	}

	s.At("Fri 20:00")
	removalIsRefused := func() {
		t.Helper()
		for _, post := range []apptest.Response{s.PostForm(t, remove.Action, remove.Values), s.HTMXPostForm(t, remove.Action, remove.Values)} {
			if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "you can change it, not remove it") {
				t.Errorf("removing it once the Slot has passed answers %d %s", post.StatusCode, apptest.Text(post.Body))
			}
		}
	}
	removalIsRefused()
	s.Open(fridaysDinner)
	s.DoesNotSee("Remove")
	s.Submits("log-skipped")
	s.Open("/")
	s.Sees("8:00 pm Dinner Skipped")
	removalIsRefused()
	if n := countMovements(t, s, domain.Prepared); n != 3 {
		t.Errorf("%d Movements of Portions prepared, want Friday's three yogurts", n)
	}
	if n := countMovements(t, s, domain.NotEaten); n != 0 {
		t.Errorf("%d Movements of Portions not eaten, want none: nothing was", n)
	}

	for _, unknown := range []string{"/plan/slots/2026-11-07/brunch/deviation", "/plan/slots/someday/lunch/deviation"} {
		if got := s.Get(t, unknown); got.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", unknown, got.StatusCode)
		}
	}
}

// A Cycle not planned yet shows its Slots, nothing planned, each opening to log a
// Deviation, which its Plan Proposal, once planned, reads over what it proposes, and
// which still empties the Slot once approved. It outlives the Cycle it was logged in.
func TestADeviationLoggedBeforeTheCycleIsPlanned(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(weekend)
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Nothing planned Dinner")
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.Sees("Meal Out · 1000 kcal Dinner")

	s.Open("/plan")
	s.DropsCycle()
	s.OpensCycle(weekend)
	s.Open("/plan")
	s.Sees("Meal Out · 1000 kcal Dinner")

	scriptsPlanProposal(t, s, weekendYogurt("2026-11-06 dinner"), "Yogurt over the weekend.")
	s.Follows("Plan the Cycle")
	s.PlansCycle()
	s.Open("/plan")
	s.Sees("Yogurt over the weekend.")
	s.Sees("Calories, kcal 2024–2376 Average 663 under calories 1270") // as judged: three yogurts of 90 kcal, and the Meal Out
	s.Sees("Meal Out · 1000 kcal Dinner")
	s.DoesNotSee("Dinner cooked")
	s.Submits("approve")
	s.Sees("Meal Out · 1000 kcal Dinner")
	s.DoesNotSee("Dinner cooked")
}

// In a browser, logging a Meal Out from the Plan page's day panel and from Today closes
// the sheet and shows it in place, and removing it gives the Slot back.
func TestBrowserLogsADeviationFromThePlanPageAndToday(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 12:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	sheet := b.Locator("#slot-deviation")
	press := func(what string, l playwright.Locator) {
		t.Helper()
		if err := l.Click(); err != nil {
			t.Fatalf("press %s: %v", what, err)
		}
	}
	shows := func(where, text string) {
		t.Helper()
		if err := expect.Locator(sheet).ToBeHidden(); err != nil {
			t.Errorf("the sheet stays open: %v", err)
		}
		if err := expect.Locator(b.Locator(where)).ToContainText(text); err != nil {
			t.Errorf("%s doesn't show %q: %v", where, text, err)
		}
	}
	keepsFocus := func(row, text string) {
		t.Helper()
		if err := expect.Locator(b.Locator(row, playwright.PageLocatorOptions{HasText: text})).ToBeFocused(); err != nil {
			t.Errorf("focus doesn't go back to the row of %q: %v", text, err)
		}
	}
	button := func(name string) playwright.Locator {
		return sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: name})
	}

	b.Open(t, cyclePath("2026-11-06"))
	press("the dinner's row", b.Locator("#plan-day .slot-link", playwright.PageLocatorOptions{HasText: "Rice bowl"}))
	if err := expect.Locator(sheet.Locator("[name=kcal]")).ToBeFocused(); err != nil {
		t.Errorf("the sheet doesn't open on its first field: %v", err)
	}
	b.Shot(t, "deviation-sheet")
	press("Log a Meal Out", button("Log a Meal Out"))
	shows("#plan-day", "Meal Out · 1000 kcal")
	shows("#plan-grid", "Meal Out")
	keepsFocus("#plan-day .slot-link", "Meal Out")
	shows("#cycle-top", "1 reported change awaits a Plan Proposal.")
	b.Shot(t, "plan-around-it")
	press("the dinner's row again", b.Locator("#plan-day .slot-link", playwright.PageLocatorOptions{HasText: "Meal Out"}))
	press("Remove", button("Remove"))
	shows("#plan-day", "Rice bowl")
	if err := expect.Locator(b.Locator("#cycle-top")).Not().ToContainText("awaits"); err != nil {
		t.Errorf("the Deviation removed still awaits a Plan Proposal: %v", err)
	}

	b.Open(t, "/")
	press("the snack's row", b.Locator(".board-link", playwright.PageLocatorOptions{HasText: "Snack"}))
	press("Skip this Slot", button("Skip this Slot"))
	shows("#today-plan", "Skipped")
	keepsFocus(".board-link", "Skipped")
	shows("#today-reminders", "1 reported change awaits a Plan Proposal")
	b.Shot(t, "deviation-today")
}

// On a phone the Slot's sheet opens over its day's: logging closes it alone, and the
// day's shows the Deviation. Each Deviation saved refreshes the day once, however
// many before.
func TestBrowserLogsADeviationOverTheDaysSheetOnAPhone(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	b := s.Browser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatal(err)
	}
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	b.Open(t, cyclePath("2026-11-06"))
	day, sheet := b.Locator("#plan-day"), b.Locator("#slot-deviation")
	refreshes := 0
	b.OnRequest(func(r playwright.Request) {
		if r.Method() == http.MethodGet && strings.Contains(r.URL(), "/plan/cycles/1?day=") {
			refreshes++
		}
	})
	for _, step := range []struct{ row, button, then string }{
		{"Rice bowl", "Skip this Slot", "Skipped"},
		{"Skipped", "Remove", "Rice bowl"},
		{"Rice bowl", "Log a Meal Out", "Meal Out · 1000 kcal"},
	} {
		if err := day.Locator(".slot-link", playwright.LocatorLocatorOptions{HasText: step.row}).Click(); err != nil {
			t.Fatalf("press the row of %s: %v", step.row, err)
		}
		if err := expect.Locator(sheet).ToBeVisible(); err != nil {
			t.Fatalf("the Slot's sheet doesn't open: %v", err)
		}
		b.Shot(t, "deviation-phone-"+strings.ToLower(strings.Fields(step.button)[0]))
		if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: step.button}).Click(); err != nil {
			t.Fatalf("press %s: %v", step.button, err)
		}
		if err := expect.Locator(day).ToContainText(step.then); err != nil {
			t.Errorf("the day's sheet doesn't show %q: %v", step.then, err)
		}
		if err := expect.Locator(sheet).ToBeHidden(); err != nil {
			t.Errorf("the Slot's sheet stays open: %v", err)
		}
		if err := expect.Locator(day).ToBeVisible(); err != nil {
			t.Errorf("the day's sheet closes too: %v", err)
		}
	}
	b.Shot(t, "deviation-phone-day")
	if refreshes != 3 {
		t.Errorf("three Deviations saved refresh the day %d times, want 3", refreshes)
	}
}
