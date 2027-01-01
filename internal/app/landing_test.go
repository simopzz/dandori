package app_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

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

func TestOnlyTheLandingPageIsIndexed(t *testing.T) {
	h := apptest.Start(t)
	sends := func(what string, got apptest.Response, status int, want string) {
		t.Helper()
		if robots := got.Header.Get("X-Robots-Tag"); got.StatusCode != status || robots != want {
			t.Errorf("%s answered %d with X-Robots-Tag %q, want %d with %q", what, got.StatusCode, robots, status, want)
		}
	}
	visitor := staying(t, h)
	sends("the landing page", get(t, h, visitor, "/"), http.StatusOK, "")
	sends("the preview picture", get(t, h, visitor, "/static/social-preview.png"), http.StatusOK, "")
	sends("sign-in", get(t, h, visitor, "/sign-in"), http.StatusOK, "noindex")
	sends("a redirect to sign-in", get(t, h, visitor, "/plan"), http.StatusSeeOther, "noindex")
	sends("the Language switch", get(t, h, visitor, "/?lang=it"), http.StatusSeeOther, "noindex")

	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	sends("Today", h.Get(t, "/"), http.StatusOK, "noindex")
	sends("a page not found", h.Get(t, "/recipes/999999"), http.StatusNotFound, "noindex")
}

func TestTheLandingPagePreviewsAsItself(t *testing.T) {
	h := apptest.Start(t)
	for _, c := range []struct{ path, title, description string }{
		{
			"/", "Dandori: what to cook today, and when to start",
			"Dandori plans your week of meals around one grocery run. Every day it tells you what to eat, what to cook and when to start. When something changes, it replans.",
		},
		{
			"/?lang=it", "Dandori: cosa cucinare oggi, e quando iniziare",
			"Dandori organizza i pasti della settimana attorno a una sola spesa. Ogni giorno ti dice cosa mangiare, cosa cucinare e quando iniziare. Se cambia qualcosa, rifà il piano.",
		},
	} {
		page := h.Get(t, c.path).Body
		for _, want := range []struct{ tag, key, name, value, content string }{
			{"link", "rel", "canonical", "href", "https://dandori.simopzz.com/"},
			{"meta", "name", "description", "content", c.description},
			{"meta", "property", "og:url", "content", "https://dandori.simopzz.com/"},
			{"meta", "property", "og:title", "content", c.title},
			{"meta", "property", "og:description", "content", c.description},
			{"meta", "property", "og:image", "content", "https://dandori.simopzz.com/static/social-preview.png"},
			{"meta", "name", "twitter:card", "content", "summary_large_image"},
		} {
			found := elementsWhere(t, page, func(n *html.Node) bool {
				return n.Data == want.tag && n.Parent.Data == "head" && htmlpage.Attr(n, want.key) == want.name
			})
			if len(found) != 1 || htmlpage.Attr(found[0], want.value) != want.content {
				t.Errorf("%s has %d %s in its head, want one with %q", c.path, len(found), want.name, want.content)
			}
		}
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

const (
	videoURLPattern  = "https://media.dandori.simopzz.com/**"
	videoUnavailable = "The video isn't available."
	storysFirstLine  = "Wednesday, 6:00 pm: Dandori plans your meals and tells you when to start cooking."
)

func TestTheLandingPageTellsTheVideosStoryAsText(t *testing.T) {
	h := apptest.Start(t)
	for path, wanted := range map[string][]string{
		"/?lang=en": {
			"Under a minute, silent, with captions.",
			"The screens are from the real app, with made-up data and a script standing in for the AI model.",
			storysFirstLine, "Thursday, 12:30 pm: Thursday's lunch is ready.",
		},
		"/?lang=it": {
			"Meno di un minuto, senza audio, con didascalie in inglese.",
			"Le schermate sono dell'app vera, con dati inventati e uno script che fa le veci del modello di IA.",
			"Mercoledì, 18:00: Dandori organizza i tuoi pasti e ti dice quando metterti ai fornelli.",
		},
	} {
		says := apptest.Text(h.Get(t, path).Body)
		for _, want := range wanted {
			if !strings.Contains(says, want) {
				t.Errorf("%s doesn't say %q", path, want)
			}
		}
	}
}

func TestBrowserTheVideoIsFetchedOnlyOncePressedAtTheScreensWidth(t *testing.T) {
	h := apptest.Start(t)
	for _, c := range []struct {
		name          string
		width, height int
	}{{"desktop", 1280, 800}, {"phone", 390, 844}} {
		t.Run(c.name, func(t *testing.T) {
			b := h.Browser(t)
			fetched, done := make(chan string, 10), make(chan struct{})
			t.Cleanup(func() { close(done) })
			// Held, as Playwright's Chromium can't decode an MP4.
			if err := b.Route(videoURLPattern, func(r playwright.Route) {
				fetched <- r.Request().URL()
				<-done
				_ = r.Abort()
			}); err != nil {
				t.Fatal(err)
			}
			openSized(t, b, "/", c.width, c.height)
			evaluate(t, b, `scrollTo(0, document.body.scrollHeight)`)
			waitsFor(t, b, "at rest", `document.readyState === "complete"`)
			if len(fetched) > 0 {
				t.Fatalf("fetched %s before play was pressed", <-fetched)
			}

			play := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Play the video"})
			if err := play.Press("Enter"); err != nil {
				t.Fatal(err)
			}
			select {
			case url := <-fetched:
				if !strings.HasSuffix(url, "-"+c.name+".mp4") {
					t.Errorf("fetched %s, want the %s one", url, c.name)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("pressing play fetched no video")
			}
			waitsFor(t, b, "the video showing its still, with its controls and the keyboard's focus", `(() => {
				const video = document.activeElement;
				return video.matches("video[controls]") && video.checkVisibility() && !video.paused
					&& video.poster === document.querySelector(".landing-opening img").currentSrc;
			})()`)
		})
	}
}

func TestBrowserAVideoThatCannotLoadLeavesItsStillAndItsStory(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	if err := b.Route(videoURLPattern, func(r playwright.Route) { _ = r.Abort() }); err != nil {
		t.Fatal(err)
	}
	openSized(t, b, "/", 1280, 800)
	expect := playwright.NewPlaywrightAssertions()
	unavailable := b.GetByText(videoUnavailable)
	if err := expect.Locator(unavailable).ToBeHidden(); err != nil {
		t.Errorf("the video is said to be unavailable before play is pressed: %v", err)
	}
	b.Click(t, "Play the video")
	showsVideosStory(t, b)
	waitsFor(t, b, "the still, and the focus on the story", `(() => {
		const opening = document.querySelector(".landing-opening");
		return opening.querySelector("img").checkVisibility() && !opening.querySelector("video").checkVisibility()
			&& document.activeElement.textContent.includes("The video isn't available.");
	})()`)
}

func TestBrowserWithoutJavaScriptTheVideosStoryShows(t *testing.T) {
	h := apptest.Start(t)
	b := h.BrowserWithoutJS(t)
	openSized(t, b, "/", 1280, 800)
	showsVideosStory(t, b)
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(b.Locator(".landing button")).ToBeHidden(); err != nil {
		t.Errorf("a play button that can't play shows: %v", err)
	}
}

func showsVideosStory(t *testing.T, b *apptest.Browser) {
	t.Helper()
	expect := playwright.NewPlaywrightAssertions()
	for _, line := range []string{videoUnavailable, storysFirstLine} {
		shown := b.GetByText(line)
		if err := expect.Locator(shown).ToBeVisible(); err != nil {
			t.Errorf("%q doesn't show: %v", line, err)
			continue
		}
		// One for a screen reader alone counts as visible.
		if size := box(t, line, shown); size.Width < 100 {
			t.Errorf("%q is %v wide", line, size.Width)
		}
	}
}

func TestBrowserTheLandingPageNeverOverflowsSideways(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	for _, lang := range []string{"en", "it"} {
		for _, width := range []int{320, 390, 768, 1280} {
			openSized(t, b, "/?lang="+lang, width, 844)
			if over, err := b.Evaluate(`document.documentElement.scrollWidth - innerWidth`); err != nil || over != 0 {
				t.Errorf("%s at %dpx: the page overflows sideways by %v: %v", lang, width, over, err)
			}
		}
	}
}

func TestBrowserTheLandingPagesClockFollowsTheWalk(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 390, 844)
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

func openSized(t *testing.T, b *apptest.Browser, path string, width, height int) {
	t.Helper()
	b.Resize(t, width, height)
	b.Open(t, path)
}

func evaluate(t *testing.T, b *apptest.Browser, script string) any {
	t.Helper()
	got, err := b.Evaluate(script)
	if err != nil {
		t.Fatalf("%s: %v", script, err)
	}
	return got
}

// waitsFor waits for `condition`, as a scroll moves the walk a frame later.
func waitsFor(t *testing.T, b *apptest.Browser, what, condition string) {
	t.Helper()
	if _, err := b.WaitForFunction(condition, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(3000)}); err != nil {
		t.Errorf("%s: %s doesn't hold: %v", what, condition, err)
	}
}

const (
	toTheWalk     = `scrollTo(0, document.querySelector(".walk").offsetTop)`
	salmonHeading = `[...document.querySelectorAll(".walk-leg h3")].find((h) => h.textContent.includes("salmon"))`
	laneScroll    = `document.querySelector(".walk-lane").scrollLeft`
)

func TestBrowserTheWheelMovesTheLandingPagesDaySideways(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	wheel := func(x, y float64) {
		t.Helper()
		if err := b.Mouse().Wheel(x, y); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Mouse().Move(640, 500); err != nil {
		t.Fatal(err)
	}

	evaluate(t, b, toTheWalk)
	waitsFor(t, b, "at the walk's start", laneScroll+` === 0`)
	wheel(0, 400)
	waitsFor(t, b, "the wheel down", laneScroll+` === 400`)
	wheel(300, 0)
	waitsFor(t, b, "a sideways wheel", laneScroll+` === 700`)
	wheel(-200, 0)
	waitsFor(t, b, "a sideways wheel back", laneScroll+` === 500`)
	wheel(-2000, 0)
	waitsFor(t, b, "a sideways wheel past the start", laneScroll+` === 0 && scrollY === document.querySelector(".walk").offsetTop`)
	wheel(100000, 0)
	waitsFor(t, b, "a sideways wheel past the end", `(() => {
		const lane = document.querySelector(".walk-lane");
		return lane.scrollLeft > 1000 && Math.abs(lane.scrollLeft - (lane.scrollWidth - lane.clientWidth)) <= 1
			&& Math.abs(document.querySelector(".walk").getBoundingClientRect().bottom - innerHeight) <= 1;
	})()`)
}

func TestBrowserTheDayLeavesASwipeItCannotFollowToTheBrowser(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	takes := func(deltaX int) bool {
		t.Helper()
		return evaluate(t, b, fmt.Sprintf(`!document.querySelector(".walk-lane").dispatchEvent(new WheelEvent("wheel", {deltaX: %d, bubbles: true, cancelable: true}))`, deltaX)) == true
	}
	if takes(50) {
		t.Error("the day takes a swipe before it fills the screen")
	}
	evaluate(t, b, toTheWalk)
	if takes(-50) {
		t.Error("the day takes a swipe back at its start")
	}
	if !takes(50) {
		t.Error("the day doesn't take a swipe on at its start")
	}
	evaluate(t, b, `scrollTo(0, document.querySelector(".walk").getBoundingClientRect().bottom + scrollY - innerHeight)`)
	if takes(50) {
		t.Error("the day takes a swipe on at its end")
	}
	if !takes(-50) {
		t.Error("the day doesn't take a swipe back at its end")
	}
}

func TestBrowserEveryScreenOfTheSidewaysDayShowsSomething(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	for _, lang := range []string{"en", "it"} {
		for _, size := range [][2]int{{900, 640}, {1280, 800}, {1920, 1080}} {
			openSized(t, b, "/?lang="+lang, size[0], size[1])
			problems := evaluate(t, b, `async () => {
				const frame = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
				const problems = [], told = [];
				const walk = document.querySelector(".walk"), view = document.querySelector(".walk-lane").getBoundingClientRect();
				const parts = [...document.querySelectorAll("[data-walk-time]")];
				const height = view.height;
				for (const part of parts) {
					for (const e of part.querySelectorAll("h2, h3, p, dl, img")) {
						const box = e.getBoundingClientRect(), track = part.getBoundingClientRect();
						if (box.top < track.top || box.bottom > track.top + height) problems.push("cut off: " + (e.textContent || e.alt).slice(0, 40));
					}
				}
				const start = walk.offsetTop, far = walk.offsetHeight - innerHeight;
				for (let at = 0; ; at = Math.min(at + 200, far)) {
					scrollTo(0, start + at);
					await frame();
					const line = document.querySelector(".walk-now").getBoundingClientRect().left;
					const under = parts.filter((part) => part.getBoundingClientRect().left <= line + 1).at(-1);
					const time = document.querySelector(".walk-time").textContent;
					if (time !== under.dataset.walkTime) problems.push(at + ": tells " + time + " over " + under.dataset.walkTime);
					if (told.at(-1) !== time) told.push(time);
					const demo = document.querySelector(".walk-bar a").getBoundingClientRect();
					if (demo.top < 0 || demo.right > innerWidth) problems.push(at + ": Try the demo is out of view");
					const seen = [...walk.querySelectorAll("h2, h3, .walk-band > p, img, dt")].some((e) => {
						const box = e.getBoundingClientRect();
						return Math.min(box.right, innerWidth) - Math.max(box.left, 0) >= Math.min(box.width, 100);
					});
					// One that never loads leaves the test to time out.
					await Promise.all([...walk.querySelectorAll("img")].filter((img) => {
						const box = img.getBoundingClientRect();
						return box.right > 0 && box.left < innerWidth;
					}).map((img) => img.decode()));
					if (!seen) problems.push(at + ": an empty screen");
					if (at === far) break;
				}
				if (told.length !== new Set(parts.map((part) => part.dataset.walkTime)).size) problems.push("told only " + told);
				return problems;
			}`)
			if list, ok := problems.([]any); !ok || len(list) > 0 {
				t.Errorf("%s at %v: %v", lang, size, problems)
			}
		}
	}
}

func TestBrowserTheSidewaysNowLineIsBehindTheHeadings(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	evaluate(t, b, `(() => {
		const line = document.querySelector(".walk-now").getBoundingClientRect().left;
		const heading = `+salmonHeading+`;
		scrollTo(0, document.querySelector(".walk").offsetTop + heading.getBoundingClientRect().left - line + 20);
	})()`)
	waitsFor(t, b, "the now line over a heading", `(() => {
		const heading = `+salmonHeading+`;
		const line = document.querySelector(".walk-now"), box = heading.getBoundingClientRect();
		const over = document.elementsFromPoint(line.getBoundingClientRect().left + 2, box.top + box.height / 2);
		return over.includes(heading) && over.includes(line) && over.indexOf(heading) < over.indexOf(line);
	})()`)
}

func TestBrowserTheLandingPagesDayRunsDownThePage(t *testing.T) {
	h := apptest.Start(t)
	runsDown := func(t *testing.T, b *apptest.Browser) {
		t.Helper()
		waitsFor(t, b, "the walk's parts", `(() => {
			const boxes = [...document.querySelectorAll("[data-walk-time]")].map((part) => part.getBoundingClientRect());
			return boxes.every((box, i) => box.left === 0 && (i === 0 || box.top >= boxes[i - 1].bottom - 1));
		})()`)
		waitsFor(t, b, "no sideways overflow", `document.documentElement.scrollWidth <= innerWidth`)
	}
	t.Run("on a phone", func(t *testing.T) {
		b := h.Browser(t)
		openSized(t, b, "/", 390, 844)
		runsDown(t, b)
	})
	t.Run("in a low window", func(t *testing.T) {
		b := h.Browser(t)
		openSized(t, b, "/", 1280, 600)
		runsDown(t, b)
	})
	t.Run("with reduced motion, asked for on the way", func(t *testing.T) {
		b := h.Browser(t)
		openSized(t, b, "/", 1280, 800)
		evaluate(t, b, toTheWalk+`; scrollBy(0, 900)`)
		waitsFor(t, b, "the day sideways", laneScroll+` === 900`)
		if err := b.EmulateMedia(playwright.PageEmulateMediaOptions{ReducedMotion: playwright.ReducedMotionReduce}); err != nil {
			t.Fatal(err)
		}
		runsDown(t, b)
	})
	t.Run("on a large touch screen", func(t *testing.T) {
		b := h.Browser(t)
		touch, err := b.Context().NewCDPSession(b.Page)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := touch.Send("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true}); err != nil {
			t.Fatal(err)
		}
		openSized(t, b, "/", 1280, 800)
		if evaluate(t, b, `matchMedia("(pointer: coarse)").matches`) != true {
			t.Fatal("the browser's main pointer isn't a finger")
		}
		runsDown(t, b)
	})
	t.Run("without JavaScript", func(t *testing.T) {
		b := h.BrowserWithoutJS(t)
		openSized(t, b, "/", 1280, 800)
		expect := playwright.NewPlaywrightAssertions()
		morning, thursday := b.Locator(".walk-leg").First(), b.Locator(".walk-leg").Last()
		first, last := box(t, "the morning", morning), box(t, "Thursday", thursday)
		if last.X != first.X || last.Y <= first.Y+first.Height {
			t.Errorf("Thursday is at %v, the morning at %v: want it further down the page", *last, *first)
		}
		if err := thursday.ScrollIntoViewIfNeeded(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(thursday.Locator("h3")).ToBeInViewport(); err != nil {
			t.Errorf("Thursday can't be scrolled to: %v", err)
		}
	})
}

func TestBrowserAPartAtTheLineHasItsHourUnderTheClockAndTheDayEndsOnTheWholeRoles(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	for _, size := range [][2]int{{900, 640}, {1280, 800}, {1920, 1080}} {
		openSized(t, b, "/", size[0], size[1])
		at := fmt.Sprintf(" at %v", size)
		evaluate(t, b, toTheWalk+`; scrollBy(0, `+salmonHeading+`.closest(".walk-leg").getBoundingClientRect().left - document.querySelector(".walk-now").getBoundingClientRect().left)`)
		waitsFor(t, b, "the hour under the clock"+at, `Math.abs(`+salmonHeading+`.getBoundingClientRect().left - document.querySelector(".walk-time").getBoundingClientRect().left) <= 1`)
		evaluate(t, b, `scrollTo(0, document.querySelector(".walk").getBoundingClientRect().bottom + scrollY - innerHeight)`)
		waitsFor(t, b, "the roles, whole"+at, `(() => {
			const roles = document.querySelector(".landing-roles").getBoundingClientRect();
			return roles.left > document.querySelector(".walk-now").getBoundingClientRect().right && roles.right <= innerWidth;
		})()`)
	}
}

func TestBrowserAResizedWindowKeepsItsPlaceInTheDay(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	evaluate(t, b, salmonHeading+`.scrollIntoView({inline: "start"}); scrollBy(0, 100)`)
	inTheEvening := `document.querySelector(".walk-time").textContent === "6:55 pm"`
	waitsFor(t, b, "at the salmon", inTheEvening+` && `+laneScroll+` > 1000`)
	for _, width := range []int{1700, 850, 1280, 390, 1280} {
		b.Resize(t, width, 800)
		waitsFor(t, b, fmt.Sprintf("the walk's direction at %dpx", width), fmt.Sprintf(`document.querySelector(".walk").hasAttribute("data-sideways") === %t`, width >= 900))
		evaluate(t, b, `() => new Promise((done) => setTimeout(done, 100))`)
		waitsFor(t, b, fmt.Sprintf("the hour at %dpx", width), inTheEvening)
	}
}

func TestBrowserTabBringsEachLinkAndButtonOfTheLandingPageIntoView(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	stops, err := b.Locator(".landing :is(a, button)").Count()
	if err != nil {
		t.Fatal(err)
	}
	tab := func(key string, times int) {
		t.Helper()
		for i := range times {
			if err := b.Keyboard().Press(key); err != nil {
				t.Fatal(err)
			}
			waitsFor(t, b, fmt.Sprintf("%s %d of %d", key, i+1, times), `(() => {
				const stop = document.activeElement, box = stop.getBoundingClientRect();
				return stop.matches(".landing :is(a, button)") && box.top >= 0 && box.bottom <= innerHeight && box.left >= 0 && box.right <= innerWidth;
			})()`)
		}
	}
	tab("Tab", stops)
	if evaluate(t, b, `document.activeElement === [...document.querySelectorAll(".landing :is(a, button)")].at(-1)`) != true {
		t.Error("Tab doesn't end on the last link")
	}
	tab("Shift+Tab", stops-1)
}

// As find-in-page does, which scrolls the lane and knows nothing of the page's
// own scroll.
func TestBrowserTheLandingPageFollowsWhatTheBrowserScrollsTo(t *testing.T) {
	h := apptest.Start(t)
	b := h.Browser(t)
	openSized(t, b, "/", 1280, 800)
	evaluate(t, b, salmonHeading+`.scrollIntoView({inline: "center"})`)
	waitsFor(t, b, "the heading scrolled to", `(() => {
		const box = `+salmonHeading+`.getBoundingClientRect();
		const walk = document.querySelector(".walk").getBoundingClientRect();
		return box.left >= 0 && box.right <= innerWidth && Math.abs(-walk.top - `+laneScroll+`) <= 1;
	})()`)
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
