package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"golang.org/x/net/html"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/htmlpage"
)

func showsLanding(t *testing.T, where string, page apptest.Response, opening string) {
	t.Helper()
	if page.StatusCode != http.StatusOK || page.Path != "/" || !strings.Contains(page.Body, opening) {
		t.Errorf("%s: / answered %d at %s, without %q", where, page.StatusCode, page.Path, opening)
	}
}

func linksTo(t *testing.T, page, href string) bool {
	t.Helper()
	return len(elementsWhere(t, page, func(n *html.Node) bool { return n.Data == "a" && htmlpage.Attr(n, "href") == href })) > 0
}

const (
	openingInEnglish = "Start cooking at 6:55."
	openingInItalian = "Ai fornelli dalle 18:55."
)

func TestTheLandingPageOpensForAnyoneWithoutASession(t *testing.T) {
	h := apptest.Start(t)
	showsLanding(t, "with no session", h.Get(t, "/"), openingInEnglish)
	// As htmx sends them: on Back, without HX-Request.
	for visit, header := range map[string]http.Header{
		"a boosted link": {"Hx-Request": {"true"}, "Hx-Boosted": {"true"}},
		"Back":           {"Hx-History-Restore-Request": {"true"}},
	} {
		page := h.GetWithHeader(t, "/", header)
		if page.Path != "/" || page.Header.Get("HX-Redirect") != "/" {
			t.Errorf("%s: / answered at %s with HX-Redirect %q, want / loaded afresh", visit, page.Path, page.Header.Get("HX-Redirect"))
		}
	}

	showsLanding(t, "switched to Italian", h.Get(t, "/?lang=it"), openingInItalian)
	showsLanding(t, "by the cookie", h.Get(t, "/"), openingInItalian)
	showsLanding(t, "by the cookie, over the browser's Language", h.GetWithHeader(t, "/", http.Header{"Accept-Language": {"en-GB"}}), openingInItalian)
}

func TestPagesWithNoSessionSpeakTheBrowsersLanguage(t *testing.T) {
	h := apptest.Start(t)
	for _, c := range []struct{ accepted, opening string }{
		{"it-IT,it;q=0.9,en;q=0.8", openingInItalian},
		{"en-GB,en;q=0.9,it;q=0.8", openingInEnglish},
		{"fr-FR,it;q=0.5", openingInItalian},
		{"fr-FR", openingInEnglish},
		{"not a language;;", openingInEnglish},
	} {
		showsLanding(t, "Accept-Language: "+c.accepted, h.GetWithHeader(t, "/", http.Header{"Accept-Language": {c.accepted}}), c.opening)
	}
	if page := h.GetWithHeader(t, "/sign-in", http.Header{"Accept-Language": {"it"}}); !strings.Contains(apptest.Text(page.Body), "Accedi") {
		t.Error("the sign-in page isn't in the browser's Italian")
	}
}

func TestTodaysRefreshAndAnExpiredSessionGoToSignIn(t *testing.T) {
	h := apptest.Start(t)
	for _, refresh := range []http.Header{
		{"Hx-Request": {"true"}, "Hx-Request-Type": {"full"}, "Dandori-Self-Refresh": {"true"}},
		{"Hx-Request": {"true"}, "Hx-Request-Type": {"full"}},
	} {
		if page := h.GetWithHeader(t, "/", refresh); page.Path != "/sign-in" {
			t.Errorf("Today's refresh %v with no session landed on %s, want /sign-in", refresh, page.Path)
		}
	}

	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	expired := &http.Cookie{Name: "dandori_access", Value: "expired", Path: "/"}
	h.Client.Jar.SetCookies(mustParse(t, h.URL), []*http.Cookie{expired, {Name: "dandori_refresh", Value: "expired", Path: "/"}})
	if page := h.Get(t, "/"); page.Path != "/sign-in" {
		t.Errorf("with an expired session, / landed on %s, want /sign-in", page.Path)
	}
}

func TestASignedInUserGetsToday(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	if page := h.Get(t, "/"); page.Path != "/" || !strings.Contains(apptest.Text(page.Body), "Mon, Nov 2") {
		t.Errorf("signed in, / isn't Today: %s", apptest.Text(page.Body))
	}
}

func TestTheLandingPageLinksTheDemoTheCodeAndTheContact(t *testing.T) {
	h := apptest.Start(t)
	const (
		demoInEnglish = "https://demo.dandori.simopzz.com/?lang=en"
		demoInItalian = "https://demo.dandori.simopzz.com/?lang=it"
	)
	landing := h.Get(t, "/").Body
	for _, href := range []string{
		demoInEnglish, "/sign-in", "/privacy", "/?lang=it", "https://simopzz.dev",
		"https://github.com/simopzz/dandori", "https://github.com/simopzz/dandori#how-its-built",
	} {
		if !linksTo(t, landing, href) {
			t.Errorf("the landing page has no link to %s", href)
		}
	}
	if !linksTo(t, h.Get(t, "/sign-in").Body, demoInEnglish) {
		t.Error("the sign-in page has no link to the demo")
	}
	if !linksTo(t, h.Get(t, "/?lang=it").Body, demoInItalian) || !linksTo(t, h.Get(t, "/sign-in").Body, demoInItalian) {
		t.Error("the Italian pages don't suggest Italian to the demo")
	}
}

func TestTheVersionShowsOnTheLandingPageAndTheProfile(t *testing.T) {
	h := apptest.Start(t)
	if !strings.Contains(h.Get(t, "/").Body, "Version dev") {
		t.Error("the landing page doesn't show the version")
	}
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	if !strings.Contains(apptest.Text(h.Get(t, "/profile").Body), "Version dev") {
		t.Error("the Profile doesn't show the version")
	}
}

func TestTheLandingPageLoadsNoFaro(t *testing.T) {
	h := apptest.Start(t, apptest.WithConfig(func(c *app.Config) { c.FaroURL = collector }))
	if strings.Contains(h.Get(t, "/").Body, "faro") {
		t.Error("the landing page loads Faro")
	}
	unboosted := func(page, href string) {
		t.Helper()
		links := elementsWhere(t, page, func(n *html.Node) bool { return n.Data == "a" && htmlpage.Attr(n, "href") == href })
		if len(links) == 0 {
			t.Errorf("the landing page has no link to %s", href)
		}
		for _, a := range links {
			if htmlpage.Attr(a, "hx-boost") != "false" {
				t.Errorf("a link to %s is boosted, which would keep the head of the page it leaves, with or without Faro", href)
			}
		}
	}
	unboosted(h.Get(t, "/").Body, "/sign-in")
	unboosted(h.Get(t, "/").Body, "/privacy")
}

func TestTheLandingPagesPicturesHaveAltTextAndAreServed(t *testing.T) {
	h := apptest.Start(t)
	for _, lang := range []string{"en", "it"} {
		page := h.Get(t, "/?lang="+lang).Body
		imgs := elementsWhere(t, page, func(n *html.Node) bool { return n.Data == "img" })
		if len(imgs) != 6 {
			t.Errorf("%s: %d pictures, want 6", lang, len(imgs))
		}
		for _, img := range imgs {
			src := htmlpage.Attr(img, "src")
			if htmlpage.Attr(img, "alt") == "" || !strings.Contains(src, "-"+lang+"-desktop") {
				t.Errorf("%s: the picture %s has no alternative text, or is another Language's", lang, src)
			}
			for _, file := range []string{src, strings.Replace(src, "-desktop", "-phone", 1)} {
				if res := h.Get(t, file); res.StatusCode != http.StatusOK {
					t.Errorf("GET %s answered %d", file, res.StatusCode)
				}
			}
		}
	}
}

func TestBrowserTheLandingPageNeverOverflowsSideways(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	for _, lang := range []string{"en", "it"} {
		for _, width := range []int{320, 390, 768, 1280} {
			if err := b.SetViewportSize(width, 844); err != nil {
				t.Fatal(err)
			}
			if _, err := b.Goto(h.URL + "/?lang=" + lang); err != nil {
				t.Fatal(err)
			}
			if over, err := b.Evaluate(`document.documentElement.scrollWidth - innerWidth`); err != nil || over != 0 {
				t.Errorf("%s at %dpx: the page overflows sideways by %v: %v", lang, width, over, err)
			}
		}
	}
}

func TestBrowserTheLandingPagesClockFollowsTheWalk(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatal(err)
	}
	b.Open(t, "/")
	expect := playwright.NewPlaywrightAssertions()
	tells := func(want string) {
		t.Helper()
		if err := expect.Locator(b.Locator(".walk-time")).ToHaveText(want); err != nil {
			t.Errorf("the clock doesn't tell %s: %v", want, err)
		}
	}
	tells("6:00 am")

	// "Start the salmon." crosses the line, which passes behind it.
	front, err := b.Evaluate(`() => {
		const heading = [...document.querySelectorAll(".walk-leg h3")].find(h => h.textContent.includes("salmon"));
		const line = document.querySelector(".walk-now");
		scrollTo(0, 0);
		scrollTo(0, heading.getBoundingClientRect().top - document.querySelector(".walk-bar").offsetHeight + heading.offsetHeight / 2);
		const at = line.getBoundingClientRect(), box = heading.getBoundingClientRect();
		const over = document.elementsFromPoint(box.left + 5, at.top + 2);
		return over.includes(line) && over.findIndex(e => heading.contains(e)) < over.indexOf(line) && over.some(e => heading.contains(e));
	}`)
	if err != nil || front != true {
		t.Errorf("the now line isn't behind the heading crossing it: %v, %v", front, err)
	}
	tells("6:55 pm")
	if err := expect.Locator(b.Locator(".walk-bar a")).ToBeInViewport(); err != nil {
		t.Errorf("Try the demo left the view: %v", err)
	}
}

// Signed in, the document runs Faro: a swap of the landing page into it would leave
// it so.
func TestBrowserTheLandingPageLeavesFaroBehind(t *testing.T) {
	h := apptest.Start(t, apptest.WithConfig(func(c *app.Config) { c.FaroURL = collector }))
	h.Invite("ada@example.com")
	b := h.Browser(t)
	b.SignUp(t, "ada@example.com")
	b.Open(t, "/")
	if err := b.Locator(".tabs a[href='/profile']").Click(); err != nil {
		t.Fatal(err)
	}
	b.IsAt(t, "/profile")
	b.Click(t, "Sign out")
	b.IsAt(t, "/sign-in")
	showsLandingWithoutFaro := func(how string) {
		t.Helper()
		expect := playwright.NewPlaywrightAssertions()
		if err := expect.Locator(b.Locator(".landing")).ToBeVisible(); err != nil {
			t.Fatalf("%s: no landing page: %v", how, err)
		}
		if err := expect.Locator(b.Locator("script[src*=faro]")).ToHaveCount(0); err != nil {
			t.Errorf("%s: the landing page is in a document that runs Faro: %v", how, err)
		}
	}
	if err := b.Locator(".shell .wordmark").Click(); err != nil {
		t.Fatal(err)
	}
	showsLandingWithoutFaro("from sign-in's wordmark")

	b.Open(t, "/sign-in")
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/")
	if err := b.Locator(".tabs a[href='/profile']").Click(); err != nil {
		t.Fatal(err)
	}
	b.IsAt(t, "/profile")
	if err := b.Context().ClearCookies(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Evaluate(`history.back()`); err != nil {
		t.Fatal(err)
	}
	showsLandingWithoutFaro("going back")
}
