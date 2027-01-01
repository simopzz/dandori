package web

import (
	"context"
	"fmt"
	"io"

	"github.com/a-h/templ"
)

// Icon is a line icon, inline, in the text colour. It is decorative: say what it means in
// text next to it or in an aria-label. A `name` missing from icons fails the render, so a
// typo shows up in tests, not as a blank.
func Icon(name string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		d, ok := icons[name]
		if !ok {
			return fmt.Errorf("web: no icon %q in icons.go", name)
		}
		_, err := io.WriteString(w, `<svg class="icon" aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square"><path d="`+d+`"/></svg>`)
		return err
	})
}

// icons are paths on a 20×20 grid, stroked 2 wide with square ends: straight lines on
// whole units, so they stay crisp, and square where a circle would be, as the Grid is.
// Add one by drawing it here.
var icons = map[string]string{
	// A square around the letter i: field help.
	"info": "M3 3h14v14H3z M10 9v5 M10 6v0",
	// The landing page's video: play it.
	"play": "M6 3v14l10-7z",
	// Runs: a Run's activity, as bars rising.
	"activity": "M4 17v-3 M8 17v-6 M12 17v-9 M16 17v-13",
	// Recipes: an open book, two pages.
	"book-open": "M2 4h7v13H2z M11 4h7v13h-7z",
	// A floating Notice: done as asked.
	"check": "M4 10l4 4 8-8",
	// Cycle: a calendar page.
	"calendar": "M3 5h14v12H3z M3 9h14 M7 3v2 M13 3v2",
	// Today: a day's page, one cell marked.
	"calendar-day": "M3 5h14v12H3z M3 9h14 M7 3v2 M13 3v2 M7 12h2v2H7z",
	"chevron-down": "M5 8l5 5 5-5",
	// The way to the days out of view in the Plan's grid.
	"arrow-left":  "M17 10H4 M9 5l-5 5 5 5",
	"arrow-right": "M3 10h13 M11 5l5 5-5 5",
	// Kitchen: a crate, its lid and its label.
	"package": "M3 7h14v10H3z M2 4h16v3H2z M8 11h4",
	// The Grocery List: a list, a box before each line.
	"list": "M3 5h1v1H3z M8 5h9 M3 10h1v1H3z M8 10h9 M3 15h1v1H3z M8 15h9",
	// A Count: tally marks, struck through.
	"tally": "M4 4v12 M8 4v12 M12 4v12 M16 4v12 M2 13l16-6",
	// A Portion: a bowl, still warm.
	"bowl": "M2 10h16l-3 7H5z M7 7V3 M12 7V3",
	// Pasting a recipe: a clipboard, its page written on.
	"clipboard": "M4 4h12v14H4z M7 2h6v3H7z M7 9h6 M7 13h6",
	// Writing a Recipe: a pencil.
	"pencil": "M13 3l4 4-9 9H4v-4z M11 5l4 4",
	// Worth weighing, under a Target: a triangle pointing down.
	"under": "M4 6h12l-6 8z",
	// Worth weighing, over a Target: a triangle pointing up.
	"over": "M4 14h12l-6-8z",
	// Worth weighing, changed from the Plan: a solid square.
	"changed": "M6 6h8v8H6z M8 8h4v4H8z M10 10v0",
	// A Portion eaten back to back: two arrows, there and back.
	"repeat": "M3 7h13 M13 4l3 3-3 3 M17 13H4 M7 10l-3 3 3 3",
	// A Slot that takes cooking time, in the Plan's grid: a flame, its tip high on the
	// right, a lower tongue on the left, a small one inside at its foot.
	"flame": "M6 18h8l2-4v-4l-5-8v5L8 5l-4 6v3z M8 18v-3l2-3 2 3v3",
	// A Prep Session logged not prepared: the flame's outline, struck through.
	"flame-off": "M6 18h8l2-4v-4l-5-8v5L8 5l-4 6v3z M2 2l16 16",
	// A Meal Out: out through a door.
	"meal-out": "M3 3h8v14H3z M8 10h10 M15 7l3 3-3 3",
	// A Slot skipped: an empty plate, struck through.
	"skipped": "M3 3h14v14H3z M3 17L17 3",
	"plus":    "M10 3v14 M3 10h14",
	// Clearing a filter: a cross.
	"x": "M4 4l12 12 M16 4L4 16",
	// A search: a square glass and its handle.
	"search": "M3 3h9v9H3z M12 12l5 5",
	// Profile: a head over shoulders.
	"user": "M7 3h6v6H7z M3 17v-4h14v4",
}
