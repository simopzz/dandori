package app_test

import (
	"net/http"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/htmlpage"
)

func answersPrivacy(t *testing.T, where string, page apptest.Response, wanted ...string) {
	t.Helper()
	if page.StatusCode != http.StatusOK || page.Path != "/privacy" {
		t.Errorf("%s: the privacy page answered %d at %s", where, page.StatusCode, page.Path)
	}
	for _, want := range append(wanted, "Grafana Cloud", "14") {
		if !strings.Contains(apptest.Text(page.Body), want) {
			t.Errorf("%s: the privacy page doesn't say %q", where, want)
		}
	}
	if !strings.Contains(page.Body, `href="https://simopzz.dev"`) {
		t.Errorf("%s: the privacy page has no contact link", where)
	}
}

func footerLinksTo(t *testing.T, page, href string) bool {
	t.Helper()
	return len(elementsWhere(t, page, func(n *html.Node) bool {
		return n.Data == "a" && htmlpage.Attr(n, "href") == href && n.Parent.Data == "footer"
	})) == 1
}

func TestThePrivacyPageAnswersInBothLanguagesWithNoSession(t *testing.T) {
	h := apptest.Start(t)
	answersPrivacy(t, "production", h.Get(t, "/privacy"), "What's recorded", "Germany", "The front page's video comes from Cloudflare")
	answersPrivacy(t, "production in Italian", h.Get(t, "/privacy?lang=it"), "Dove, e per quanto", "Germania", "Il video della pagina iniziale arriva da Cloudflare")
	if footerLinksTo(t, h.Get(t, "/sign-in").Body, "/privacy") {
		t.Error("a page outside the demo has the demo's footer")
	}
}

// The page says it runs no other company's script.
func TestThePrivacyPageLoadsNoFaro(t *testing.T) {
	h := apptest.Start(t, apptest.WithConfig(func(c *app.Config) { c.FaroURL = collector }))
	if strings.Contains(h.Get(t, "/privacy").Body, "faro") {
		t.Error("the privacy page loads Faro")
	}
}

func TestEveryDemoPageLinksThePrivacyPage(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemoStarting(2))
	links := func(where, page string) {
		t.Helper()
		if !footerLinksTo(t, page, "/privacy") {
			t.Errorf("%s doesn't link the privacy page in its footer", where)
		}
	}
	links("the starting page", h.Get(t, "/").Body)
	answersPrivacy(t, "while the demo starts", h.Get(t, "/privacy"), "What's recorded")
	h.PlayDemo(t)
	links("the entry", h.Get(t, "/").Body)
	privacy := h.Get(t, "/privacy")
	answersPrivacy(t, "with no kitchen", privacy, "What's recorded")
	if !footerLinksTo(t, privacy.Body, "/") {
		t.Error("the privacy page's footer doesn't lead back to the demo")
	}

	// The entry is in English: only the button pressed says Italian.
	links("Today", tryTheDemo(t, h, h.Client, "it").Body)
	links("the Recipe Library", h.Get(t, "/recipes").Body)
	answersPrivacy(t, "in an Italian kitchen", h.Get(t, "/privacy"), "Dove, e per quanto")
}
