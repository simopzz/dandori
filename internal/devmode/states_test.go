package devmode

import "testing"

// The screenshot tour opens a sheet over its page, so every sheet of States names one,
// and no page does.
func TestEverySheetOfTheStatesNamesThePageItOpensOver(t *testing.T) {
	for _, s := range States {
		if s.IsSheet() != (len(s.Openers) > 0) {
			t.Errorf("%s %s: a sheet names what it opens from as Openers, and only a sheet: Openers are %q", s.User.Email, s.Path, s.Openers)
		}
	}
}
