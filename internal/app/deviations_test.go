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

func approvesWeekend(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	s.ApprovesPlan(weekend, weekendPlan)
}

// cyclePath is the page of the User's first Cycle, `day` open in its day panel.
func cyclePath(day string) string { return "/plan/cycles/1?day=" + day }

// A Meal Out logged ahead on the Slot that cooks empties it and the later Slot its Prep
// Session filled, on the Cycle page and on Today, and counts in its day's values; once
// the Slot's time passes the kitchen holds nothing prepared, used up or eaten for it.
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
	s.Sees("8:00 pm Meal Out · 1000 kcal Dinner")
	s.DoesNotSee("Rice bowl")

	s.At("Sun 13:30")
	s.Open("/")
	s.Sees("1:00 pm Nothing planned Lunch")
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
	s.Follows("Change what you reported: dinner")
	s.Submits("remove-deviation")
	s.SeesNotice("Reported change removed from dinner on Fri, Nov 6.")
	s.IsAt("/")
	s.Sees("8:00 pm Rice bowl Dinner · start at")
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

	s.DraftsPlan(weekendYogurt("2026-11-06 dinner"), "Yogurt over the weekend.")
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

// In a browser, logging a Meal Out from the Cycle page's day panel and from Today closes
// the sheet and shows it in place, and removing it gives the Slot back.
func TestBrowserLogsADeviationFromTheCyclePageAndToday(t *testing.T) {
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
	press("the snack's pencil", b.Locator(".row-split-edit", playwright.PageLocatorOptions{HasText: "snack"}))
	press("Skip this Slot", button("Skip this Slot"))
	shows("#today-plan", "Skipped")
	keepsFocus(".row-split-edit", "Change what you reported: snack")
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

// Opened as a page of its own, not as a sheet, a Slot's form leads back to where its
// change shows, the Cycle with that day open or Today, with the Notice and its Undo.
func TestBrowserADeviationsPageLeadsBackToWhereItShows(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	b := s.Browser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatal(err)
	}
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	press := func(in playwright.Locator, name string) {
		t.Helper()
		if err := in.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: name, Exact: playwright.Bool(true)}).Click(); err != nil {
			t.Fatalf("press %s: %v", name, err)
		}
	}
	page, day := b.Locator("main"), b.Locator("#plan-day")
	landsOnFriday := func(shows, notice string) {
		t.Helper()
		b.IsAt(t, cyclePath("2026-11-06"))
		if err := expect.Locator(day).ToContainText(shows); err != nil {
			t.Errorf("the day open doesn't show %q: %v", shows, err)
		}
		b.SeesNotice(t, notice)
	}

	b.Open(t, fridaysDinner)
	if err := page.Locator("#log-meal-out [name=kcal]").Fill(""); err != nil {
		t.Fatal(err)
	}
	press(page, "Log a Meal Out")
	if err := expect.Locator(page.Locator("[name=kcal][aria-invalid=true]")).ToBeVisible(); err != nil {
		t.Errorf("a blank kcal isn't refused on the page: %v", err)
	}
	b.IsAt(t, fridaysDinner)
	if err := page.Locator("#log-meal-out [name=kcal]").Fill("900"); err != nil {
		t.Fatal(err)
	}
	press(page, "Log a Meal Out")
	landsOnFriday("Meal Out · 900 kcal", "Meal Out logged for dinner on Fri, Nov 6.")
	b.Shot(t, "deviation-page-lands")

	b.Open(t, fridaysDinner)
	if err := page.GetByText("Change", playwright.LocatorGetByTextOptions{Exact: playwright.Bool(true)}).Click(); err != nil {
		t.Fatalf("open Change: %v", err)
	}
	press(page, "Skip this Slot")
	landsOnFriday("Skipped", "Dinner on Fri, Nov 6 skipped.")

	b.Open(t, fridaysDinner)
	press(page, "Remove")
	landsOnFriday("Rice bowl", "Reported change removed from dinner on Fri, Nov 6.")

	b.Open(t, fridaysDinner)
	press(page, "Skip this Slot")
	landsOnFriday("Skipped", "Dinner on Fri, Nov 6 skipped.")
	press(b.Notices(), "Undo")
	landsOnFriday("Rice bowl", "Reported change removed from dinner on Fri, Nov 6.")

	b.Open(t, fridaysDinner+"?from=today")
	press(page, "Skip this Slot")
	b.IsAt(t, "/")
	b.SeesNotice(t, "Dinner on Fri, Nov 6 skipped.")
}

// So do the other pages that are sheets elsewhere: not prepared, a Count, a move, a
// discard and an Ingredient added to count.
func TestBrowserAPageThatIsASheetElsewhereLeadsBack(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open("/kitchen")
	s.Follows("Rice bowl")
	count, move, discard := apptest.Link(t, s.Page().Body, "Count Rice bowl in the fridge"), apptest.Link(t, s.Page().Body, "Move Rice bowl in the fridge"), apptest.Link(t, s.Page().Body, "Discard Rice bowl in the fridge")
	s.Open("/kitchen")
	s.Follows("rice")
	countRice, moveRice := apptest.Link(t, s.Page().Body, "Count rice in the pantry"), apptest.Link(t, s.Page().Body, "Move rice in the pantry")

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	for _, page := range []struct {
		name, path, form string
		fill, choose     map[string]string
		lands            string
	}{
		{"not prepared", "/plan/prep-sessions/1/not-prepared", "log-not-prepared", nil, nil, cyclePath("2026-11-06")},
		{"not prepared removed, from Today", "/plan/prep-sessions/1/not-prepared?from=today", "remove-not-prepared", nil, nil, "/"},
		{"a Count from Today", countRice + "&back=%2F", "count-form", map[string]string{"stated": "450"}, nil, "/"},
		{"a move", moveRice, "move-form", map[string]string{"quantity": "50"}, map[string]string{"to": "fridge"}, "/kitchen"},
		{"a move of Portions", move, "move-form", map[string]string{"quantity": "1"}, map[string]string{"to": "freezer"}, "/kitchen"},
		{"a Count of Portions", strings.Replace(count, "location=fridge", "location=freezer", 1), "count-form", map[string]string{"stated": "1"}, nil, "/kitchen"},
		{"a discard", strings.Replace(discard, "location=fridge", "location=freezer", 1), "discard-form", map[string]string{"quantity": "1"}, nil, "/kitchen"},
	} {
		b.Open(t, page.path)
		form := b.Locator("main #" + page.form)
		for field, value := range page.fill {
			if err := form.Locator("[name=" + field + "]").Fill(value); err != nil {
				t.Fatalf("%s: fill %s: %v", page.name, field, err)
			}
		}
		for field, value := range page.choose {
			if err := form.Locator("label:has([name=" + field + "][value=" + value + "])").Click(); err != nil {
				t.Fatalf("%s: choose %s: %v", page.name, field, err)
			}
		}
		if err := form.Locator("[type=submit]").First().Click(); err != nil {
			t.Fatalf("%s: submit: %v", page.name, err)
		}
		b.IsAt(t, page.lands)
		if err := playwright.NewPlaywrightAssertions().Locator(b.Notices()).ToHaveCount(1); err != nil {
			t.Errorf("%s lands with no Notice: %v", page.name, err)
		}
	}

	b.Open(t, "/ingredients/new")
	fillsIngredient(t, b.Locator("main"), "tofu")
	b.IsAt(t, "/ingredients")
	b.SeesNotice(t, "Added tofu.")

	b.Open(t, "/ingredients/new?counting=1")
	fillsIngredient(t, b.Locator("main"), "barley")
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("main #count-form")).ToContainText("barley"); err != nil {
		t.Errorf("an Ingredient added to count doesn't lead to its Count: %v", err)
	}
}

// On a phone the Notice of a change logged from the day's sheet sits at that sheet's
// foot, clear of its title and Close, in both Languages, and its Close and Undo can be
// pressed. A keyboard over the sheet's foot lifts it.
func TestBrowserANoticeSitsAtTheFootOfASheetOnAPhone(t *testing.T) {
	t.Parallel()
	for _, l := range []struct{ language, code, skip, undo, closeNotice, closeSheet string }{
		{"English", "en", "Skip this Slot", "Undo", "Close notice", "Close"},
		{"Italiano", "it", "Salta questo Pasto", "Annulla", "Chiudi avviso", "Chiudi"},
	} {
		t.Run(l.language, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			approvesWeekend(t, s)
			// The Profile keeps the Language once the User has written Food Terms in it.
			s.Exec(t, "UPDATE profile SET language = $1", l.code)
			b := s.Browser(t)
			if err := b.SetViewportSize(390, 844); err != nil {
				t.Fatal(err)
			}
			b.SignIn(t, "ada@example.com")
			expect := playwright.NewPlaywrightAssertions()
			day, sheet, notice := b.Locator("#plan-day"), b.Locator("#slot-deviation"), b.Notices()
			box := func(what string, l playwright.Locator) playwright.Rect {
				t.Helper()
				r, err := l.BoundingBox()
				if err != nil || r == nil {
					t.Fatalf("find %s: %v", what, err)
				}
				return *r
			}
			press := func(in playwright.Locator, name string) {
				t.Helper()
				if err := in.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: name, Exact: playwright.Bool(true)}).First().Click(); err != nil {
					t.Fatalf("press %s: %v", name, err)
				}
			}
			skips := func() {
				t.Helper()
				if err := day.Locator(".slot-link", playwright.LocatorLocatorOptions{HasText: "Rice bowl"}).Click(); err != nil {
					t.Fatalf("open the dinner: %v", err)
				}
				press(sheet, l.skip)
				if err := expect.Locator(sheet).ToBeHidden(); err != nil {
					t.Fatalf("the Slot's sheet stays open: %v", err)
				}
				if err := expect.Locator(notice).ToHaveCount(1); err != nil {
					t.Fatalf("no Notice: %v", err)
				}
				if _, err := notice.Evaluate(`(n) => Promise.all(n.getAnimations().map((a) => a.finished))`, nil); err != nil {
					t.Fatal(err)
				}
			}

			b.Open(t, cyclePath("2026-11-06"))
			skips()
			if _, err := day.Evaluate(`(d) => d.scrollTo(0, 0)`, nil); err != nil {
				t.Fatal(err)
			}
			b.Shot(t, "notice-at-the-foot-"+strings.ToLower(l.language))
			head, at := box("the day's head", day.Locator(".sheet-head")), box("the Notice", notice)
			if head.Y < 0 || at.Y < head.Y+head.Height {
				t.Errorf("the Notice at %+v covers the day's title and Close at %+v", at, head)
			}
			if at.X < 0 || at.X+at.Width > 390 || at.Y+at.Height > 844 {
				t.Errorf("the Notice at %+v isn't whole on the screen", at)
			}

			const keyboard = 300
			if _, err := b.Evaluate(`(covered) => { Object.defineProperty(visualViewport, "height", { value: innerHeight - covered, configurable: true }); visualViewport.dispatchEvent(new Event("resize")) }`, keyboard); err != nil {
				t.Fatal(err)
			}
			if lifted := box("the Notice over a keyboard", notice); lifted.Y+lifted.Height > 844-keyboard {
				t.Errorf("the Notice at %+v is under the keyboard", lifted)
			}
			if _, err := b.Evaluate(`() => { delete visualViewport.height; visualViewport.dispatchEvent(new Event("resize")) }`); err != nil {
				t.Fatal(err)
			}

			press(notice, l.undo)
			if err := expect.Locator(day).ToContainText("Rice bowl"); err != nil {
				t.Errorf("Undo doesn't give the dinner back: %v", err)
			}
			b.Open(t, cyclePath("2026-11-06"))
			skips()
			press(notice, l.closeNotice)
			if err := expect.Locator(notice).ToHaveCount(0); err != nil {
				t.Errorf("the Notice's Close doesn't close it: %v", err)
			}
			press(day, l.closeSheet)
			if err := expect.Locator(day).ToHaveJSProperty("open", false); err != nil {
				t.Errorf("the day's Close doesn't close it: %v", err)
			}
		})
	}
}
