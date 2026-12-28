package main

import (
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/landing"
	"github.com/simopzz/dandori/internal/web"
	"github.com/simopzz/dandori/scripts/devserver"
)

func TestMissingWordsNamesThoseOutOfOrder(t *testing.T) {
	const shown = "Lunch Soup Lasagne Soup Dinner Salmon"
	for _, c := range []struct {
		words   []string
		missing string
	}{
		{nil, ""},
		{[]string{"Lunch", "Soup", "Soup", "Salmon"}, ""},
		{[]string{"Soup", "Soup", "Soup"}, `["Soup"]`},
		{[]string{"Salmon", "Soup"}, `["Soup"]`},
		{[]string{"Chilli", "Lunch", "Pie"}, `["Chilli" "Pie"]`},
	} {
		err := missingWords(shown, c.words)
		if (err == nil) != (c.missing == "") || err != nil && !strings.Contains(err.Error(), "doesn't show "+c.missing+",") {
			t.Errorf("missingWords(%q) = %v, want %s", c.words, err, c.missing)
		}
	}
}

// pictureOnly are the words a picture shows that the page has no reason to say.
var pictureOnly = map[domain.Language][]string{
	domain.English: {
		"Now · lunch", "Reject…", "Spinach and feta frittata", "Meal Out",
		"Lasagne from the freezer goes to Thursday's lunch.", "Turkey chilli goes to Saturday's dinner",
	},
	domain.Italian: {
		"Ora · pranzo", "Rifiuta…", "Salmone con patate e piselli", "Pasto Fuori",
		"Lasagne dal congelatore va al pranzo di giovedì.", "Zuppa di lenticchie rosse va alla cena di sabato", "Controlla questa bozza di Piano",
	},
}

// A dish or a time changed on the page alone would leave `mise run shots` checking the
// pictures for the old one.
func TestThePageSaysWhatItsPicturesShow(t *testing.T) {
	for _, l := range domain.Languages {
		var page strings.Builder
		if err := landing.Page().Render(web.WithLanguage(t.Context(), l), &page); err != nil {
			t.Fatal(err)
		}
		says := strings.ToLower(html.UnescapeString(page.String()))
		for _, s := range shots {
			for _, word := range s.words[l] {
				if !slices.Contains(pictureOnly[l], word) && !strings.Contains(says, strings.ToLower(word)) {
					t.Errorf("mise run shots looks for %q in %s's %s picture, but the landing page doesn't say it", word, l, s.name)
				}
			}
		}
	}
}

func TestBrowserTextInIsOnlyWhatThePictureShows(t *testing.T) {
	browser, stop, err := devserver.Browser()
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
		<details style="height: 20px"><summary></summary>folded</details>
		<p style="margin-top: 200px">below the crop</p>`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		height float64
		cut    bool
		want   string
	}{
		{200, false, "shown bold under glass"},
		{30, false, "shown bold"},
		{30, true, "shown bold under glass"},
		{100, true, "shown bold under glass covered scrolled"},
	} {
		got, err := textIn(page, playwright.Rect{Width: 400, Height: c.height}, c.cut)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("textIn %gpx, cut %t = %q, want %q", c.height, c.cut, got, c.want)
		}
	}
}
