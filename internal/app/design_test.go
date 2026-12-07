package app_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// A group's heading is its title alone, on a page and in a side sheet: the Recipe
// Library, a Recipe and the Ingredients.
func TestAGroupsHeadingIsItsTitle(t *testing.T) {
	s := kitchenWith(t, rice)
	s.WritesRecipe(riceBowl())
	recipe := s.Page().Path
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)

	heading := regexp.MustCompile(`<h2 class="section-heading">([^<]*)</h2>`)
	for path, want := range map[string]string{"/recipes": "Recipe Drafts to check", recipe: "Per Portion", "/ingredients": "Your Ingredients"} {
		s.Open(path)
		if m := heading.FindStringSubmatch(s.Page().Body); m == nil || m[1] != want {
			t.Errorf("%s's first group heading = %v, want %q alone", path, m, want)
		}
	}
	if sheet := s.HTMXGet(t, "/ingredients/sheet"); !strings.Contains(sheet.Body, `<h2 class="section-heading">Your Ingredients</h2>`) {
		t.Errorf("the Ingredients side sheet's heading isn't its title alone:\n%s", sheet.Body)
	}
}

// On a phone the top bar is slim on every page, so its first content, after the page's
// header, sits within 300px of the top; the page's dateline sits in the top bar.
func TestBrowserTheTopBarIsSlim(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatalf("size the page as a phone: %v", err)
	}
	b.SignUp(t, "ada@example.com")

	for _, path := range []string{"/", "/recipes", "/kitchen", "/ingredients", "/profile", "/runs"} {
		b.Open(t, path)
		if got := measure(t, b, `document.querySelector("main .page-header").nextElementSibling.getBoundingClientRect().top`); got > 300 {
			t.Errorf("%s's first content starts %vpx down, want at most 300", path, got)
		}
		if got := measure(t, b, `document.querySelector(".dateline").getBoundingClientRect().bottom - document.querySelector(".topbar").getBoundingClientRect().bottom`); got > 0 {
			t.Errorf("%s's dateline ends %vpx below the top bar, want it in the bar", path, got)
		}
	}
}

// On desktop the page's dateline is in the rail's head, under the wordmark, on one line,
// before signing in and after, in English and Italian: nothing is above a page's title,
// and its first Section's rule lands on a line of the grid.
func TestBrowserTheDatelineIsInTheRail(t *testing.T) {
	for _, tt := range []struct{ language, recipes string }{
		{"English", "レシピ · Wed, May 19"},
		{"Italiano", "レシピ · Mer 19 Mag"},
	} {
		t.Run(tt.language, func(t *testing.T) {
			h := apptest.Start(t)
			h.Invite("ada@example.com")
			b := h.Browser(t)
			if err := b.SetViewportSize(1280, 900); err != nil {
				t.Fatalf("size the page as a desktop: %v", err)
			}
			// One of the widest dates.
			b.SetClock(t, time.Date(2027, time.May, 19, 10, 0, 0, 0, h.Clock.Now().Location()))

			inTheRail := func(path string) {
				t.Helper()
				const line = `const line = document.querySelector(".dateline").getBoundingClientRect(), text = document.createRange(); text.selectNodeContents(document.querySelector(".dateline"));`
				const mark = `const mark = document.querySelector(".shell .wordmark-latin").getBoundingClientRect();`
				for what, script := range map[string]string{
					"starts above the wordmark's end by":       `mark.bottom - line.top`,
					"starts apart from the wordmark's left by": `Math.abs(mark.left - line.left)`,
					"ends below the rail's head by":            `line.bottom - 3 * parseFloat(getComputedStyle(document.body).backgroundSize)`,
					"runs past its hairline by":                `text.getBoundingClientRect().right - line.right`,
					"is taller than one line by":               `text.getBoundingClientRect().height - 24`,
				} {
					if got := measure(t, b, `{ `+line+mark+` return `+script+` }`); got > 0.5 {
						t.Errorf("%s's dateline %s %vpx", path, what, got)
					}
				}
			}
			b.Open(t, "/sign-in")
			inTheRail("/sign-in")
			b.SignIn(t, "ada@example.com")
			b.ChooseLanguage(t, tt.language, "Continue")
			b.IsAt(t, "/")

			for _, path := range []string{"/", "/recipes", "/ingredients", "/profile"} {
				b.Open(t, path)
				inTheRail(path)
			}
			b.Open(t, "/recipes")
			b.Sees(t, tt.recipes)
			b.Open(t, "/profile")
			if got := measure(t, b, `document.querySelector(".section-heading").getBoundingClientRect().bottom % parseFloat(getComputedStyle(document.body).backgroundSize)`); got > 2 {
				t.Errorf("the first Section's rule ends %vpx past a line of the grid, want on it", got)
			}
		})
	}
}

// Today's next time fits its column at its widest, "@ 10:00 pm", on the narrowest phone
// and on desktop.
func TestBrowserTheWidestNextTimeFits(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 12:40")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	b.Sees(t, "1:00")
	if _, err := b.Evaluate(`() => { const clock = document.querySelector(".hero-time time").firstChild; clock.data = clock.data.replace("1:00", "10:00") }`); err != nil {
		t.Fatalf("set the widest time: %v", err)
	}
	for _, width := range []int{320, 390, 900, 1280} {
		if err := b.SetViewportSize(width, 844); err != nil {
			t.Fatalf("size the page: %v", err)
		}
		if got := measure(t, b, `{ const time = document.querySelector(".hero-time"), text = document.createRange(); text.selectNodeContents(time); return text.getBoundingClientRect().right - time.getBoundingClientRect().right }`); got > 0 {
			t.Errorf("at %dpx the next time runs %vpx past its column", width, got)
		}
	}
}

// measure is the number `script` works out on `b`'s page.
func measure(t *testing.T, b *apptest.Browser, script string) float64 {
	t.Helper()
	got, err := b.Evaluate("() => " + script)
	if err != nil {
		t.Fatalf("measure %s: %v", script, err)
	}
	switch v := got.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	t.Fatalf("measure %s: %v is not a number", script, got)
	return 0
}
