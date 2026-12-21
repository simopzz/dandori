package app_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/recipes"
)

// another is a browser of its own on the same demo: no cookie of the harness's.
func another(t *testing.T, h *apptest.Harness) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := *h.Client
	client.Jar = jar
	return &client
}

// tryTheDemo presses "Try the demo" in `language` from `browser`, the harness's own
// when nil.
func tryTheDemo(t *testing.T, h *apptest.Harness, browser *http.Client, language string) apptest.Response {
	t.Helper()
	if browser == nil {
		return h.PostForm(t, "/demo", url.Values{"language": {language}})
	}
	res, err := browser.PostForm(h.URL+"/demo", url.Values{"language": {language}})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return apptest.Response{StatusCode: res.StatusCode, Header: res.Header, Body: string(body), Method: res.Request.Method, Path: res.Request.URL.Path}
}

func TestTheDemoLendsAKitchenOnlyFromItsButton(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4, recipes.DemoLLM{}))

	entry := h.Get(t, "/")
	if entry.StatusCode != http.StatusOK {
		t.Fatalf("GET / answered %d", entry.StatusCode)
	}
	if f := apptest.Form(t, entry.Body, "try-demo"); f.ButtonName != "Try it in English" {
		t.Errorf("the English entry's first button is %q, want its own Language's", f.ButtonName)
	}
	res, err := another(t, h).Get(h.URL + "/?lang=it")
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if f := apptest.Form(t, string(page), "try-demo"); f.ButtonName != "Provala in italiano" {
		t.Errorf("the Italian entry's first button is %q, want its own Language's", f.ButtonName)
	}
	if got := h.Get(t, "/plan"); got.Path != "/" || !strings.Contains(got.Body, `id="try-demo"`) {
		t.Errorf("a browser lent no kitchen opened /plan and got %s, want the demo's entry", got.Path)
	}

	today := tryTheDemo(t, h, nil, "en")
	if today.StatusCode != http.StatusOK || today.Path != "/" {
		t.Fatalf("Try the demo landed on %s with %d", today.Path, today.StatusCode)
	}
	if text := apptest.Text(today.Body); !strings.Contains(text, "A Plan Proposal for the next Cycle is waiting") {
		t.Errorf("Try the demo in English landed on a page without the story's pending Plan Proposal:\n%s", text)
	}

	italian := tryTheDemo(t, h, another(t, h), "it")
	if text := apptest.Text(italian.Body); !strings.Contains(text, "Una Proposta di Piano per il prossimo Ciclo ti aspetta") {
		t.Errorf("Try the demo in Italian landed on a page not in Italian:\n%s", text)
	}
}

func TestTheSameBrowserComesBackToItsOwnDemoKitchen(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4, recipes.DemoLLM{}))
	tryTheDemo(t, h, nil, "en")

	if back := h.Get(t, "/"); strings.Contains(back.Body, `id="try-demo"`) {
		t.Error("the browser lent a kitchen came back to the demo's entry, not its kitchen")
	}
	// Pressing the button again, even in the other Language, takes no second kitchen.
	if again := tryTheDemo(t, h, nil, "it"); !strings.Contains(apptest.Text(again.Body), "A Plan Proposal for the next Cycle is waiting") {
		t.Errorf("pressing Try the demo again left the browser's own English kitchen:\n%s", apptest.Text(again.Body))
	}
	if second := tryTheDemo(t, h, another(t, h), "en"); second.StatusCode != http.StatusOK {
		t.Errorf("a second browser asked for the other English kitchen and got %d", second.StatusCode)
	}
	if third := tryTheDemo(t, h, another(t, h), "en"); third.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("a third browser asked for an English kitchen when both were lent and got %d, want 503", third.StatusCode)
	}
}

func TestTheDemoSaysItIsStartingUntilItsKitchensArePlayed(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemoStarting(2, recipes.DemoLLM{}))

	for _, path := range []string{"/", "/plan", "/healthz"} {
		got := h.Get(t, path)
		if got.StatusCode != http.StatusServiceUnavailable || got.Header.Get("Refresh") == "" {
			t.Errorf("GET %s while starting answered %d with Refresh %q, want 503 that reloads", path, got.StatusCode, got.Header.Get("Refresh"))
		}
		for _, want := range []string{"The demo is starting", "La demo si sta avviando"} {
			if path != "/healthz" && !strings.Contains(got.Body, want) {
				t.Errorf("GET %s while starting doesn't say %q", path, want)
			}
		}
	}
	if got := tryTheDemo(t, h, nil, "en"); got.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("Try the demo while starting answered %d, want the starting page", got.StatusCode)
	}

	start := h.Demo.Clock.Now()
	h.Demo.Clock.SkipTo(start.AddDate(0, 0, 11))
	got := h.Get(t, "/")
	if !strings.Contains(got.Body, "Their story has reached Fri, Oct 23. It ends on Wed, Nov 25.") {
		t.Error("the starting page doesn't say how far the story has got")
	}
	h.Demo.Clock.SkipTo(start)

	h.PlayDemo(t)
	if got := h.Get(t, "/healthz"); got.StatusCode != http.StatusOK {
		t.Errorf("GET /healthz once played answered %d", got.StatusCode)
	}
	if got := h.Get(t, "/"); !strings.Contains(got.Body, `id="try-demo"`) {
		t.Error("GET / once played isn't the demo's entry")
	}
}

func TestTheDemoAnswersNoDevRouteAndNoSignInPage(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	tryTheDemo(t, h, nil, "en")

	for _, path := range []string{"/sign-in", "/sign-in/sent", "/auth/confirm", "/_test/mail?email=kitchen-01@demo.invalid"} {
		if got := h.Get(t, path); got.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", path, got.StatusCode)
		}
	}
	for _, path := range []string{"/sign-in", "/auth/confirm", "/_test/clock", "/_test/as", "/_test/seed"} {
		if got := h.PostForm(t, path, url.Values{"now": {"2026-12-01T09:00:00Z"}, "email": {"kitchen-02@demo.invalid"}}); got.StatusCode != http.StatusNotFound {
			t.Errorf("POST %s answered %d, want 404", path, got.StatusCode)
		}
	}
	if today := h.Get(t, "/"); strings.Contains(today.Body, "dev-panel") {
		t.Error("the demo's Today carries the dev panel")
	}
}

func TestTheDemoSavesACopyOfEveryRow(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2, recipes.DemoLLM{}))

	var differ bool
	h.Scan(t, &differ, `
		SELECT (SELECT array_agg(tablename ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public')
			IS DISTINCT FROM (SELECT array_agg(tablename ORDER BY tablename) FROM pg_tables WHERE schemaname = 'demo_copy')`)
	if differ {
		t.Error("demo_copy doesn't hold a copy of every table")
	}
	var rows int
	h.Scan(t, &rows, `SELECT count(*) FROM (TABLE public.movement EXCEPT ALL TABLE demo_copy.movement) AS missing`)
	if rows != 0 {
		t.Errorf("%d Movements are missing from the copy", rows)
	}
	h.Scan(t, &rows, `SELECT count(*) FROM demo_copy."user"`)
	if rows != 2 {
		t.Errorf("the copy holds %d Users, want the 2 Demo Kitchens'", rows)
	}
}

func TestTheDemoCookieLastsAsTheSignInDoes(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	browser := another(t, h)
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := browser.PostForm(h.URL+"/demo", url.Values{"language": {"en"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	ages := map[string]int{}
	for _, c := range res.Cookies() {
		ages[c.Name] = c.MaxAge
	}
	if ages["demo"] <= 0 || ages["demo"] != ages["dandori_access"] {
		t.Errorf("the demo cookie lasts %ds and the sign-in %ds: a browser closed and opened again would keep the sign-in and lose its kitchen", ages["demo"], ages["dandori_access"])
	}
}
