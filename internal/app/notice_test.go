package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// With no script, a plain post still lands on a page whose floating Notice shows: the
// Profile saved, and a Count from its own page.
func TestBrowserANoticeShowsWithoutJS(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.BrowserWithoutJS(t)
	b.SignUp(t, "ada@example.com")

	b.Open(t, "/profile")
	b.ChooseLanguage(t, "Italiano", "Save Language")
	b.IsAt(t, "/profile")
	b.SeesNotice(t, "Profilo salvato.")
	b.Shot(t, "notice-without-js")

	b.Open(t, "/profile")
	if err := playwright.NewPlaywrightAssertions().Locator(b.Notices()).ToHaveCount(0); err != nil {
		t.Errorf("the Profile confirms again when opened again: %v", err)
	}
}

// A browser fetches the service worker and the static files when it likes, so also
// between a post's redirect and the page the Notice lands on.
func TestANoticeWaitsForAPage(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	for _, path := range []string{"/sw.js", "/manifest.webmanifest", "/static/app.js"} {
		h.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		h.PostForm(t, "/profile/language", url.Values{"language": {"en"}})
		h.Client.CheckRedirect = nil
		h.Get(t, path)
		if page := h.Get(t, "/profile"); !strings.Contains(page.Body, "Profile saved.") {
			t.Errorf("GET %s took the Notice from the page after it", path)
		}
		if again := h.Get(t, "/profile"); strings.Contains(again.Body, "Profile saved.") {
			t.Error("the Notice shows twice")
		}
	}
}

// On a phone with the keyboard up, a Count's floating Notice shows whole above it, over
// the Count sheet, its Close a full touch target that, focused, has the ring an ink
// ground needs.
func TestBrowserANoticeOnAPhoneWithTheKeyboardUp(t *testing.T) {
	b := signedUpBrowser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatalf("size a phone: %v", err)
	}
	b.Open(t, "/kitchen")
	addsRiceInTheBrowser(t, b)
	expect := playwright.NewPlaywrightAssertions()
	b.SeesNotice(t, "Added rice.")
	if _, err := b.Evaluate(`() => document.querySelectorAll("#notices .notice").forEach((n) => n.getAnimations().forEach((a) => a.finish()))`); err != nil {
		t.Fatalf("run adding rice's Notice out: %v", err)
	}
	if err := expect.Locator(b.Notices()).ToHaveCount(0); err != nil {
		t.Fatalf("adding rice's Notice stays once its time has run out: %v", err)
	}

	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Count"})
	if err := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Count"}).First().Click(); err != nil {
		t.Fatalf("open the Count sheet: %v", err)
	}
	if err := sheet.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "rice"}).Click(); err != nil {
		t.Fatalf("choose rice: %v", err)
	}
	stated := sheet.GetByLabel("How much is there")
	if err := expect.Locator(stated).ToBeFocused(); err != nil {
		t.Fatalf("the quantity isn't focused: %v", err)
	}
	// The keyboard takes the bottom of the screen.
	if err := b.SetViewportSize(390, 480); err != nil {
		t.Fatalf("raise the keyboard: %v", err)
	}
	if err := stated.Fill("700"); err != nil {
		t.Fatalf("state the quantity: %v", err)
	}
	if err := stated.Press("Enter"); err != nil {
		t.Fatalf("save the Count: %v", err)
	}
	b.SeesNotice(t, "Counted rice: 700 g in the pantry.")
	b.Shot(t, "notice-phone-keyboard")

	notice := b.Notices().First()
	box, err := notice.BoundingBox()
	if err != nil || box == nil {
		t.Fatalf("find the Notice: %v", err)
	}
	if box.Y < 0 || box.X < 0 || box.Y+box.Height > 480 || box.X+box.Width > 390 {
		t.Errorf("the Notice at %+v isn't whole on the screen above the keyboard", *box)
	}
	onTop, err := notice.Evaluate(`(n) => { const r = n.getBoundingClientRect(); return n.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)) }`, nil)
	if err != nil || onTop != true {
		t.Errorf("the Notice isn't over the Count sheet: %v %v", onTop, err)
	}
	closes := notice.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Close notice"})
	target, err := closes.BoundingBox()
	if err != nil || target == nil {
		t.Fatalf("find the Notice's Close: %v", err)
	}
	if target.Width < 44 || target.Height < 44 {
		t.Errorf("the Notice's Close is %v×%v, want at least 44×44", target.Width, target.Height)
	}
	if err := closes.Focus(); err != nil {
		t.Fatalf("focus the Notice's Close: %v", err)
	}
	if err := expect.Locator(closes).ToHaveCSS("outline-color", "rgb(255, 255, 255)"); err != nil {
		t.Errorf("the focused Close isn't ringed in white: %v", err)
	}
}

// A floating Notice keeps its time as the sheet it shows over closes, from a tap outside
// it: it doesn't start again.
func TestBrowserANoticeKeepsItsTimeAsTheSheetCloses(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/kitchen")
	addsRiceInTheBrowser(t, b)
	expect := playwright.NewPlaywrightAssertions()
	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Count"})
	if err := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Count"}).First().Click(); err != nil {
		t.Fatalf("open the Count sheet: %v", err)
	}
	if err := sheet.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "rice"}).Click(); err != nil {
		t.Fatalf("choose rice: %v", err)
	}
	if err := sheet.GetByLabel("How much is there").Fill("700"); err != nil {
		t.Fatalf("state the quantity: %v", err)
	}
	if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Count"}).Click(); err != nil {
		t.Fatalf("save the Count: %v", err)
	}
	b.SeesNotice(t, "Counted rice: 700 g in the pantry.")
	notice := b.Notices().Filter(playwright.LocatorFilterOptions{HasText: "Counted rice"})
	// Three seconds of its time have gone.
	if _, err := notice.Evaluate(`(n) => n.getAnimations({ subtree: true }).forEach((a) => { a.currentTime = 3000 })`, nil); err != nil {
		t.Fatalf("move the Notice's time on: %v", err)
	}

	// The screen's left edge, halfway down, is outside the sheet on a desktop.
	if err := b.Mouse().Click(8, 360); err != nil {
		t.Fatalf("tap outside the Count sheet: %v", err)
	}
	if err := expect.Locator(sheet).ToBeHidden(); err != nil {
		t.Fatalf("a tap outside doesn't close the Count sheet: %v", err)
	}
	b.SeesNotice(t, "Counted rice: 700 g in the pantry.")
	kept, err := notice.Evaluate(`(n) => n.getAnimations().find((a) => a.animationName === "notice-time")?.currentTime >= 3000`, nil)
	if err != nil {
		t.Fatalf("read the Notice's time: %v", err)
	}
	if kept != true {
		t.Errorf("the Notice's time started again as the sheet closed")
	}
}

// A floating Notice over the page moves into an open sheet as a swap there adds one,
// keeping its time, and closed from its Close there hands focus back to the sheet.
func TestBrowserANoticeKeepsItsTimeAsItMovesIntoASheet(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/kitchen")
	addsRiceInTheBrowser(t, b)
	expect := playwright.NewPlaywrightAssertions()
	added := b.Notices().Filter(playwright.LocatorFilterOptions{HasText: "Added rice."})
	if err := expect.Locator(added).ToBeVisible(); err != nil {
		t.Fatalf("adding rice's Notice isn't over the page: %v", err)
	}
	// A second of its time has gone, and it stands there until it moves.
	if _, err := added.Evaluate(`(n) => n.getAnimations({ subtree: true }).forEach((a) => { a.currentTime = 1000; a.pause() })`, nil); err != nil {
		t.Fatalf("move the Notice's time on: %v", err)
	}

	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Count"})
	if err := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Count"}).First().Click(); err != nil {
		t.Fatalf("open the Count sheet: %v", err)
	}
	if err := sheet.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "rice"}).Click(); err != nil {
		t.Fatalf("choose rice: %v", err)
	}
	if err := sheet.GetByLabel("How much is there").Fill("700"); err != nil {
		t.Fatalf("state the quantity: %v", err)
	}
	if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Count"}).Click(); err != nil {
		t.Fatalf("save the Count: %v", err)
	}
	b.SeesNotice(t, "Counted rice: 700 g in the pantry.")
	if err := expect.Locator(sheet.Locator("#notices").GetByText("Added rice.")).ToBeVisible(); err != nil {
		t.Fatalf("adding rice's Notice didn't move into the Count sheet: %v", err)
	}
	kept, err := added.Evaluate(`(n) => n.getAnimations().find((a) => a.animationName === "notice-time")?.currentTime >= 1000`, nil)
	if err != nil {
		t.Fatalf("read the Notice's time: %v", err)
	}
	if kept != true {
		t.Errorf("the Notice's time started again as it moved into the sheet")
	}

	if err := added.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Close notice"}).Click(); err != nil {
		t.Fatalf("close the Notice: %v", err)
	}
	if err := expect.Locator(added).ToHaveCount(0); err != nil {
		t.Errorf("Close doesn't close the Notice: %v", err)
	}
	focused, err := sheet.Evaluate(`(s) => s.querySelector("[autofocus], input, select, textarea, button") === document.activeElement`, nil)
	if err != nil {
		t.Fatalf("read what has focus: %v", err)
	}
	if focused != true {
		t.Errorf("closing the focused Notice doesn't hand focus back to the Count sheet's first field")
	}
}
