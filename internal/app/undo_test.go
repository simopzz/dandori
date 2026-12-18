package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// Undo from the Notice of a Meal Out logged ahead, without JS, removes it: the Slot is
// given back to the Plan, Prep Session and later Slot included, nothing awaits a Plan
// Proposal, and the page lands where the sheet was opened from. The Notice of the removal
// offers no Undo.
func TestUndoFromTheNoticeOfADeviationLoggedAhead(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	s.SeesNotice("Meal Out logged for dinner on Fri, Nov 6.")

	s.UndoesFromNotice()
	s.SeesNotice("Reported change removed from dinner on Fri, Nov 6.")
	s.IsAt("/plan/cycles/1")
	if apptest.HasNoticeAction(t, s.Page().Body) {
		t.Errorf("the Notice of a removal offers Undo")
	}
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Dinner cooked")
	s.DoesNotSee("Meal Out")
	s.DoesNotSee("reported change awaits")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch from Fri, Nov 6, in the fridge")
}

// Undo from the Notice of a Meal Out logged after the fact on Today, without JS, puts the
// kitchen back: the Rice bowl it held again is eaten again, and Today lists what it
// listed as assumed.
func TestUndoFromTheNoticeOfADeviationAfterTheFact(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 21:30")
	s.Open("/")
	s.Open(linkAfter(t, s, "Rice bowl prepared"))
	s.SubmitsWith("log-meal-out", map[string]string{"kcal": "1300"})
	s.Sees("1 reported change awaits a Plan Proposal")

	s.UndoesFromNotice()
	s.SeesNotice("Reported change removed from dinner on Fri, Nov 6.")
	s.Sees("8:00 pm Rice bowl prepared, 1 eaten, 2 kept Dinner")
	s.DoesNotSee("reported change awaits")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")
	seesBowlMovements(s, "Undone 2 → 1 Fri, Nov 6 · 8:00 pm Dinner on Fri, Nov 6 Not eaten 1 → 2")
}

// Undo from the Notice of a swap for a Portion puts the kitchen back: the Rice bowl is in
// the fridge again for Sunday, and the yogurt assumed eaten is eaten again.
func TestUndoFromTheNoticeOfASwap(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 14:00")
	s.Open(saturdaysLunch)
	s.SubmitsWith("log-swap-portion", map[string]string{"lot": optionFor(t, s.Page().Body, "lot", "Rice bowl × 1 in the fridge")})
	s.SeesNotice("Lunch on Sat, Nov 7 swapped.")

	s.UndoesFromNotice()
	s.SeesNotice("Reported change removed from lunch on Sat, Nov 7.")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")
	s.DoesNotSee("Fridge yogurt")
}

// Undo removes only the Deviation its Notice confirmed: once that one is changed, or
// removed, Undo changes nothing and answers with the Slot's sheet saying so, showing how
// the Slot stands.
func TestUndoFromANoticeChangesNothingOnceItsDeviationHasChanged(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	undo := apptest.NoticeForm(t, s.Page().Body)

	s.Open(fridaysDinner)
	s.Submits("log-skipped")
	got := s.PostForm(t, undo.Action, undo.Values)
	if got.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(apptest.Text(got.Body), "It was changed or removed since: this is how the Slot stands.") || !strings.Contains(apptest.Text(got.Body), "Skipped") {
		t.Errorf("Undo once the Meal Out is changed answers %d %s", got.StatusCode, apptest.Text(got.Body))
	}
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Skipped Dinner")

	s.Open(fridaysDinner)
	s.Submits("remove-deviation")
	if got := s.PostForm(t, undo.Action, undo.Values); got.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("Undo once the Meal Out is removed answers %d", got.StatusCode)
	}
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Dinner cooked")
}

// The Notice htmx adds once a Deviation is logged offers Undo too, which is a plain form,
// and the Notice of a refusal or a removal offers none.
func TestHTMXNoticeOfADeviationOffersUndo(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	sheet := s.HTMXGet(t, fridaysDinner+"/sheet")
	skip := apptest.Form(t, sheet.Body, "log-skipped")
	logged := s.HTMXPostForm(t, skip.Action, skip.Values)
	undo := apptest.NoticeForm(t, logged.Body)
	if undo.Button != "Undo" || !strings.HasSuffix(undo.Action, "/deviation/remove") {
		t.Errorf("htmx logging a skip offers %+v, want Undo removing it", undo)
	}
	removed := s.HTMXPostForm(t, undo.Action, undo.Values)
	if removed.Header.Get("HX-Trigger") != "deviation-saved, close-sheet" || apptest.HasNoticeAction(t, removed.Body) {
		t.Errorf("htmx undoing answers %q %s", removed.Header.Get("HX-Trigger"), removed.Body)
	}
	s.Open(cyclePath("2026-11-06"))
	s.Sees("Dinner cooked")
}

// In a browser, the Notice of a Meal Out logged from a Slot's row on Today stays past the
// usual time, Undo apart from its Close, and Undo gives the Slot back.
func TestBrowserUndoesAMealOutFromItsNotice(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 12:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	sheet := b.Locator("#slot-deviation")

	b.Open(t, "/")
	if err := b.Locator(".row-split-edit", playwright.PageLocatorOptions{HasText: "snack"}).Click(); err != nil {
		t.Fatalf("press the snack's pencil: %v", err)
	}
	if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Log a Meal Out"}).Click(); err != nil {
		t.Fatalf("log a Meal Out: %v", err)
	}
	b.SeesNotice(t, "Meal Out logged for snack on Fri, Nov 6.")
	if err := expect.Locator(b.Locator("#today-plan")).ToContainText("Meal Out"); err != nil {
		t.Errorf("Today doesn't show the Meal Out: %v", err)
	}
	notice := b.Notices().First()
	undo := notice.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Undo"})
	closeButton := notice.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Close"})
	undoBox, err := undo.BoundingBox()
	if err != nil || undoBox == nil {
		t.Fatalf("find Undo: %v", err)
	}
	closeBox, err := closeButton.BoundingBox()
	if err != nil || closeBox == nil {
		t.Fatalf("find Close: %v", err)
	}
	if undoBox.Height < 44 || undoBox.X+undoBox.Width+8 > closeBox.X {
		t.Errorf("Undo at %+v isn't a full target kept apart from Close at %+v", *undoBox, *closeBox)
	}
	b.Shot(t, "notice-undo")

	if _, err := b.Evaluate(`() => document.querySelectorAll("#notices .notice").forEach((n) => n.getAnimations().forEach((a) => a.finish()))`); err != nil {
		t.Fatalf("run the Notice's animations out: %v", err)
	}
	if err := expect.Locator(b.Notices()).ToHaveCount(1); err != nil {
		t.Fatalf("the Notice with Undo goes when its time would run out: %v", err)
	}
	if err := undo.Click(); err != nil {
		t.Fatalf("press Undo: %v", err)
	}
	b.SeesNotice(t, "Reported change removed from snack on Fri, Nov 6.")
	if err := expect.Locator(b.Locator("#today-plan")).Not().ToContainText("Meal Out"); err != nil {
		t.Errorf("Today still shows the Meal Out: %v", err)
	}
	if err := expect.Locator(b.Notices().GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Undo"})).ToHaveCount(0); err != nil {
		t.Errorf("the removal's Notice offers Undo: %v", err)
	}
}
