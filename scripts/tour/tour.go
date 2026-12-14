package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
)

// The widths, and window heights, of the two screenshots of each entry.
var (
	desktop = playwright.Size{Width: 1280, Height: 800}
	phone   = playwright.Size{Width: 390, Height: 844}
)

// Tour is what a tour saw: the server's clock as it began, and an Entry for each State.
type Tour struct {
	Base, Clock string
	Entries     []Entry
}

// Entry is a State as the tour saw it: its two screenshots, by file name, and what it
// didn't show of what the states table says.
type Entry struct {
	N              int
	State          devmode.State
	Desktop, Phone string
	// Problems are why it isn't the state the table says: none when it is, or when
	// nothing could tell.
	Problems []string
}

// IsChecked is whether the tour could tell the entry shows its state: it has a text
// it Sees.
func (e Entry) IsChecked() bool { return e.State.Sees != "" }

// missedEntries are the entries with a problem.
func (t Tour) missedEntries() []Entry {
	var m []Entry
	for _, e := range t.Entries {
		if len(e.Problems) > 0 {
			m = append(m, e)
		}
	}
	return m
}

// tour opens every State on the server at `base` as its User, in a headless Chromium, and
// saves its screenshots in `out`. It fails before a screenshot when the server's clock
// isn't the story's "now": the table tells the pages at that time.
func tour(base, out string) (Tour, error) {
	t := Tour{Base: base}
	pw, err := playwright.Run(&playwright.RunOptions{Verbose: false})
	if err != nil {
		return t, fmt.Errorf("start Playwright (mise run browsers installs it): %w", err)
	}
	defer func() { _ = pw.Stop() }()
	browser, err := pw.Chromium.Launch()
	if err != nil {
		return t, fmt.Errorf("launch Chromium (mise run browsers installs it): %w", err)
	}
	defer func() { _ = browser.Close() }()

	if t.Clock, err = readClock(browser, base); err != nil {
		return t, err
	}
	loc, err := time.LoadLocation(clock.DefaultZone)
	if err != nil {
		return t, err
	}
	if want := devmode.StoryNow(loc).Format(panelTime); t.Clock != want {
		return t, fmt.Errorf("the server's clock is at %s, not the story's now, %s: start it afresh with DANDORI_DEV_SEED=story mise run dev", t.Clock, want)
	}

	// Each User's browser, or why they couldn't be signed in: a failed sign-in or visit
	// is its entries' problem, and the tour goes on to the next.
	contexts := map[string]playwright.BrowserContext{}
	refused := map[string]error{}
	for i, s := range devmode.States {
		e := Entry{N: i + 1, State: s}
		name := fmt.Sprintf("%03d-%s-%s", e.N, strings.Split(s.User.Email, "@")[0], slug(s.Path))
		e.Desktop, e.Phone = name+"-desktop.png", name+"-phone.png"
		fmt.Printf("%3d/%d %s %s\n", e.N, len(devmode.States), s.User.Email, s.Path)
		ctx, ok := contexts[s.User.Email]
		if !ok && refused[s.User.Email] == nil {
			ctx, err = signIn(browser, base, s.User.Email)
			if err != nil {
				refused[s.User.Email] = err
			} else {
				defer func() { _ = ctx.Close() }()
				contexts[s.User.Email] = ctx
			}
		}
		if err := refused[s.User.Email]; err != nil {
			e.Problems = []string{err.Error()}
		} else {
			e.Problems = visit(ctx, base, s, filepath.Join(out, e.Desktop), filepath.Join(out, e.Phone))
		}
		t.Entries = append(t.Entries, e)
	}
	return t, nil
}

// patience is how long, in milliseconds, the tour waits for a page to show what it
// looks for.
var patience = playwright.Float(5000)

// panelTime is how the dev panel shows the clock.
const panelTime = "Mon 2 Jan 2006, 15:04"

// readClock is the server's clock as the dev panel of its sign-in page shows it.
func readClock(browser playwright.Browser, base string) (string, error) {
	page, err := browser.NewPage()
	if err != nil {
		return "", err
	}
	defer func() { _ = page.Close() }()
	if _, err := page.Goto(base + "/sign-in"); err != nil {
		return "", fmt.Errorf("open the dev server (start it with DANDORI_DEV_SEED=story mise run dev): %w", err)
	}
	now, err := page.Locator("#dev-panel .dev-panel-now").TextContent(playwright.LocatorTextContentOptions{Timeout: patience})
	if err != nil {
		return "", fmt.Errorf("read the dev panel's clock: is the server in dev mode? %w", err)
	}
	return strings.TrimSpace(now), nil
}

// signIn is a browser of its own for the User `email`, signed in through the dev switch
// without following its redirect, so it doesn't open Today before the tour does.
func signIn(browser playwright.Browser, base, email string) (playwright.BrowserContext, error) {
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{Viewport: &desktop})
	if err != nil {
		return nil, err
	}
	resp, err := ctx.Request().Post(base+"/_test/as", playwright.APIRequestContextPostOptions{
		Form:         map[string]any{"email": email},
		MaxRedirects: playwright.Int(0),
	})
	if err != nil {
		return nil, fmt.Errorf("sign in as %s: %w", email, err)
	}
	if resp.Status() != http.StatusSeeOther && resp.Status() != http.StatusFound {
		return nil, fmt.Errorf("sign in as %s: the dev switch answered %d (is the server seeded?)", email, resp.Status())
	}
	return ctx, nil
}

// visit opens `s` in `ctx` at desktop width and saves it to `desktopFile`, then loads the
// same document again at phone width and saves it to `phoneFile`: the server is asked for
// the page once, so a page a visit changes, as Today is, is the same in both. Problems
// are why it isn't the state `s` says, a visit that failed included.
func visit(ctx playwright.BrowserContext, base string, s devmode.State, desktopFile, phoneFile string) []string {
	var (
		mu       sync.Mutex
		problems []string
	)
	problem := func(p string) {
		mu.Lock()
		defer mu.Unlock()
		problems = append(problems, p)
	}
	failed := func(err error) []string {
		problem("the tour failed here: " + err.Error())
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(problems)
	}
	scriptFailed := func(err error) { problem("a script failed: " + err.Error()) }

	target := s.Path
	if s.IsSheet() {
		target = s.Openers[0]
	}
	page, err := ctx.NewPage()
	if err != nil {
		return failed(err)
	}
	defer func() { _ = page.Close() }()
	page.OnPageError(scriptFailed)
	resp, err := page.Goto(base + target)
	if err != nil {
		return failed(err)
	}
	if resp.Status() != http.StatusOK {
		problem(fmt.Sprintf("GET %s answered %d", target, resp.Status()))
	}
	if at := pathAndQuery(page.URL()); at != target {
		problem(fmt.Sprintf("landed on %s, not %s", at, target))
	}
	body, err := resp.Body()
	if err != nil {
		return failed(err)
	}
	headers := resp.Headers()
	for _, h := range []string{"content-encoding", "content-length", "set-cookie"} {
		delete(headers, h)
	}

	shownIn, p := show(page, s)
	for _, p := range p {
		problem(p)
	}
	if s.Sees != "" && len(p) == 0 {
		shown, err := visibleText(page.Locator(shownIn).First())
		if err != nil || !strings.Contains(shown, s.Sees) {
			problem(fmt.Sprintf("doesn't show %q", s.Sees))
		}
	}
	if err := screenshot(page, desktopFile, !s.IsSheet(), problem); err != nil {
		return failed(err)
	}

	phonePage, err := ctx.NewPage()
	if err != nil {
		return failed(err)
	}
	defer func() { _ = phonePage.Close() }()
	phonePage.OnPageError(scriptFailed)
	if err := phonePage.SetViewportSize(phone.Width, phone.Height); err != nil {
		return failed(err)
	}
	document := base + target
	status := resp.Status()
	if err := phonePage.Route(func(u string) bool { return u == document }, func(r playwright.Route) {
		_ = r.Fulfill(playwright.RouteFulfillOptions{Status: &status, Headers: headers, Body: body})
	}, 1); err != nil {
		return failed(err)
	}
	if _, err := phonePage.Goto(document); err != nil {
		return failed(err)
	}
	if _, p := show(phonePage, s); len(p) > 0 {
		problem("at phone width: " + strings.Join(p, "; "))
	}
	if err := screenshot(phonePage, phoneFile, !s.IsSheet(), func(p string) { problem("at phone width: " + p) }); err != nil {
		return failed(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(problems)
}

// visibleText is the text of `l` a User can see, its whitespace collapsed: what a closed
// fold hides is left out. It is as written, not as rendered, as CheckStates reads it: a
// textarea's and an uppercased label's are there.
func visibleText(l playwright.Locator) (string, error) {
	text, err := l.Evaluate(`e => {
		const nodes = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
		let text = "";
		while (nodes.nextNode()) {
			if (nodes.currentNode.parentElement.checkVisibility()) text += nodes.currentNode.data;
		}
		return text;
	}`, nil, playwright.LocatorEvaluateOptions{Timeout: patience})
	if err != nil {
		return "", err
	}
	s, _ := text.(string)
	return strings.Join(strings.Fields(s), " "), nil
}

// show brings `page`, loaded, to what `s` shows: a sheet opened as the User opens it, by
// each of its Taps in turn, then its Fold opened. `shownIn` is the element whose text
// holds what `s` Sees: the sheet, or the page's main content. Problems are why
// it couldn't.
func show(page playwright.Page, s devmode.State) (shownIn string, problems []string) {
	shownIn = "main"
	// It lies over the page, and on a phone over what a User taps.
	if _, err := page.Evaluate(`document.getElementById("dev-panel")?.remove()`); err != nil {
		return "", []string{err.Error()}
	}
	for _, tap := range s.Taps() {
		link := page.Locator(`[hx-get^="` + tap.Opens + `"]:visible`).First()
		sheet, err := link.GetAttribute("data-sheet", playwright.LocatorGetAttributeOptions{Timeout: patience})
		if err != nil {
			return "", []string{fmt.Sprintf("no link on %s that opens %s", tap.On, tap.Opens)}
		}
		shownIn = "dialog#" + sheet
		loaded := func(r playwright.Response) bool { return strings.HasPrefix(pathAndQuery(r.URL()), tap.Opens) }
		resp, err := page.ExpectResponse(loaded, func() error {
			return link.Click(playwright.LocatorClickOptions{Timeout: patience})
		}, playwright.PageExpectResponseOptions{Timeout: patience})
		if err != nil {
			return "", []string{fmt.Sprintf("tapping the link on %s to %s loaded nothing: %v", tap.On, tap.Opens, err)}
		}
		if resp.Status() != http.StatusOK {
			return "", []string{fmt.Sprintf("GET %s answered %d", tap.Opens, resp.Status())}
		}
		if err := page.Locator(shownIn + "[open]").WaitFor(playwright.LocatorWaitForOptions{Timeout: patience}); err != nil {
			return "", []string{fmt.Sprintf("the sheet %s didn't open over %s", tap.Opens, tap.On)}
		}
	}
	if s.Fold != "" {
		summary := playwright.LocatorFilterOptions{HasText: regexp.MustCompile(`^\s*` + regexp.QuoteMeta(s.Fold) + `\s*$`)}
		if err := page.Locator(shownIn + " details > summary").Filter(summary).First().Click(playwright.LocatorClickOptions{Timeout: patience}); err != nil {
			return "", []string{fmt.Sprintf("no fold %q to open", s.Fold)}
		}
		if err := page.Locator(shownIn + " details[open] > summary").Filter(summary).First().WaitFor(playwright.LocatorWaitForOptions{Timeout: patience}); err != nil {
			return "", []string{fmt.Sprintf("the fold %q didn't open", s.Fold)}
		}
	}
	return shownIn, nil
}

// screenshot saves `page` to `file`, without the dev panel, once its fonts have loaded
// and its animations that end have ended: a Run going spins for ever. When `whole`, it is
// all of the page, shot in a window as tall as the page, so what is fixed to the window's
// bottom, as the phone's tabs are, is at the page's; else it is the window, which is all
// an open sheet is drawn over. A page taller than tallest is cut there, a `problem`.
func screenshot(page playwright.Page, file string, whole bool, problem func(string)) error {
	if whole {
		size := page.ViewportSize()
		defer func() { _ = page.SetViewportSize(size.Width, size.Height) }()
		height, err := page.Evaluate(`document.documentElement.scrollHeight`)
		if err != nil {
			return err
		}
		var h int
		switch v := height.(type) {
		case int:
			h = v
		case float64:
			h = int(v)
		default:
			return fmt.Errorf("the page's height is %v", height)
		}
		if h > tallest {
			problem(fmt.Sprintf("the page is %dpx tall: its screenshot is cut at %dpx", h, tallest))
		}
		if err := page.SetViewportSize(size.Width, min(max(h, size.Height), tallest)); err != nil {
			return err
		}
	}
	if _, err := page.Evaluate(`async () => {
		document.getElementById("dev-panel")?.remove();
		await document.fonts.ready;
		await Promise.all(document.getAnimations()
			.filter(a => a.effect?.getComputedTiming().iterations !== Infinity)
			.map(a => a.finished.catch(() => {})));
	}`); err != nil {
		return err
	}
	_, err := page.Screenshot(playwright.PageScreenshotOptions{Path: &file, Animations: playwright.ScreenshotAnimationsDisabled})
	if err != nil {
		return errors.Join(fmt.Errorf("save %s", file), err)
	}
	return nil
}

// tallest is the tallest screenshot, in pixels: Chromium draws no taller.
const tallest = 16000

// pathAndQuery is `raw`'s path and query, as the states table writes them.
func pathAndQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.RequestURI()
}

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// slug is `path` as a file name: "today" for Today's.
func slug(path string) string {
	s := strings.Trim(notWord.ReplaceAllString(strings.ToLower(path), "-"), "-")
	if s == "" {
		return "today"
	}
	return s
}
