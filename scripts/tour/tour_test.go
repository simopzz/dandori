package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/devmode"
)

// What a closed fold hides isn't shown, until the entry opens the fold; a fold that isn't
// there is the entry's problem.
func TestBrowserAnEntryShowsWhatAFoldHidesOnlyByOpeningIt(t *testing.T) {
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
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main><p style="text-transform: uppercase">A label</p><textarea>typed</textarea>
			<details><summary>Reject</summary>elsewhere</details>
			<details><summary>Reject with a note <svg></svg></summary><p>the note</p></details>
			<details><summary><span>1:00 pm</span><span>Rice bowl</span></summary>assumed</details></main>`)
	}))
	defer server.Close()
	defer func(p *float64) { patience = p }(patience)
	patience = playwright.Float(500) // the page is there at once

	for _, c := range []struct {
		fold, sees string
		shown      bool
	}{
		{"", "A label", true},
		{"", "typed", true},
		{"", "the note", false},
		{"Reject with a note", "the note", true},
		{"Reject", "the note", false},
		{"1:00 pm Rice bowl", "assumed", true},
		{"Ask for changes", "the note", false},
	} {
		desktopFile, phoneFile := filepath.Join(t.TempDir(), "desktop.png"), filepath.Join(t.TempDir(), "phone.png")
		problems := visit(ctx, server.URL, devmode.State{Path: "/", Fold: c.fold, Sees: c.sees}, desktopFile, phoneFile)
		if (len(problems) == 0) != c.shown {
			t.Errorf("fold %q, sees %q: problems = %q, want shown %t", c.fold, c.sees, problems, c.shown)
		}
		for _, f := range []string{desktopFile, phoneFile} {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("fold %q, sees %q: no screenshot: %v", c.fold, c.sees, err)
			}
		}
	}
}
