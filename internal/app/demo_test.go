package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/httpx"
)

// addressesGiven is shared by tests running in parallel, each on a demo of its own.
var addressesGiven atomic.Uint32

// another is a browser of its own on the same demo, at an address of its own: no cookie
// of the harness's.
func another(t *testing.T, h *apptest.Harness) *http.Client {
	t.Helper()
	n := addressesGiven.Add(1)
	return anotherAt(t, h, fmt.Sprintf("198.18.%d.%d", n>>8, n&0xff))
}

// anotherAt is a browser of its own at `address`, as Caddy forwards it.
func anotherAt(t *testing.T, h *apptest.Harness, address string) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := *h.Client
	client.Jar = jar
	client.Transport = forwardedFor{address: address, next: h.Client.Transport}
	return &client
}

type forwardedFor struct {
	address string
	next    http.RoundTripper
}

func (f forwardedFor) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Forwarded-For", f.address)
	return f.next.RoundTrip(r)
}

// tryTheDemo posts the entry's form in `language` from `browser`, the harness's own
// when nil.
func tryTheDemo(t *testing.T, h *apptest.Harness, browser *http.Client, language string) apptest.Response {
	t.Helper()
	if browser == nil {
		browser = h.Client
	}
	return post(t, h, browser, "/demo", url.Values{"language": {language}})
}

func get(t *testing.T, h *apptest.Harness, browser *http.Client, path string) apptest.Response {
	t.Helper()
	res, err := browser.Get(h.URL + path)
	return read(t, res, err)
}

func post(t *testing.T, h *apptest.Harness, browser *http.Client, path string, form url.Values) apptest.Response {
	t.Helper()
	res, err := browser.PostForm(h.URL+path, form)
	return read(t, res, err)
}

func read(t *testing.T, res *http.Response, err error) apptest.Response {
	t.Helper()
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
	h := apptest.Start(t, apptest.WithDemo(4))

	entry := h.Get(t, "/")
	if entry.StatusCode != http.StatusOK {
		t.Fatalf("GET / answered %d", entry.StatusCode)
	}
	if f := apptest.Form(t, entry.Body, "try-demo"); f.ButtonName != "Try it in English" {
		t.Errorf("the English entry's first button is %q, want its own Language's", f.ButtonName)
	}
	page := get(t, h, another(t, h), "/?lang=it").Body
	if f := apptest.Form(t, page, "try-demo"); f.ButtonName != "Provala in italiano" {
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
	h := apptest.Start(t, apptest.WithDemo(4))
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
	h := apptest.Start(t, apptest.WithDemoStarting(2))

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
	h := apptest.Start(t, apptest.WithDemo(2))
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
	h := apptest.Start(t, apptest.WithDemo(2))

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
	h := apptest.Start(t, apptest.WithDemo(2))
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

// firstEnglishKitchenUserID is the User of the kitchen the first browser asking in
// English is lent.
const firstEnglishKitchenUserID = "00000000-0000-4000-9000-000000000001"

// staying is a browser of its own that stays where a redirect leads elsewhere, such as
// "Leave the demo" to production's front page.
func staying(t *testing.T, h *apptest.Harness) *http.Client {
	t.Helper()
	b := another(t, h)
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return b
}

func TestPuttingAKitchenBackRestoresEveryRowOfIt(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2))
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
			END $$`, name, key, firstEnglishKitchenUserID))
	}

	post(t, h, visitor, "/demo/leave", nil)

	isAsSaved(t, h)
}

// isAsSaved fails for each table that differs from the copy saved before any kitchen
// was lent.
func isAsSaved(t *testing.T, h *apptest.Harness) {
	t.Helper()
	var tables []string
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

// unansweringLLM answers no request until its Run is stopped.
type unansweringLLM struct{ stopped chan struct{} }

func (m unansweringLLM) Send(ctx context.Context, _ agent.Request) (agent.Response, error) {
	<-ctx.Done()
	close(m.stopped)
	return agent.Response{}, ctx.Err()
}

func TestStartAgainStopsTheKitchensRunAndEndsItsSignIn(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	tryTheDemo(t, s.Harness, nil, "en")
	model := unansweringLLM{stopped: make(chan struct{})}
	s.Demo.Model.QueueModel(firstEnglishKitchenUserID, model, 1)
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
	case <-model.stopped:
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
	h := apptest.Start(t, apptest.WithDemo(2))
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
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	tryTheDemo(t, s.Harness, nil, "en")
	s.Demo.Model.Queue(firstEnglishKitchenUserID, fakellm.Fail(errors.New("the model is unreachable")))
	s.PastesRecipe("Pasta e ceci\n\n200 g ceci, 100 g pasta")
	s.Sees("Failed")
	s.Submits("start-again")
	s.IsAt("/")
	s.Sees("A Plan Proposal for the next Cycle is waiting")
}

// visitorsExclusion is what a Visitor saves on the Profile, changing their kitchen.
const visitorsExclusion = "coriander"

func changeKitchen(t *testing.T, h *apptest.Harness, visitor *http.Client) {
	t.Helper()
	form := apptest.Form(t, get(t, h, visitor, "/profile").Body, "profile-foods")
	form.Values.Set("exclusions", visitorsExclusion)
	post(t, h, visitor, form.Action, form.Values)
}

func profilePageShowsTheChange(t *testing.T, h *apptest.Harness, visitor *http.Client) bool {
	t.Helper()
	return apptest.Form(t, get(t, h, visitor, "/profile").Body, "profile-foods").Get("exclusions") == visitorsExclusion
}

// storedProfileHasTheChange reads the kitchen's Profile in the database: opening the page
// would be its Visitor coming back.
func storedProfileHasTheChange(t *testing.T, h *apptest.Harness, userID string) bool {
	t.Helper()
	var kept bool
	h.Scan(t, &kept, `SELECT $2 = ANY(exclusions) FROM profile WHERE user_id = $1`, userID, visitorsExclusion)
	return kept
}

// refreshToday asks for Today as its own refresh does, the Visitor away or not.
func refreshToday(t *testing.T, h *apptest.Harness, browser *http.Client) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	req.Header.Set(httpx.SelfRefreshHeader, "true")
	res, err := browser.Do(req)
	read(t, res, err)
}

func TestADemoKitchenIsKeptWhileUsedAndPutBackAnHourAfter(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2))
	start := h.DemoRealClock.Now()
	visitor := another(t, h)
	tryTheDemo(t, h, visitor, "en")
	changeKitchen(t, h, visitor)

	h.DemoRealClock.Set(start.Add(50 * time.Minute))
	if got := get(t, h, visitor, "/"); !strings.Contains(got.Body, "A Plan Proposal for the next Cycle is waiting") {
		t.Fatalf("the Visitor back after 50 minutes lost their kitchen:\n%s", apptest.Text(got.Body))
	}
	h.DemoRealClock.Set(start.Add(100 * time.Minute))
	if !storedProfileHasTheChange(t, h, firstEnglishKitchenUserID) {
		t.Fatal("the kitchen was put back 50 minutes after its Visitor's last page, not an hour")
	}
	// A tab left open on Today refreshes it every 5 minutes.
	refreshToday(t, h, visitor)

	h.DemoRealClock.Set(start.Add(111 * time.Minute))
	if storedProfileHasTheChange(t, h, firstEnglishKitchenUserID) {
		t.Error("the kitchen wasn't put back an hour after its Visitor's last page, Today's refresh aside")
	}
	cleared := get(t, h, visitor, "/plan")
	if got := cleared.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("the page saying the kitchen was cleared has Cache-Control %q, want no-store: a browser keeps a 410 of its own accord", got)
	}
	if cleared.StatusCode != http.StatusGone || !strings.Contains(apptest.Text(cleared.Body), "You were away for an hour") {
		t.Errorf("the Visitor back after an hour got %d:\n%s", cleared.StatusCode, apptest.Text(cleared.Body))
	}
	next := another(t, h)
	if lent := tryTheDemo(t, h, next, "en"); lent.StatusCode != http.StatusOK || lent.Path != "/" {
		t.Fatalf("the next browser asked for the English kitchen put back and got %d at %s", lent.StatusCode, lent.Path)
	}
	if profilePageShowsTheChange(t, h, next) {
		t.Error("the next Visitor was lent the kitchen as the last one left it")
	}
}

// A megabyte is less than any demo's database takes.
func TestPastItsMaxDatabaseSizeTheDemoWipesItAndPlaysAgain(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2), apptest.WithDemoMaxDatabaseMB(1))
	visitor := another(t, h)
	tryTheDemo(t, h, visitor, "en")
	changeKitchen(t, h, visitor)
	h.Exec(t, `CREATE TABLE filler AS SELECT 'as if the demo had grown'`)

	h.DemoRealClock.Set(h.DemoRealClock.Now().Add(time.Minute))

	var filler bool
	if h.Scan(t, &filler, `SELECT to_regclass('filler') IS NOT NULL`); filler {
		t.Error("the demo restarted without wiping its database")
	}
	if got := get(t, h, visitor, "/plan"); got.StatusCode != http.StatusGone || !strings.Contains(apptest.Text(got.Body), "The demo restarted") {
		t.Errorf("the Visitor of before the restart got %d:\n%s", got.StatusCode, apptest.Text(got.Body))
	}
	next := another(t, h)
	if today := tryTheDemo(t, h, next, "en"); !strings.Contains(apptest.Text(today.Body), "A Plan Proposal for the next Cycle is waiting") {
		t.Errorf("a kitchen lent after the restart answered %d without the story's Plan Proposal:\n%s", today.StatusCode, apptest.Text(today.Body))
	}
	if profilePageShowsTheChange(t, h, next) {
		t.Error("a kitchen lent after the restart is as a Visitor left it before")
	}
}

func TestTheDemoWipesNoDatabaseButItsOwn(t *testing.T) {
	var databaseURL string
	h := apptest.Start(t, apptest.WithConfig(func(c *app.Config) { databaseURL = c.DatabaseURL }))
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")

	if err := demo.Wipe(t.Context(), databaseURL); err == nil {
		t.Error("the demo wiped a database of the real app's")
	}
	var users int
	if h.Scan(t, &users, `SELECT count(*) FROM "user"`); users != 1 {
		t.Errorf("%d Users are left, want 1", users)
	}
}

func TestWithEveryKitchenTakenTheOneLeftLongestGoesAfterTenMinutes(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4))
	start := h.DemoRealClock.Now()
	first, second, late := another(t, h), another(t, h), another(t, h)
	tryTheDemo(t, h, first, "en")
	changeKitchen(t, h, first)
	h.DemoRealClock.Set(start.Add(time.Minute))
	tryTheDemo(t, h, second, "en")

	full := tryTheDemo(t, h, late, "en")
	text := apptest.Text(full.Body)
	if full.StatusCode != http.StatusServiceUnavailable || !strings.Contains(text, "Every Demo Kitchen in English is in use") {
		t.Fatalf("a Visitor asking when both English kitchens were in use got %d:\n%s", full.StatusCode, text)
	}
	if f := apptest.Form(t, full.Body, "try-demo"); f.ButtonName != "Provala in italiano" || f.Values.Get("language") != "it" {
		t.Errorf("the full page offers %q for %q, want the Italian kitchens, which are free", f.ButtonName, f.Values.Get("language"))
	}
	if !strings.Contains(full.Body, `href="https://dandori.simopzz.com/"`) {
		t.Error("the full page doesn't link to the landing page")
	}

	tryTheDemo(t, h, another(t, h), "it")
	tryTheDemo(t, h, another(t, h), "it")
	if full := tryTheDemo(t, h, late, "en"); strings.Contains(full.Body, `id="try-demo"`) {
		t.Error("the full page offers the Italian kitchens, all in use")
	}

	h.DemoRealClock.Set(start.Add(11 * time.Minute))
	if lent := tryTheDemo(t, h, late, "en"); lent.StatusCode != http.StatusOK || lent.Path != "/" {
		t.Fatalf("a Visitor asking when an English kitchen was left 10 minutes got %d at %s", lent.StatusCode, lent.Path)
	}
	if profilePageShowsTheChange(t, h, late) {
		t.Error("the kitchen taken over was lent as its last Visitor left it")
	}
	if got := get(t, h, first, "/"); got.StatusCode != http.StatusGone || !strings.Contains(apptest.Text(got.Body), "someone else") {
		t.Errorf("the Visitor whose kitchen was taken over got %d:\n%s", got.StatusCode, apptest.Text(got.Body))
	}
	if got := get(t, h, second, "/"); !strings.Contains(got.Body, "A Plan Proposal for the next Cycle is waiting") {
		t.Errorf("the Visitor left 10 minutes, not the longest, lost their kitchen:\n%s", apptest.Text(got.Body))
	}
}

func TestADemoCookieForAKitchenGoneLeadsEveryPageToTheClearedPage(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2))
	site, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}
	// As a browser lent a kitchen before the demo restarted.
	h.Client.Jar.SetCookies(site, []*http.Cookie{{Name: "demo", Value: "it-FROMBEFORETHERESTART", Path: "/"}})

	if got := h.PostForm(t, "/meals-out", url.Values{"slot": {"dinner"}}); got.StatusCode != http.StatusGone || got.Path != "/" {
		t.Errorf("a form posted with a cookie from before the restart answered %d at %s, want the cleared page", got.StatusCode, got.Path)
	}
	cleared := h.Get(t, "/plan")
	text := apptest.Text(cleared.Body)
	for _, want := range []string{"La tua Cucina Demo è stata sgomberata", "La demo è stata riavviata"} {
		if cleared.StatusCode != http.StatusGone || !strings.Contains(text, want) {
			t.Errorf("GET /plan with a cookie from before the restart answered %d without %q:\n%s", cleared.StatusCode, want, text)
		}
	}
	fresh := apptest.Form(t, cleared.Body, "fresh-kitchen")
	if got := h.PostForm(t, fresh.Action, fresh.Values); !strings.Contains(apptest.Text(got.Body), "Una Proposta di Piano per il prossimo Ciclo ti aspetta") {
		t.Errorf("a fresh kitchen from the cleared page landed on %s:\n%s", got.Path, apptest.Text(got.Body))
	}
}

func isLent(got apptest.Response) bool { return got.StatusCode == http.StatusOK && got.Path == "/" }

func TestAThirdDemoKitchenIsNotLentToOneAddress(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ first, second, third, elsewhere string }{
		"IPv4":    {"203.0.113.7", "203.0.113.7", "203.0.113.7", "203.0.113.8"},
		"IPv6 64": {"2001:db8:0:1::7", "2001:db8:0:1:ffff::8", "2001:db8:0:1::9", "2001:db8:0:2::7"},
	} {
		t.Run(name, func(t *testing.T) {
			h := apptest.Start(t, apptest.WithDemo(6))
			first := anotherAt(t, h, tc.first)
			tryTheDemo(t, h, first, "en")
			tryTheDemo(t, h, anotherAt(t, h, tc.second), "it")

			third := anotherAt(t, h, tc.third)
			got := tryTheDemo(t, h, third, "it")
			text := apptest.Text(got.Body)
			if got.StatusCode != http.StatusTooManyRequests || !strings.Contains(text, "Da questa rete ci sono già Cucine Demo aperte") {
				t.Errorf("a third kitchen asked for in Italian from one address answered %d:\n%s", got.StatusCode, text)
			}
			if !strings.Contains(got.Body, `href="https://dandori.simopzz.com/"`) {
				t.Error("the page over the limit doesn't link to the landing page")
			}
			if got := tryTheDemo(t, h, anotherAt(t, h, tc.elsewhere), "en"); !isLent(got) {
				t.Errorf("a browser at another address got %d", got.StatusCode)
			}

			// The first browser moves to another network, its cookie kept.
			moved := anotherAt(t, h, "192.0.2.1")
			moved.Jar = first.Jar
			if got := tryTheDemo(t, h, moved, "it"); !strings.Contains(got.Body, "A Plan Proposal for the next Cycle is waiting") {
				t.Errorf("the browser that kept its cookie got %d, not its own English kitchen", got.StatusCode)
			}
			if got := post(t, h, moved, "/demo/start-again", nil); !isLent(got) {
				t.Fatalf("Start again answered %d", got.StatusCode)
			}
			if got := tryTheDemo(t, h, third, "en"); got.StatusCode != http.StatusTooManyRequests {
				t.Errorf("once a kitchen lent to the address was started again, a third answered %d", got.StatusCode)
			}

			moved.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			post(t, h, moved, "/demo/leave", nil)
			if got := tryTheDemo(t, h, third, "en"); !isLent(got) {
				t.Errorf("once the address held 1 kitchen, asking for another answered %d", got.StatusCode)
			}
			for _, address := range []string{tc.first, tc.second, tc.third, tc.elsewhere} {
				if strings.Contains(h.Logged(), address) {
					t.Errorf("the log holds the address %s", address)
				}
			}
		})
	}
}

func TestAnAddressOverItsLimitIsLentItsOwnKitchenLeftTenMinutes(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(6))
	start := h.DemoRealClock.Now()
	const office = "203.0.113.7"
	elsewhere, first, second, third := another(t, h), anotherAt(t, h, office), anotherAt(t, h, office), anotherAt(t, h, office)
	// Left longest of all, but at another address.
	tryTheDemo(t, h, elsewhere, "en")
	h.DemoRealClock.Set(start.Add(time.Minute))
	tryTheDemo(t, h, first, "en")
	changeKitchen(t, h, first)
	h.DemoRealClock.Set(start.Add(2 * time.Minute))
	tryTheDemo(t, h, second, "en")

	h.DemoRealClock.Set(start.Add(10*time.Minute + 30*time.Second))
	if got := tryTheDemo(t, h, third, "en"); got.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("a third kitchen asked for when the address's own were left under 10 minutes answered %d", got.StatusCode)
	}
	h.DemoRealClock.Set(start.Add(13 * time.Minute))
	if got := tryTheDemo(t, h, third, "en"); !isLent(got) {
		t.Fatalf("a third kitchen asked for when both of the address's were left 10 minutes answered %d", got.StatusCode)
	}
	if storedProfileHasTheChange(t, h, "00000000-0000-4000-9000-000000000003") || profilePageShowsTheChange(t, h, third) {
		t.Error("the address's own kitchen was lent again as its last Visitor left it")
	}
	got := get(t, h, first, "/")
	if text := apptest.Text(got.Body); got.StatusCode != http.StatusGone || !strings.Contains(text, "asked for from your network") {
		t.Errorf("the browser whose kitchen its own address was lent again got %d:\n%s", got.StatusCode, text)
	}
	for name, browser := range map[string]*http.Client{"the address's other browser": second, "the browser elsewhere": elsewhere} {
		if got := get(t, h, browser, "/"); !isLent(got) {
			t.Errorf("%s lost its kitchen: %d", name, got.StatusCode)
		}
	}
}

func TestAnAddressOverItsLimitExchangesItsKitchenForOneInTheLanguageAskedFor(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4))
	start := h.DemoRealClock.Now()
	const office = "203.0.113.7"
	italian, english, third := anotherAt(t, h, office), anotherAt(t, h, office), anotherAt(t, h, office)
	tryTheDemo(t, h, italian, "it")
	changeKitchen(t, h, italian)
	h.DemoRealClock.Set(start.Add(5 * time.Minute))
	tryTheDemo(t, h, english, "en")
	elsewhere := staying(t, h)
	tryTheDemo(t, h, elsewhere, "en")

	h.DemoRealClock.Set(start.Add(11 * time.Minute))
	if got := tryTheDemo(t, h, third, "en"); got.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("with every English kitchen in use, asking for one answered %d, want the full page", got.StatusCode)
	}
	if !storedProfileHasTheChange(t, h, "00000000-0000-4000-9000-000000000002") {
		t.Fatal("the address's Italian kitchen was put back though no English one could be lent")
	}

	post(t, h, elsewhere, "/demo/leave", nil)
	if got := tryTheDemo(t, h, third, "en"); !strings.Contains(got.Body, "A Plan Proposal for the next Cycle is waiting") {
		t.Fatalf("asking for a free English kitchen in exchange answered %d", got.StatusCode)
	}
	if storedProfileHasTheChange(t, h, "00000000-0000-4000-9000-000000000002") {
		t.Error("the Italian kitchen exchanged wasn't put back")
	}
	if got := get(t, h, italian, "/"); got.StatusCode != http.StatusGone || !strings.Contains(apptest.Text(got.Body), "dalla tua rete") {
		t.Errorf("the browser whose Italian kitchen was exchanged got %d:\n%s", got.StatusCode, apptest.Text(got.Body))
	}
	// Both Italian kitchens are free again.
	for range 2 {
		if got := tryTheDemo(t, h, another(t, h), "it"); !isLent(got) {
			t.Errorf("an Italian kitchen asked for once the exchanged one was freed answered %d", got.StatusCode)
		}
	}
}

func TestAnAddressLentItsOwnKitchenWithEveryOtherInUseGivesUpOnlyThatOne(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4))
	start := h.DemoRealClock.Now()
	const office = "203.0.113.7"
	italian, english, stranger := anotherAt(t, h, office), anotherAt(t, h, office), another(t, h)
	tryTheDemo(t, h, italian, "it")
	h.DemoRealClock.Set(start.Add(5 * time.Minute))
	tryTheDemo(t, h, english, "en")
	h.DemoRealClock.Set(start.Add(16 * time.Minute))
	tryTheDemo(t, h, stranger, "en")

	if got := tryTheDemo(t, h, anotherAt(t, h, office), "en"); !isLent(got) {
		t.Fatalf("asking for the address's own English kitchen, left 11 minutes, answered %d", got.StatusCode)
	}
	got := get(t, h, english, "/")
	if text := apptest.Text(got.Body); got.StatusCode != http.StatusGone || !strings.Contains(text, "asked for from your network") {
		t.Errorf("the browser whose English kitchen its own address was lent got %d:\n%s", got.StatusCode, text)
	}
	if got := get(t, h, italian, "/"); !isLent(got) {
		t.Errorf("the address's Italian kitchen went too: %d", got.StatusCode)
	}
}

func TestABrowserIsToldWhyItsKitchenWentThoughItFailedToGoBack(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(4))
	start := h.DemoRealClock.Now()
	const office = "203.0.113.7"
	italian := anotherAt(t, h, office)
	tryTheDemo(t, h, italian, "it")
	h.DemoRealClock.Set(start.Add(time.Minute))
	tryTheDemo(t, h, anotherAt(t, h, office), "it")
	h.Exec(t, `DROP SCHEMA demo_copy CASCADE`)

	h.DemoRealClock.Set(start.Add(11 * time.Minute))
	if got := tryTheDemo(t, h, anotherAt(t, h, office), "en"); !isLent(got) {
		t.Fatalf("asking for a free English kitchen in exchange answered %d", got.StatusCode)
	}
	if got := get(t, h, italian, "/"); got.StatusCode != http.StatusGone || !strings.Contains(apptest.Text(got.Body), "dalla tua rete") {
		t.Errorf("the browser whose kitchen failed to go back got %d:\n%s", got.StatusCode, apptest.Text(got.Body))
	}
}

func TestAStartAgainThatCantSignInSaysSo(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(1))
	tryTheDemo(t, s.Harness, nil, "en")
	s.Auth.RateLimit(true)
	if got := s.PostForm(t, "/demo/start-again", nil); got.StatusCode != http.StatusInternalServerError {
		t.Fatalf("Start again answered %d with Auth failing, want 500", got.StatusCode)
	}
	s.Auth.RateLimit(false)
	page := s.Get(t, "/")
	if shown := apptest.Text(page.Body); page.StatusCode != http.StatusGone || !strings.Contains(shown, "Starting again didn't finish") {
		t.Errorf("the next page answered %d: %s", page.StatusCode, shown)
	}
}
