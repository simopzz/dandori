package main

import (
	"testing"

	"github.com/simopzz/dandori/internal/devmode"
)

// A page is the same whichever User's ids and days it shows, so the index compares it
// across Users.
func TestAPageIsTheSameWhateverItsIDsAndDays(t *testing.T) {
	for path, want := range map[string]string{
		"/":                             "/",
		"/plan/cycles/7?day=2026-11-23": "/plan/cycles/{id}?day={day}",
		"/plan/slots/2026-11-26/dinner/deviation/sheet":    "/plan/slots/{day}/dinner/deviation/sheet",
		"/kitchen/movements?ingredient=31&location=fridge": "/kitchen/movements?ingredient={id}&location=fridge",
		"/recipes/paste": "/recipes/paste",
	} {
		if got := pagePattern(path); got != want {
			t.Errorf("pagePattern(%q) = %q, want %q", path, got, want)
		}
	}
}

// The index groups the twins' entries of a page together, in the order pages first come.
func TestTheIndexGroupsEntriesByPage(t *testing.T) {
	entries := []Entry{
		{N: 1, State: devmode.State{User: devmode.Regular, Path: "/plan/cycles/7"}},
		{N: 2, State: devmode.State{User: devmode.Regular, Path: "/kitchen"}},
		{N: 3, State: devmode.State{User: devmode.Italian, Path: "/plan/cycles/8"}},
	}
	gs := groups(entries)
	if len(gs) != 2 || gs[0].Page != "/plan/cycles/{id}" || len(gs[0].Entries) != 2 || gs[0].Entries[1].N != 3 || gs[1].Page != "/kitchen" {
		t.Errorf("groups = %+v", gs)
	}
}

// A screenshot's file name is its path, readable: Today's is "today".
func TestAScreenshotIsNamedForItsPath(t *testing.T) {
	for path, want := range map[string]string{
		"/": "today",
		"/kitchen/move/sheet?ingredient=6&location=freezer": "kitchen-move-sheet-ingredient-6-location-freezer",
	} {
		if got := slug(path); got != want {
			t.Errorf("slug(%q) = %q, want %q", path, got, want)
		}
	}
}
