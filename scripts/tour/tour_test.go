package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/story"
)

// What a closed fold or sheet hides isn't shown, until the entry opens the sheet; a
// button that opens none is the entry's problem.
func TestBrowserAnEntryShowsWhatASheetHoldsOnlyByOpeningIt(t *testing.T) {
	pw, err := playwright.Run(&playwright.RunOptions{Verbose: false})
	if err != nil {
		apptest.NotInstalled(t, err)
	}
	defer func() { _ = pw.Stop() }()
	browser, err := pw.Chromium.Launch()
	if err != nil {
		apptest.NotInstalled(t, err)
	}
	ctx, err := browser.NewContext()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<main><p style="text-transform: uppercase">A label</p><textarea>typed</textarea>
			<details><summary>Reject</summary><p>elsewhere</p></details>
			<button>Plain</button>
			<button commandfor="note" command="show-modal">Add a note…</button><dialog id="note"><p>the note</p></dialog></main>`)
	}))
	defer server.Close()
	defer func(p *float64) { patience = p }(patience)
	patience = playwright.Float(500) // the page is there at once

	for _, c := range []struct {
		button, sees string
		shown        bool
	}{
		{"", "A label", true},
		{"", "typed", true},
		{"", "the note", false},
		{"", "elsewhere", false},
		{"Add a note…", "the note", true},
		{"Add a note…", "A label", false},
		{"Plain", "the note", false},
		{"Ask for changes…", "the note", false},
	} {
		desktopFile, phoneFile := filepath.Join(t.TempDir(), "desktop.png"), filepath.Join(t.TempDir(), "phone.png")
		problems := visit(ctx, server.URL, story.State{Path: "/", SheetButton: c.button, Sees: c.sees}, desktopFile, phoneFile)
		if (len(problems) == 0) != c.shown {
			t.Errorf("button %q, sees %q: problems = %q, want shown %t", c.button, c.sees, problems, c.shown)
		}
		for _, f := range []string{desktopFile, phoneFile} {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("button %q, sees %q: no screenshot: %v", c.button, c.sees, err)
			}
		}
	}
}

func TestTodayIsOpenedInTheTablesOrder(t *testing.T) {
	regular, other := story.CastMember{Email: "a@x"}, story.CastMember{Email: "b@x"}
	entries := []Entry{
		{N: 1, State: story.State{User: regular, Path: "/"}},
		{N: 2, State: story.State{User: regular, Path: "/plan"}},
		{N: 3, State: story.State{User: other, Path: "/"}},
		{N: 4, State: story.State{User: regular, Path: "/x/sheet", Openers: []string{"/"}}},
		{N: 5, State: story.State{User: regular, Path: "/y/sheet", Openers: []string{"/plan"}}},
	}
	var got [][]int
	for _, turn := range turns(entries) {
		var ns []int
		for _, e := range turn {
			ns = append(ns, e.N)
		}
		got = append(got, ns)
	}
	if want := [][]int{{1, 4}, {2}, {3}, {5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("turns = %v, want %v", got, want)
	}
}
