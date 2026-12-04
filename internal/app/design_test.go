package app_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// A group's heading is its title alone, on a page and in a side sheet: the Recipe
// Library, a Recipe, a Run and the Ingredients.
func TestAGroupsHeadingIsItsTitle(t *testing.T) {
	s := kitchenWith(t, rice)
	s.WritesRecipe(riceBowl())
	recipe := s.Page().Path
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	run := s.Page().Path

	heading := regexp.MustCompile(`<h2 class="section-heading">([^<]*)</h2>`)
	for path, want := range map[string]string{"/recipes": "Recipe Drafts to check", recipe: "Per Portion", run: "Trace", "/ingredients": "Your Ingredients"} {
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
// header, sits within 300px of the top; the page's eyebrow sits in the top bar.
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
		if got := measure(t, b, `document.querySelector(".page-header .eyebrow").getBoundingClientRect().bottom - document.querySelector(".topbar").getBoundingClientRect().bottom`); got > 0 {
			t.Errorf("%s's eyebrow ends %vpx below the top bar, want it in the bar", path, got)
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
