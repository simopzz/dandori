package main

import (
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/scripts/stage"
)

func TestMissingWantsTheWordsInOrder(t *testing.T) {
	const shown = "Lunch Soup Lasagne Soup Dinner Salmon"
	for _, c := range []struct {
		words []string
		ok    bool
	}{
		{nil, true},
		{[]string{"Lunch", "Soup", "Soup", "Salmon"}, true},
		{[]string{"Soup", "Soup", "Soup"}, false},
		{[]string{"Salmon", "Soup"}, false},
		{[]string{"Chilli"}, false},
	} {
		if err := missing(shown, c.words); (err == nil) != c.ok {
			t.Errorf("missing(%q) = %v, want none %t", c.words, err, c.ok)
		}
	}
}

func TestBrowserTextInIsOnlyWhatThePictureShows(t *testing.T) {
	browser, stop, err := stage.Browser()
	if err != nil {
		apptest.NotInstalled(t, err)
	}
	defer stop()
	page, err := browser.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	if err := page.SetContent(`<style>body { margin: 0; font: 16px/20px sans-serif } p { margin: 0; height: 20px }</style>
		<p>shown <b>bold</b></p>
		<p style="position: relative">under glass<span style="position: absolute; inset: 0"></span></p>
		<p style="position: relative">covered<span style="position: absolute; inset: 0; background: white"></span></p>
		<p style="overflow: hidden; width: 50px"><span style="margin-left: 60px">scrolled</span></p>
		<p hidden>hidden</p>
		<p style="margin-top: 200px">below the crop</p>`); err != nil {
		t.Fatal(err)
	}
	got, err := textIn(page, playwright.Rect{Width: 400, Height: 200})
	if err != nil {
		t.Fatal(err)
	}
	if want := "shown bold under glass"; got != want {
		t.Errorf("textIn = %q, want %q", got, want)
	}
}
