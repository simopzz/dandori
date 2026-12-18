package app_test

import (
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// comesBack makes the page visible again, as bringing its tab back does.
func comesBack(t *testing.T, b *apptest.Browser) {
	t.Helper()
	if _, err := b.Evaluate(`document.dispatchEvent(new Event("visibilitychange"))`); err != nil {
		t.Fatalf("make the page visible again: %v", err)
	}
}

// listensForRefresh returns a wait for Today's refresh to reach `stage`, an htmx
// lifecycle name.
func listensForRefresh(t *testing.T, b *apptest.Browser, stage string) func() {
	t.Helper()
	if _, err := b.Evaluate(`e => void (window.refreshed = new Promise(r => document.addEventListener(e, () => setTimeout(r), { once: true })))`, stage); err != nil {
		t.Fatalf("listen for the refresh: %v", err)
	}
	return func() {
		t.Helper()
		if _, err := b.Evaluate(`window.refreshed`); err != nil {
			t.Fatalf("wait for the refresh: %v", err)
		}
	}
}

// Today brought back the next afternoon shows the Slot now, and keeps listing what was
// assumed since the evening before. A reload after it lists the same: the refresh was
// no visit.
func TestBrowserTodayRefreshesWhenItComesBack(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 19:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	hero := b.Locator(".hero time")
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(hero).ToHaveAttribute("datetime", "2026-11-05T20:00"); err != nil {
		t.Fatalf("Thursday evening's Today doesn't lead with the lasagne's thaw: %v", err)
	}

	s.At("Fri 14:00")
	comesBack(t, b)
	if err := expect.Locator(hero).ToHaveAttribute("datetime", "2026-11-06T13:00"); err != nil {
		t.Errorf("Today brought back doesn't lead with lunch: %v", err)
	}
	b.SeesInTurn(t, "Rice bowl prepared", "Since you last looked", "Thursday, November 5", "Out of the freezer: lasagne")

	b.Open(t, "/")
	b.SeesInTurn(t, "Since you last looked", "Thursday, November 5", "Out of the freezer: lasagne")
}

// While a sheet is open, coming back leaves Today as it is: the next time does
// refresh it.
func TestBrowserTodayKeepsStillWhileASheetIsOpen(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 09:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	if n, err := b.Locator(".board-link", playwright.PageLocatorOptions{HasText: "Snack"}).Count(); err != nil || n != 0 {
		t.Errorf("the snack's line, with no steps to open, is %d links (%v), want only its pencil", n, err)
	}
	if err := b.Locator(".row-split-edit", playwright.PageLocatorOptions{HasText: "snack"}).Click(); err != nil {
		t.Fatalf("open the snack's sheet: %v", err)
	}
	sheet := b.Locator("#slot-deviation")
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(sheet).ToBeVisible(); err != nil {
		t.Fatalf("the snack's sheet doesn't open: %v", err)
	}

	hero := b.Locator(".hero time")
	before, err := hero.GetAttribute("datetime")
	if err != nil {
		t.Fatalf("read the hero's time: %v", err)
	}

	s.At("Fri 18:00")
	held := b.Hold(t, "/?*")
	comesBack(t, b)
	if _, err := b.Evaluate(`document.querySelector("#slot-deviation").close()`); err != nil {
		t.Fatalf("close the sheet: %v", err)
	}
	comesBack(t, b)
	held.Release()
	if err := expect.Locator(hero).Not().ToHaveAttribute("datetime", before); err != nil {
		t.Errorf("Today brought back with no sheet open doesn't refresh: %v", err)
	}
	if n := held.Count(); n != 1 {
		t.Errorf("Today asked for itself %d times, want once: not while the sheet was open", n)
	}
}

// Signed out meanwhile, Today brought back stays as it was rather than swap in sign-in.
func TestBrowserTodayStaysWhenItsRefreshIsSentToSignIn(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 14:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	if err := b.Context().ClearCookies(); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	refreshed := listensForRefresh(t, b, "htmx:before:response")
	s.At("Fri 15:00")
	comesBack(t, b)
	refreshed()
	b.SeesInTurn(t, "NOW · LUNCH", "Rice bowl", "Rice bowl prepared")
}

// Today left while its refresh is in flight, whose answer htmx then reports on the
// document, throws nothing: Browser fails the test on a page error.
func TestBrowserTodayLeftDuringItsRefreshThrowsNothing(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	if _, err := b.Evaluate(`() => document.addEventListener("htmx:before:request", () => document.querySelector("#today").remove(), { once: true })`); err != nil {
		t.Fatalf("leave Today as its refresh is sent: %v", err)
	}
	refreshed := listensForRefresh(t, b, "htmx:finally:request")
	comesBack(t, b)
	refreshed()
}

// A row of what was assumed, opened, stays open through a refresh.
func TestBrowserTodayRefreshKeepsARowOpen(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 14:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	if err := b.Locator("summary", playwright.PageLocatorOptions{HasText: "Rice bowl prepared"}).Click(); err != nil {
		t.Fatalf("open the lunch's row: %v", err)
	}
	refreshed := listensForRefresh(t, b, "htmx:after:swap")
	s.At("Fri 15:00")
	comesBack(t, b)
	refreshed()
	usedUp := b.Locator("details", playwright.PageLocatorOptions{HasText: "Rice bowl prepared"}).GetByText("Used up")
	if err := playwright.NewPlaywrightAssertions().Locator(usedUp).ToBeVisible(); err != nil {
		t.Errorf("the lunch's row closes on a refresh: %v", err)
	}
}
