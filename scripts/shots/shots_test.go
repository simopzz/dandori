package main

import (
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/landing"
	"github.com/simopzz/dandori/internal/web"
)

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
