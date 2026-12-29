package app_test

import (
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// Each Profile section saves on its own, and its button shows what it saves, in the
// User's Language.
func TestEachProfileSectionsButtonNamesIt(t *testing.T) {
	t.Parallel()
	want := map[string]map[string]string{
		"English": {
			"profile-language":   "Save Language",
			"profile-times":      "Save the times of day",
			"profile-targets":    "Save Targets",
			"profile-meal-out":   "Save the Meal Out estimate",
			"profile-foods":      "Save exclusions and allergies",
			"profile-appliances": "Save appliances",
			"profile-brief":      "Save the Planning Brief",
		},
		"Italiano": {
			"profile-language":   "Salva la Lingua",
			"profile-times":      "Salva gli orari",
			"profile-targets":    "Salva gli Obiettivi",
			"profile-meal-out":   "Salva la stima di un Pasto Fuori",
			"profile-foods":      "Salva esclusioni e allergie",
			"profile-appliances": "Salva gli elettrodomestici",
			"profile-brief":      "Salva le indicazioni per la pianificazione",
		},
	}
	for language, buttons := range want {
		t.Run(language, func(t *testing.T) {
			s := profileOf(t, "ada@example.com")
			s.ChangesLanguage(language)
			s.Open("/profile")
			for id, name := range buttons {
				f := apptest.Form(t, s.Page().Body, id)
				if f.Button != name {
					t.Errorf("%s's button shows %q, want %q", id, f.Button, name)
				}
			}
		})
	}
}

// Planning needs the Targets, so their save is the Profile's one filled button until they
// are saved.
func TestOnlyUnsavedTargetsHaveTheProfilesFilledButton(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	filled := func(want int) {
		t.Helper()
		s.Open("/profile")
		if got := strings.Count(s.Page().Body, `class="btn"`); got != want {
			t.Errorf("the Profile has %d filled buttons, want %d", got, want)
		}
	}
	filled(1)
	s.SavesTargets(apptest.TargetsFormValues{Kcal: "2200", Tolerance: "8", Protein: "130", Fibre: "30", Sugar: "50"})
	filled(0)
}
