package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

func dietaryRestrictionsOnForm(t *testing.T, page string) (exclusions, allergies string) {
	t.Helper()
	f := apptest.Form(t, page, "profile-foods")
	return f.Get("exclusions"), f.Get("allergies")
}

func TestDietaryRestrictionsAreSavedNormalisedAndCleared(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	s.Sees("Exclusions and allergies")
	if ex, al := dietaryRestrictionsOnForm(t, s.Page().Body); ex != "" || al != "" {
		t.Errorf("a new User's exclusions and allergies are %q and %q, want both empty", ex, al)
	}

	s.SavesDietaryRestrictions(" Peanuts ,\r\nshellfish; PEANUTS\r\n\r\n", "Sesame   Seeds\r\nfiocchi d’avena")
	s.IsAt("/profile")
	s.SeesNotice("Profile saved.")
	wantEx, wantAl := "peanuts\nshellfish", "sesame seeds\nfiocchi d'avena"
	if ex, al := dietaryRestrictionsOnForm(t, s.Page().Body); ex != wantEx || al != wantAl {
		t.Errorf("the saved exclusions and allergies show %q and %q, want %q and %q", ex, al, wantEx, wantAl)
	}

	s.SavesDietaryRestrictions("", "fiocchi d'avena")
	s.SeesNotice("Profile saved.")
	s.Open("/profile")
	if ex, al := dietaryRestrictionsOnForm(t, s.Page().Body); ex != "" || al != "fiocchi d'avena" {
		t.Errorf("with the exclusions cleared they show %q and %q, want none and fiocchi d'avena", ex, al)
	}

	s.SavesDietaryRestrictions("", " , ")
	s.Open("/profile")
	if ex, al := dietaryRestrictionsOnForm(t, s.Page().Body); ex != "" || al != "" {
		t.Errorf("with both cleared they show %q and %q, want both empty", ex, al)
	}
}

// Dietary Restrictions are Food Terms: once one is written, the Language stays.
func TestTheLanguageStaysOnceAnExclusionOrAnAllergyIsWritten(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, exclusions, allergies string }{
		{"an exclusion", "liver", ""},
		{"an allergy", "", "peanuts"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := profileOf(t, "ada@example.com")
			s.SavesDietaryRestrictions(c.exclusions, c.allergies)
			s.TheLanguageStays()
			s.Open("/profile")
			s.Sees("Exclusions and allergies")
		})
	}
}

// Each section saves without a reload, so the Language's must follow on the page open.
func TestBrowserTheLanguageStaysAsSoonAsAnAllergyIsSaved(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/profile")
	expect := playwright.NewPlaywrightAssertions()
	language := b.Locator("#profile-language")
	choice := language.Locator("input[name=language]")
	saves := func(allergies string) {
		t.Helper()
		if err := b.Locator("textarea[name=allergies]").Fill(allergies); err != nil {
			t.Fatalf("type the allergies: %v", err)
		}
		b.Click(t, "Save exclusions and allergies")
	}

	saves("peanuts")
	if err := expect.Locator(language).ToContainText("so it stays"); err != nil {
		t.Errorf("the Language isn't stated as staying: %v", err)
	}
	if err := expect.Locator(choice).ToHaveCount(0); err != nil {
		t.Errorf("a Language that stays is still offered: %v", err)
	}
	saves("")
	if err := expect.Locator(choice).ToHaveCount(2); err != nil {
		t.Errorf("with the last allergy cleared, the Language isn't offered again: %v", err)
	}
}

func TestTheDietaryRestrictionsSectionAnswersHTMXWithItself(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	form := apptest.Form(t, s.Page().Body, "profile-foods")
	form.Values.Set("exclusions", "Liver; LIVER, kidneys")
	form.Values.Set("allergies", "Peanuts")

	saved := s.HTMXPostForm(t, form.Action, form.Values)
	if saved.StatusCode != http.StatusOK || strings.Contains(saved.Body, "<html") {
		t.Fatalf("saving exclusions and allergies answered %d, want 200 and a fragment:\n%s", saved.StatusCode, saved.Body)
	}
	if ex, al := dietaryRestrictionsOnForm(t, saved.Body); ex != "liver\nkidneys" || al != "peanuts" {
		t.Errorf("the saved section shows %q and %q, want normalised", ex, al)
	}
	if notices := apptest.Notices(t, saved.Body); !slices.Equal(notices, []string{"Profile saved."}) {
		t.Errorf("saving exclusions and allergies confirms %q", notices)
	}
}
