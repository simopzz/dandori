package app_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// Every page is in the app shell, the signed-out sign-in page as well.
func TestAppShellLinksAnInstallableManifest(t *testing.T) {
	h := apptest.Start(t)

	page := h.Get(t, "/sign-in")
	if page.StatusCode != http.StatusOK {
		t.Fatalf("GET /sign-in status = %d, want 200", page.StatusCode)
	}
	if !strings.Contains(page.Body, `<link rel="manifest" href="/manifest.webmanifest"`) {
		t.Errorf("app shell does not link the manifest:\n%s", page.Body)
	}
	if !strings.Contains(page.Body, "/static/htmx.min.js") {
		t.Errorf("app shell does not load HTMX:\n%s", page.Body)
	}

	res := h.Get(t, "/manifest.webmanifest")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET manifest status = %d, want 200", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("manifest Content-Type = %q", ct)
	}
	var manifest struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
	}
	if err := json.Unmarshal([]byte(res.Body), &manifest); err != nil {
		t.Fatalf("manifest is not JSON: %v", err)
	}
	if manifest.Name != "Dandori" || manifest.StartURL != "/" || manifest.Display != "standalone" {
		t.Errorf("manifest = %+v", manifest)
	}
	sizes := map[string]bool{}
	for _, icon := range manifest.Icons {
		sizes[icon.Sizes] = true
		if got := h.Get(t, icon.Src); got.StatusCode != http.StatusOK {
			t.Errorf("icon %s status = %d", icon.Src, got.StatusCode)
		}
	}
	if !sizes["192x192"] || !sizes["512x512"] {
		t.Errorf("manifest icons %v lack 192x192 and 512x512", sizes)
	}

	if sw := h.Get(t, "/sw.js"); sw.StatusCode != http.StatusOK {
		t.Errorf("service worker status = %d", sw.StatusCode)
	}
}

func TestBrowserAppShellRegistersItsServiceWorker(t *testing.T) {
	b := apptest.Start(t).Browser(t)
	b.Open(t, "/sign-in")
	scope, err := b.Evaluate(`Promise.race([
		navigator.serviceWorker.ready.then((r) => new URL(r.scope).pathname),
		new Promise((resolve) => setTimeout(() => resolve("none in 5s"), 5000)),
	])`)
	if err != nil || scope != "/" {
		t.Errorf("service worker scope = %v (err %v), want /", scope, err)
	}
}

func TestTodayIsServedInTheAppShell(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")

	page := h.Get(t, "/")
	if page.StatusCode != http.StatusOK || page.Path != "/" {
		t.Fatalf("GET / = %d at %s, want 200 at /", page.StatusCode, page.Path)
	}
	if got := apptest.Text(page.Body); !strings.Contains(got, "Today") {
		t.Errorf("/ does not show Today: %s", got)
	}
	if !strings.Contains(page.Body, `<nav class="shell"`) {
		t.Errorf("Today is not rendered in the app shell:\n%s", page.Body)
	}
}

// Every signed-in page has the same tabs, Today first, and marks its own; Runs sits apart
// from them, at the rail's foot.
func TestEverySignedInPageHasTheSameTabs(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	tab := regexp.MustCompile(`(?s)<a class="tab" href="([^"]+)"( aria-current="page")?>.*?<span>([^<]+)</span>`)

	for path, current := range map[string]string{"/": "Today", "/plan": "Cycle", "/recipes": "Recipes", "/kitchen": "Kitchen", "/profile": "Profile", "/runs": ""} {
		page := h.Get(t, path)
		var labels []string
		marked := ""
		for _, m := range tab.FindAllStringSubmatch(page.Body, -1) {
			labels = append(labels, m[3])
			if m[2] != "" {
				marked = m[3]
			}
		}
		if got := strings.Join(labels, ", "); got != "Today, Cycle, Recipes, Kitchen, Profile" {
			t.Errorf("%s's tabs are %q, want Today, Cycle, Recipes, Kitchen, Profile", path, got)
		}
		if marked != current {
			t.Errorf("%s marks %q as the current tab, want %q", path, marked, current)
		}
	}
}

// The shell's tabs lead to pages for a signed-in User who has chosen their Language, so
// the pages before have none; the Profile marks its own.
func TestTheShellHasTabsOnceTheLanguageIsChosen(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	if page := h.Get(t, "/sign-in"); strings.Contains(page.Body, `class="tab`) {
		t.Errorf("sign-in shows the shell's tabs:\n%s", page.Body)
	}
	if page := h.SignIn(t, "ada@example.com"); strings.Contains(page.Body, `class="tab`) {
		t.Errorf("the Language choice shows the shell's tabs:\n%s", page.Body)
	}

	h.ChooseLanguage(t, h.Get(t, "/language"), "English")
	page := h.Get(t, "/profile")
	if !strings.Contains(page.Body, `href="/profile" aria-current="page"`) {
		t.Errorf("the Profile does not mark its tab as current:\n%s", page.Body)
	}
}

// On a phone the bottom tabs fit the screen, Runs not among them: the Profile links it.
func TestBrowserPhoneTabsFitAndTheProfileLinksRuns(t *testing.T) {
	b := signedUpBrowser(t)
	if err := b.SetViewportSize(360, 740); err != nil {
		t.Fatalf("size the page as a phone: %v", err)
	}
	b.Open(t, "/")
	shell := b.Locator("nav.shell")
	fits, err := shell.Evaluate(`nav => [...nav.querySelectorAll(".tab")].filter((a) => a.checkVisibility()).every((a) => a.scrollWidth <= a.clientWidth && a.getBoundingClientRect().right <= window.innerWidth) && nav.scrollWidth <= nav.clientWidth`, nil)
	if err != nil {
		t.Fatalf("measure the tabs: %v", err)
	}
	if fits != true {
		t.Error("the bottom tabs overflow a phone's screen")
	}
	runs := shell.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Runs"})
	if visible, err := runs.IsVisible(); err != nil || visible {
		t.Errorf("Runs is among a phone's bottom tabs (visible %v, err %v)", visible, err)
	}

	b.Open(t, "/profile")
	if err := b.Locator("main").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Runs"}).Click(); err != nil {
		t.Fatalf("follow the Profile's link to the Runs: %v", err)
	}
	b.IsAt(t, "/runs")
}

// On desktop Runs sits at the rail's foot, apart from the tabs above it.
func TestBrowserDesktopRailHasRunsAtItsFoot(t *testing.T) {
	b := signedUpBrowser(t)
	if err := b.SetViewportSize(1280, 800); err != nil {
		t.Fatalf("size the page as a desktop: %v", err)
	}
	b.Open(t, "/")
	shell := b.Locator("nav.shell")
	box := func(l playwright.Locator) *playwright.Rect {
		t.Helper()
		r, err := l.BoundingBox()
		if err != nil || r == nil {
			t.Fatalf("measure %v: %v", l, err)
		}
		return r
	}
	rail := box(shell)
	profile := box(shell.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Profile"}))
	runs := box(shell.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Runs"}))
	above := runs.Y - (profile.Y + profile.Height)
	below := rail.Y + rail.Height - (runs.Y + runs.Height)
	if below >= above {
		t.Errorf("Runs isn't at the rail's foot: %.0fpx below Profile, %.0fpx above the rail's end", above, below)
	}
}

func TestAppShellServesItsFonts(t *testing.T) {
	h := apptest.Start(t)

	css := h.Get(t, "/static/app.css").Body
	fonts := 0
	for _, part := range strings.Split(css, "url(")[1:] {
		src, _, ok := strings.Cut(part, ")")
		if !ok {
			t.Fatalf("app.css has a url( with no closing parenthesis: %.40s", part)
		}
		if !strings.HasSuffix(src, ".woff2") {
			continue
		}
		fonts++
		if res := h.Get(t, "/static/"+src); res.StatusCode != http.StatusOK {
			t.Errorf("font %s status = %d", src, res.StatusCode)
		}
	}
	if fonts != 3 {
		t.Errorf("app.css loads %d fonts, want Hanken Grotesk latin and latin-ext and Zen Kaku Gothic New's kanji", fonts)
	}
}
