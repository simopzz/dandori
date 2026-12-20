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

// A State that names a SheetButton is checked in its sheet: the page must have both, and
// the sheet must hold what the State Sees.
func TestAStateWithASheetButtonIsCheckedInItsSheet(t *testing.T) {
	const page = `<main><p>outside</p><button commandfor="other" command="show-modal">Other</button><dialog id="other">elsewhere</dialog>
		<button commandfor="note" command="show-modal">Add a <b>note…</b></button><dialog id="note"><p>the note</p></dialog></main>`
	for _, c := range []struct {
		state State
		shown bool
	}{
		{State{SheetButton: "Add a note…", Sees: "the note"}, true},
		{State{SheetButton: "Add a note…"}, true},
		{State{SheetButton: "Add a note…", Sees: "outside"}, false},
		{State{SheetButton: "Add a note…", Sees: "elsewhere"}, false},
		{State{SheetButton: "Add", Sees: "the note"}, false},
		{State{Sees: "outside"}, true},
		{State{Sees: "nowhere"}, false},
	} {
		if err := c.state.check(page); (err == nil) != c.shown {
			t.Errorf("SheetButton %q, Sees %q: check = %v, want shown %t", c.state.SheetButton, c.state.Sees, err, c.shown)
		}
	}
}
