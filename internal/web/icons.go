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
	// Runs: a Run's activity, as bars rising.
	"activity": "M4 17v-3 M8 17v-6 M12 17v-9 M16 17v-13",
	// Recipes: an open book, two pages.
	"book-open": "M2 4h7v13H2z M11 4h7v13h-7z",
	// A floating Notice: done as asked.
	"check": "M4 10l4 4 8-8",
	// Plan: a calendar page.
	"calendar": "M3 5h14v12H3z M3 9h14 M7 3v2 M13 3v2",
	// Today: a day's page, one cell marked.
	"calendar-day": "M3 5h14v12H3z M3 9h14 M7 3v2 M13 3v2 M7 12h2v2H7z",
	"chevron-down": "M5 8l5 5 5-5",
	// The way to the days out of view in the Plan's grid.
	"arrow-left":  "M17 10H4 M9 5l-5 5 5 5",
	"arrow-right": "M3 10h13 M11 5l5 5-5 5",
	// Kitchen: a crate, its lid and its label.
	"package": "M3 7h14v10H3z M2 4h16v3H2z M8 11h4",
	// Catalog: a shopping basket.
	"shopping-basket": "M2 8h16l-2 9H4z M6 8l3-5 M14 8l-3-5",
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
	// Worth weighing, changed from the Plan: a square dot.
	"changed": "M8 8h4v4H8z",
	// A Portion eaten back to back: two arrows, there and back.
	"repeat": "M3 7h13 M13 4l3 3-3 3 M17 13H4 M7 10l-3 3 3 3",
	// A Portion made for after the Cycle: a snowflake, as it waits in the freezer.
	"snowflake": "M10 2v16 M3 6l14 8 M3 14l14-8 M8 3l2 2 2-2 M8 17l2-2 2 2",
	// Where a Slot's Portion comes from, in the Plan's grid. Cooked that day: a flame,
	// its tip high on the right, a lower tongue on the left, a small one inside at
	// its foot.
	"flame": "M6 18h8l2-4v-4l-5-8v5L8 5l-4 6v3z M8 18v-3l2-3 2 3v3",
	// A Prep Session logged not prepared: the flame's outline, struck through.
	"flame-off": "M6 18h8l2-4v-4l-5-8v5L8 5l-4 6v3z M2 2l16 16",
	// Kept in the fridge since the day it was cooked: a tall door, its freezer above and
	// a handle on each.
	"fridge": "M5 2h10v16H5z M5 7h10 M8 4v1 M8 9v3",
	// A Meal Out: out through a door.
	"meal-out": "M3 3h8v14H3z M8 10h10 M15 7l3 3-3 3",
	// A Slot skipped: an empty plate, struck through.
	"skipped": "M3 3h14v14H3z M3 17L17 3",
	// A day more than 25% off its Targets: a beam tipped on its post.
	"scale": "M10 5v12 M6 17h8 M3 9l14-5 M2 13h4 M14 9h4",
	"plus":  "M10 3v14 M3 10h14",
	// A search: a square glass and its handle.
	"search": "M3 3h9v9H3z M12 12l5 5",
	// Profile: a head over shoulders.
	"user": "M7 3h6v6H7z M3 17v-4h14v4",
	// The kinds of appliance (domain.ApplianceKinds), each named by its code. An oven:
	// knobs over its door's window.
	"oven": "M3 3h14v14H3z M3 7h14 M6 10h8v4H6z M6 5h1 M10 5h1",
	// A hob: two rings of burners over the top.
	"hob": "M2 7h16v10H2z M5 10h3v3H5z M12 10h3v3h-3z",
	// A microwave: its window and buttons.
	"microwave": "M2 4h16v12H2z M5 7h7v6H5z M15 7v1 M15 11v1",
	// An air fryer: its basket drawer, handle out.
	"air_fryer": "M4 3h12v14H4z M4 9h12 M8 13h4",
	// A pressure cooker: its valve on a locked lid, handles out.
	"pressure_cooker": "M4 8h12v9H4z M3 6h14 M1 10h3 M16 10h3 M10 3v3",
	// A slow cooker: a low pot with a lid, on its feet.
	"slow_cooker": "M3 8h14v7H3z M2 6h16 M9 4h2 M5 15v2 M15 15v2",
	// A blender: a jug on its base.
	"blender": "M6 3h8l-1 9H7z M5 12h10v5H5z",
	// A food processor: a bowl with its blade, on a base.
	"food_processor": "M4 3h12v8H4z M7 8l6-2 M4 13h12v4H4z",
	// A stand mixer: its head over the bowl.
	"stand_mixer": "M3 3h11v4H3z M14 3v14 M5 17h12 M5 10h7l-1 5H6z",
	// A grill: a griddle's ridges, its handle out.
	"grill": "M2 5h12v12H2z M5 8v6 M8 8v6 M11 8v6 M14 11h4",
	// A toaster: two slices up, its lever at the side.
	"toaster": "M3 9h14v8H3z M6 4h3v5 M11 4h3v5 M17 12h1",
	// A steamer: steam over a stacked basket.
	"steamer": "M3 10h14v7H3z M3 13h14 M7 3v4 M10 3v4 M13 3v4",
	// The kinds of Slot (domain.SlotKinds), each named by its code. A cup of
	// coffee, steaming.
	"breakfast": "M3 9h11v8H3z M14 11h3v4h-3 M7 3v3 M10 3v3",
	// A fork and a knife.
	"lunch": "M6 2v16 M3 2v5h6V2 M14 2h2v8h-2 M14 2v16",
	// An apple, its stalk and leaf.
	"snack": "M4 7h12v10H4z M10 7V3 M10 4l3-2",
	// A cloche over a plate.
	"dinner": "M2 16h16 M4 13h12v-3l-3-3H7l-3 3z M10 4v3",
}
