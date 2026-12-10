package apptest

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// Browser is a real, headless Chromium on the app, for the few tests of each page's main
// path that need the UI as the User gets it: htmx, CSS, scripts. It sets the clock only
// through POST /_test/clock, as a browser test against a separately started server would.
type Browser struct {
	playwright.Page
	url    string
	auth   *FakeAuth
	settle func()
}

// Browser opens a browser page on the app, in a browser context of its own: its own
// cookies and storage, so tests running in parallel can't see each other's. Without
// Playwright's Chromium (`mise run browsers`) the test is skipped, except in CI, where
// it fails.
func (h *Harness) Browser(t testing.TB) *Browser {
	t.Helper()
	return h.browser(t, playwright.BrowserNewContextOptions{})
}

// BrowserWithoutJS is a Browser with JavaScript turned off, as the pages are before htmx
// loads or when it fails: what a page shows with no script.
func (h *Harness) BrowserWithoutJS(t testing.TB) *Browser {
	t.Helper()
	return h.browser(t, playwright.BrowserNewContextOptions{JavaScriptEnabled: playwright.Bool(false)})
}

func (h *Harness) browser(t testing.TB, options playwright.BrowserNewContextOptions) *Browser {
	t.Helper()
	browser := chromium(t)
	browserContext, err := browser.NewContext(options)
	if err != nil {
		t.Fatalf("open a browser context: %v", err)
	}
	h.contexts.add(t, browserContext, startPlaywrightTrace(t, browserContext))
	page, err := browserContext.NewPage()
	if err != nil {
		t.Fatalf("open a page: %v", err)
	}
	// An action whose element never shows fails as soon as an expect assertion does, not
	// after Playwright's 30 seconds.
	page.SetDefaultTimeout(10_000)
	failOnPageErrors(t, page)
	return &Browser{Page: page, url: h.URL, auth: h.Auth, settle: h.Settle}
}

// openContexts are the browser contexts a test's Browsers opened. They close together, in
// one cleanup registered with the first, so it runs after every Browser's
// failOnPageErrors: whichever page threw, each context knows whether the test failed when
// it saves its Playwright trace.
type openContexts struct {
	once sync.Once
	mu   sync.Mutex
	open []openContext
}

// openContext is a browser context, with what ends its Playwright trace.
type openContext struct {
	browserContext playwright.BrowserContext
	endTrace       func(failed bool)
}

// add closes `browserContext` when the test ends, after ending its trace with `endTrace`.
func (c *openContexts) add(t testing.TB, browserContext playwright.BrowserContext, endTrace func(failed bool)) {
	c.once.Do(func() { t.Cleanup(c.close(t)) })
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open = append(c.open, openContext{browserContext, endTrace})
}

func (c *openContexts) close(t testing.TB) func() {
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, o := range c.open {
			o.endTrace(t.Failed())
			if err := o.browserContext.Close(); err != nil {
				t.Logf("close the browser context: %v", err)
			}
		}
	}
}

// playwrightTraces names the Playwright traces the test process's Browsers save.
var playwrightTraces playwrightTraceNames

// startPlaywrightTrace records what `browserContext` does, when DANDORI_TRACES names a
// folder: its actions and console as a Playwright trace, and its network, with bodies, as
// a HAR. It returns what ends them: for a test that failed, it saves both there, as
// `name`.zip and `name`.har, with `name` from playwrightTraceNames.next; for one that
// passed, neither. The trace takes no DOM snapshots: they cost internal/app about 12% of
// its time, and a trace records the network only with them, hence the HAR, at under 5%.
func startPlaywrightTrace(t testing.TB, browserContext playwright.BrowserContext) (end func(failed bool)) {
	t.Helper()
	dir := os.Getenv("DANDORI_TRACES")
	if dir == "" {
		return func(bool) {}
	}
	name := filepath.Join(dir, playwrightTraces.next(t.Name()))
	tracing := browserContext.Tracing()
	err := tracing.Start(playwright.TracingStartOptions{
		Title:       playwright.String(t.Name()),
		Snapshots:   playwright.Bool(false),
		Screenshots: playwright.Bool(false),
		Sources:     playwright.Bool(false),
	})
	if err != nil {
		t.Fatalf("start the trace: %v", err)
	}
	// Written at StopHar whatever happened, so removed after a pass.
	if err := tracing.StartHar(name + ".har"); err != nil {
		t.Fatalf("start the HAR: %v", err)
	}
	return func(failed bool) {
		if err := tracing.StopHar(); err != nil {
			t.Logf("save %s.har: %v", name, err)
		}
		if !failed {
			if err := tracing.Stop(); err != nil {
				t.Logf("stop the trace: %v", err)
			}
			if err := os.Remove(name + ".har"); err != nil {
				t.Logf("remove a passing test's HAR: %v", err)
			}
			return
		}
		if err := tracing.Stop(name + ".zip"); err != nil {
			t.Logf("save %s.zip: %v", name, err)
		}
		t.Logf("trace: %s.zip and %s.har", name, name)
	}
}

// playwrightTraceNames hands out the names a test's Playwright traces are saved under.
type playwrightTraceNames struct {
	mu     sync.Mutex
	opened map[string]int
}

// next is the name, without an extension, of the next trace of the test named `testName`:
// that name with / as _, then -2, -3 and so on from its second browser.
func (n *playwrightTraceNames) next(testName string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.opened == nil {
		n.opened = map[string]int{}
	}
	n.opened[testName]++
	name := strings.ReplaceAll(testName, "/", "_")
	if k := n.opened[testName]; k > 1 {
		name += fmt.Sprintf("-%d", k)
	}
	return name
}

// shared is the one Playwright driver and Chromium a test process's Browsers open their
// contexts in: each costs about half a second of CPU to start, which the tests would
// otherwise spend at once, competing for the same cores. The first Browser starts them;
// Main stops them.
var shared struct {
	once    sync.Once
	pw      *playwright.Playwright
	browser playwright.Browser
	err     error // what failed to start, if either did
}

// chromium is the shared Chromium, started on the first call.
func chromium(t testing.TB) playwright.Browser {
	t.Helper()
	shared.once.Do(func() {
		pw, err := playwright.Run(&playwright.RunOptions{Stdout: os.Stderr})
		if err != nil {
			shared.err = fmt.Errorf("start Playwright: %w", err)
			return
		}
		shared.pw = pw
		shared.browser, err = pw.Chromium.Launch()
		if err != nil {
			shared.err = fmt.Errorf("launch Chromium: %w", err)
		}
	})
	if shared.err != nil {
		notInstalled(t, shared.err)
	}
	return shared.browser
}

// Main runs the package's tests, `m`, then stops the Chromium and Playwright driver their
// Browsers shared, if one started. A package whose tests open a Browser calls it from
// its TestMain.
func Main(m *testing.M) {
	code := m.Run()
	if shared.browser != nil {
		if err := shared.browser.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "close Chromium: %v\n", err)
		}
	}
	if shared.pw != nil {
		if err := shared.pw.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "stop Playwright: %v\n", err)
		}
	}
	os.Exit(code)
}

// failOnPageErrors fails the test, as it ends, for each error `page`'s scripts threw and
// nothing caught, which the User would only see in the console.
func failOnPageErrors(t testing.TB, page playwright.Page) {
	var (
		mu     sync.Mutex
		thrown []error
	)
	page.OnPageError(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		thrown = append(thrown, err)
	})
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, err := range thrown {
			t.Errorf("the page threw: %v", err)
		}
	})
}

// notInstalled skips the test when `err`, a browser failing to start, is likely one not
// installed here, and fails it in CI, which installs one.
func notInstalled(t testing.TB, err error) {
	t.Helper()
	if os.Getenv("CI") == "" {
		t.Skipf("%v (run `mise run browsers`)", err)
	}
	t.Fatal(err)
}

// SetClock sets the app's clock to `now` through the test-only switch.
func (b *Browser) SetClock(t testing.TB, now time.Time) {
	t.Helper()
	res, err := b.Request().Post(b.url+"/_test/clock", playwright.APIRequestContextPostOptions{
		Form: map[string]any{"now": now.Format(time.RFC3339)},
	})
	if err != nil {
		t.Fatalf("set the clock: %v", err)
	}
	if res.Status() != http.StatusNoContent {
		body, _ := res.Text()
		t.Fatalf("set the clock: status %d: %s", res.Status(), body)
	}
}

// HeldRequests is the browser's requests to one path, held back as a server slow to
// answer would, until Release lets them through or Fail drops them.
type HeldRequests struct {
	release chan struct{}
	once    sync.Once
	fail    atomic.Bool
	count   atomic.Int32
}

// Hold holds every request the browser makes to `path`, from now until the returned
// HeldRequests is released, and releases them when the test ends.
func (b *Browser) Hold(t testing.TB, path string) *HeldRequests {
	t.Helper()
	h := &HeldRequests{release: make(chan struct{})}
	err := b.Route(b.url+path, func(r playwright.Route) {
		h.count.Add(1)
		<-h.release
		if h.fail.Load() {
			if err := r.Abort(); err != nil {
				t.Logf("drop %s: %v", path, err)
			}
			return
		}
		if err := r.Continue(); err != nil {
			t.Logf("let %s through: %v", path, err)
		}
	})
	if err != nil {
		t.Fatalf("hold %s: %v", path, err)
	}
	t.Cleanup(h.Release)
	return h
}

// Release lets the held requests through, and any made after.
func (h *HeldRequests) Release() { h.once.Do(func() { close(h.release) }) }

// Fail drops the held requests, and any made after, as a lost connection would.
func (h *HeldRequests) Fail() {
	h.fail.Store(true)
	h.Release()
}

// Count is how many requests were held.
func (h *HeldRequests) Count() int { return int(h.count.Load()) }

// Open goes to `path`, as typed into the address bar.
func (b *Browser) Open(t testing.TB, path string) {
	t.Helper()
	res, err := b.Goto(b.url + path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if res.Status() != http.StatusOK {
		t.Fatalf("open %s: status %d", path, res.Status())
	}
}

// SignIn signs the invited `email` in as a User does: asks for a magic link, opens it
// from their mailbox and confirms, landing on Today, or at a first sign-in on the
// Language choice.
func (b *Browser) SignIn(t testing.TB, email string) {
	t.Helper()
	b.Open(t, "/sign-in")
	if err := b.GetByLabel("Email").Fill(email); err != nil {
		t.Fatalf("type the email: %v", err)
	}
	b.Click(t, "Email me a sign-in link")
	b.IsAt(t, "/sign-in/sent")
	if _, err := b.Goto(b.auth.LastLink(t, email)); err != nil {
		t.Fatalf("open the magic link: %v", err)
	}
	b.Click(t, "Sign in to Dandori")
	// Wait for the landing, so a page opened next can't cancel the sign-in.
	if err := b.WaitForURL(regexp.MustCompile(`^[^?]*/(language)?$`)); err != nil {
		t.Fatalf("land after signing in: %v", err)
	}
}

// SignUp signs the invited `email` in for the first time and chooses English, landing
// on Today.
func (b *Browser) SignUp(t testing.TB, email string) {
	t.Helper()
	b.SignIn(t, email)
	b.IsAt(t, "/language")
	b.ChooseLanguage(t, "English", "Continue")
	b.IsAt(t, "/")
}

// ChooseLanguage picks the Language named `name` on the page and submits it with its
// form's button named `submit`.
func (b *Browser) ChooseLanguage(t testing.TB, name, submit string) {
	t.Helper()
	radio := b.GetByRole("radio", playwright.PageGetByRoleOptions{Name: name})
	if err := radio.Check(); err != nil {
		t.Fatalf("choose %s: %v", name, err)
	}
	form := b.Locator("form").Filter(playwright.LocatorFilterOptions{Has: radio})
	if err := form.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: submit, Exact: playwright.Bool(true)}).Click(); err != nil {
		t.Fatalf("click %q: %v", submit, err)
	}
}

// Click clicks the button named `name`, exactly.
func (b *Browser) Click(t testing.TB, name string) {
	t.Helper()
	if err := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: name, Exact: playwright.Bool(true)}).Click(); err != nil {
		t.Fatalf("click %q: %v", name, err)
	}
}

// IsAt waits for the page to be at `path`.
func (b *Browser) IsAt(t testing.TB, path string) {
	t.Helper()
	if err := playwright.NewPlaywrightAssertions().Page(b.Page).ToHaveURL(b.url + path); err != nil {
		t.Fatalf("the page is not at %s: %v", path, err)
	}
}

// Shot saves what the window shows as `name`.png in the folder DANDORI_SHOTS names, doing
// nothing when it names none. Take it after an assertion, which waits for the swap.
func (b *Browser) Shot(t testing.TB, name string) {
	t.Helper()
	b.shot(t, name, false)
}

// ShotPage is Shot of the whole page, below the window too.
func (b *Browser) ShotPage(t testing.TB, name string) {
	t.Helper()
	b.shot(t, name, true)
}

func (b *Browser) shot(t testing.TB, name string, whole bool) {
	t.Helper()
	dir := os.Getenv("DANDORI_SHOTS")
	if dir == "" {
		return
	}
	path := filepath.Join(dir, name+".png")
	if _, err := b.Screenshot(playwright.PageScreenshotOptions{Path: &path, FullPage: &whole}); err != nil {
		t.Fatalf("save %s: %v", path, err)
	}
}

// FollowsRun waits for the page to be a Run's, as starting one lands on, then for every
// Run going to end, and opens the Run's page again to show how it ended: the live page
// may have gone on to what the Run left.
func (b *Browser) FollowsRun(t testing.TB) {
	t.Helper()
	if err := b.WaitForURL(b.url + "/runs/*"); err != nil {
		t.Fatalf("the page is not a Run's: %v", err)
	}
	run := b.URL()
	b.settle()
	if _, err := b.Goto(run); err != nil {
		t.Fatalf("open the Run's page again: %v", err)
	}
}

// Sees checks the page's main content shows `want`.
func (b *Browser) Sees(t testing.TB, want string) {
	t.Helper()
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("main")).ToContainText(want); err != nil {
		t.Errorf("%s does not show %q: %v", b.URL(), want, err)
	}
}

// Shown is the text the page's main content shows, as rendered: what a closed fold hides
// is left out, and each run of white space is one space.
func (b *Browser) Shown(t testing.TB) string {
	t.Helper()
	text, err := b.Locator("main").InnerText()
	if err != nil {
		t.Fatalf("read the page's text: %v", err)
	}
	return strings.Join(strings.Fields(text), " ")
}

// SeesInTurn checks the page's main content shows each of `want`, as rendered, each after
// the one before it.
func (b *Browser) SeesInTurn(t testing.TB, want ...string) {
	t.Helper()
	shown := b.Shown(t)
	rest := shown
	for _, w := range want {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Fatalf("%s does not show %q after what came before it: %s", b.URL(), w, shown)
		}
		rest = rest[i+len(w):]
	}
}

// Opens opens the first fold whose summary holds a line that is `text`, as a day's date
// or a Prep Session's name, by clicking that summary.
func (b *Browser) Opens(t testing.TB, text string) {
	t.Helper()
	summary := b.Locator("summary").Filter(playwright.LocatorFilterOptions{
		Has: b.GetByText(text, playwright.PageGetByTextOptions{Exact: playwright.Bool(true)}),
	})
	if err := summary.First().Click(); err != nil {
		t.Fatalf("open %q: %v", text, err)
	}
}

// Notices are the floating Notices, newest first, wherever on the page they are.
func (b *Browser) Notices() playwright.Locator { return b.Locator("#notices .notice") }

// SeesNotice checks a floating Notice says `want`, once it has dropped in.
func (b *Browser) SeesNotice(t testing.TB, want string) {
	t.Helper()
	notice := playwright.NewPlaywrightAssertions().Locator(b.Notices().Filter(playwright.LocatorFilterOptions{HasText: want}))
	if err := notice.ToBeVisible(); err != nil {
		t.Errorf("%s shows no Notice %q: %v", b.URL(), want, err)
		return
	}
	if err := notice.ToHaveCSS("opacity", "1"); err != nil {
		t.Errorf("%s does not show its Notice %q: %v", b.URL(), want, err)
	}
}
