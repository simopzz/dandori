package app_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/agent"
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

// tryTheDemo posts the entry's form in `language` from `browser`, the harness's own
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
	// The same browser presses the button again, in the other Language.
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

// firstEnglishKitchen is the User of the kitchen the first browser asking in English
// is lent.
const firstEnglishKitchen = "00000000-0000-4000-9000-000000000001"

// staying is a browser of its own that stays where a redirect leads elsewhere, such as
// "Leave the demo" to production's front page.
func staying(t *testing.T, h *apptest.Harness) *http.Client {
	t.Helper()
	b := another(t, h)
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return b
}

func post(t *testing.T, h *apptest.Harness, browser *http.Client, path string, form url.Values) apptest.Response {
	t.Helper()
	res, err := browser.PostForm(h.URL+path, form)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return apptest.Response{StatusCode: res.StatusCode, Header: res.Header, Path: res.Request.URL.Path}
}

func get(t *testing.T, h *apptest.Harness, browser *http.Client, path string) apptest.Response {
	t.Helper()
	res, err := browser.Get(h.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return apptest.Response{StatusCode: res.StatusCode, Header: res.Header, Body: string(body), Path: res.Request.URL.Path}
}

func TestPuttingAKitchenBackRestoresEveryRowOfIt(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	visitor := staying(t, h)
	post(t, h, visitor, "/demo", url.Values{"language": {"en"}})
	if profile := get(t, h, visitor, "/profile"); !strings.Contains(profile.Body, `id="leave-demo"`) {
		t.Fatalf("the demo's Profile has no Leave the demo:\n%s", apptest.Text(profile.Body))
	}

	// The Visitor's changes stand in for every row of the kitchen gone, in every table it
	// has rows in.
	var tables []string
	h.Scan(t, &tables, `SELECT array_agg(tablename::text ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`)
	for _, table := range tables {
		key := "user_id"
		if table == "user" {
			key = "id"
		}
		name := pgx.Identifier{"public", table}.Sanitize()
		h.Exec(t, fmt.Sprintf(`
			DO $$ BEGIN
				SET LOCAL session_replication_role = replica;
				DELETE FROM %s WHERE %s = '%s';
			END $$`, name, key, firstEnglishKitchen))
	}

	post(t, h, visitor, "/demo/leave", nil)

	h.Scan(t, &tables, `SELECT array_agg(tablename::text ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public'`)
	for _, table := range tables {
		live, saved := pgx.Identifier{"public", table}.Sanitize(), pgx.Identifier{"demo_copy", table}.Sanitize()
		var differ int
		h.Scan(t, &differ, fmt.Sprintf(`SELECT count(*) FROM ((TABLE %[1]s EXCEPT ALL TABLE %[2]s) UNION ALL (TABLE %[2]s EXCEPT ALL TABLE %[1]s)) AS d`, live, saved))
		if differ != 0 {
			t.Errorf("%d rows of %s differ from the saved copy once the kitchen is put back", differ, table)
		}
	}
}

// heldLLM answers no request until its Run is stopped.
type heldLLM struct{ stopped chan struct{} }

func (m heldLLM) Send(ctx context.Context, _ agent.Request) (agent.Response, error) {
	<-ctx.Done()
	close(m.stopped)
	return agent.Response{}, ctx.Err()
}

func TestStartAgainStopsTheKitchensRunAndEndsItsSignIn(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	tryTheDemo(t, s.Harness, nil, "en")
	held := heldLLM{stopped: make(chan struct{})}
	s.Demo.Model.QueueModel(firstEnglishKitchen, held, 1)
	s.StartsPastingRecipe("Pasta e ceci\n\n200 g ceci, 100 g pasta")
	site, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	oldTab := another(t, s.Harness)
	oldTab.Jar.SetCookies(site, s.Client.Jar.Cookies(site))

	s.Open("/profile")
	s.Submits("start-again")
	s.IsAt("/")
	s.Sees("A Plan Proposal for the next Cycle is waiting")

	select {
	case <-held.stopped:
	default:
		t.Error("the Run going in the kitchen was still going once it was put back")
	}
	if got := get(t, s.Harness, oldTab, "/"); !strings.Contains(got.Body, `id="try-demo"`) {
		t.Errorf("the session from before Start again opened %s, not the demo's entry", got.Path)
	}
	s.Open("/profile")
	s.Sees("Your Demo Kitchen")
}

func TestLeaveTheDemoFreesTheKitchenAtOnce(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	visitor, next := staying(t, h), staying(t, h)
	post(t, h, visitor, "/demo", url.Values{"language": {"en"}})
	if res := post(t, h, next, "/demo", url.Values{"language": {"en"}}); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a second browser asked for the one English kitchen, lent, and got %d", res.StatusCode)
	}

	profile := get(t, h, visitor, "/profile")
	if strings.Contains(profile.Body, `id="sign-out"`) || !strings.Contains(profile.Body, `id="leave-demo"`) {
		t.Errorf("the demo's Profile offers Sign out, or no Leave the demo:\n%s", apptest.Text(profile.Body))
	}
	left := post(t, h, visitor, "/demo/leave", nil)
	if left.StatusCode != http.StatusSeeOther || left.Header.Get("Location") != "https://dandori.simopzz.com/" {
		t.Errorf("Leave the demo answered %d to %q, want a redirect to the landing page", left.StatusCode, left.Header.Get("Location"))
	}
	if got := get(t, h, visitor, "/"); !strings.Contains(got.Body, `id="try-demo"`) {
		t.Error("the browser that left the demo still opens the kitchen")
	}
	if res := post(t, h, next, "/demo", url.Values{"language": {"en"}}); res.StatusCode != http.StatusSeeOther {
		t.Errorf("the next browser asked for the English kitchen once left and got %d", res.StatusCode)
	}
}

func TestADemoRunThatFailsOffersToStartAgain(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2, recipes.DemoLLM{}))
	tryTheDemo(t, s.Harness, nil, "en")
	// No model answers the kitchen's Run once the story has played.
	s.PastesRecipe("Pasta e ceci\n\n200 g ceci, 100 g pasta")
	s.Sees("Failed")
	s.Submits("start-again")
	s.IsAt("/")
	s.Sees("A Plan Proposal for the next Cycle is waiting")
}
