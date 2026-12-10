package devmode

import "testing"

// The screenshot tour opens a sheet over its page, so every sheet of States names one,
// and no page does.
func TestEverySheetOfTheStatesNamesThePageItOpensOver(t *testing.T) {
	for _, s := range States {
		if s.IsSheet() != (len(s.Over) > 0) {
			t.Errorf("%s %s: a sheet names the page it opens over as Over, and only a sheet: Over is %q", s.User.Email, s.Path, s.Over)
		}
	}
}
