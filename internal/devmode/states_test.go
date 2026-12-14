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

// A State that names a Fold is checked in it: the page must have the fold, and the fold
// must hold what the State Sees.
func TestAStateWithAFoldIsCheckedInIt(t *testing.T) {
	const page = `<main><p>outside</p><details><summary>Other</summary>elsewhere</details>
		<details><summary>Reject with a <b>note</b> <svg></svg></summary><p>the note</p></details></main>`
	for _, c := range []struct {
		state State
		shown bool
	}{
		{State{Fold: "Reject with a note", Sees: "the note"}, true},
		{State{Fold: "Reject with a note"}, true},
		{State{Fold: "Reject with a note", Sees: "outside"}, false},
		{State{Fold: "Reject with a note", Sees: "elsewhere"}, false},
		{State{Fold: "Reject", Sees: "the note"}, false},
		{State{Sees: "outside"}, true},
		{State{Sees: "nowhere"}, false},
	} {
		if err := c.state.check(page); (err == nil) != c.shown {
			t.Errorf("Fold %q, Sees %q: check = %v, want shown %t", c.state.Fold, c.state.Sees, err, c.shown)
		}
	}
}
