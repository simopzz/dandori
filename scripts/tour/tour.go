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
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/scripts/devserver"
)

// The widths, and window heights, of the two screenshots of each entry.
var (
	desktop = playwright.Size{Width: 1280, Height: 800}
	phone   = playwright.Size{Width: 390, Height: 844}
)

type Tour struct {
	Base, Clock string
	Entries     []Entry
}

// Entry's screenshots are by file name.
type Entry struct {
	N              int
	State          story.State
	Desktop, Phone string
	// Problems are why it isn't the state the table says: none when it is, or when
	// nothing could tell.
	Problems []string
}

// IsChecked is whether the tour could tell the entry shows its state: it has a text
// it Sees.
func (e Entry) IsChecked() bool { return e.State.Sees != "" }

func (t Tour) missedEntries() []Entry {
	var m []Entry
	for _, e := range t.Entries {
		if len(e.Problems) > 0 {
			m = append(m, e)
		}
	}
	return m
}

// tour fails before a screenshot when the server's clock isn't the story's "now": the
// table tells the pages at that time.
func tour(base, out string) (Tour, error) {
	t := Tour{Base: base}
	browser, stop, err := devserver.Browser()
	if err != nil {
		return t, err
	}
	defer stop()

	if t.Clock, err = devserver.Clock(browser, base); err != nil {
		return t, err
	}
	loc, err := time.LoadLocation(clock.DefaultZone)
	if err != nil {
		return t, err
	}
	if want := story.Now(loc).Format(devserver.ClockFormat); t.Clock != want {
		return t, fmt.Errorf("the server's clock is at %s, not the story's now, %s: start it afresh with DANDORI_DEV_SEED=story mise run dev", t.Clock, want)
	}

	options := playwright.BrowserNewContextOptions{
		Viewport: &desktop,
		// The landing page's day runs down the page: sideways, it fits no
		// whole-page shot.
		ReducedMotion: playwright.ReducedMotionReduce,
	}
	// Each User's cookies, or why they couldn't be signed in: a failed sign-in or visit
	// is its entries' problem, and the tour goes on to the next.
	signedIn := map[string]*playwright.StorageState{}
	refused := map[string]error{}
	for i, s := range story.States {
		e := Entry{N: i + 1, State: s}
		name := fmt.Sprintf("%03d-%s-%s", e.N, strings.Split(s.User.Email, "@")[0], slug(s.Path))
		e.Desktop, e.Phone = name+"-desktop.png", name+"-phone.png"
		t.Entries = append(t.Entries, e)
		if signedIn[s.User.Email] == nil && refused[s.User.Email] == nil {
			signedIn[s.User.Email], refused[s.User.Email] = signIn(browser, base, s.User.Email, options)
		}
	}

	waiting := make(chan []*Entry, len(t.Entries))
	for _, turn := range turns(t.Entries) {
		waiting <- turn
	}
	close(waiting)
	// Each its own Chromium: one fails to draw many tall pages at once.
	browsers := make([]playwright.Browser, atOnce)
	for i := range browsers {
		if browsers[i], err = browser.BrowserType().Launch(); err != nil {
			return t, err
		}
		defer func() { _ = browsers[i].Close() }()
	}
	var wg sync.WaitGroup
	for _, own := range browsers {
		wg.Go(func() {
			for turn := range waiting {
				for _, e := range turn {
					s := e.State
					fmt.Printf("%3d/%d %s %s\n", e.N, len(t.Entries), s.User.Email, s.Path)
					if err := refused[s.User.Email]; err != nil {
						e.Problems = []string{err.Error()}
						continue
					}
					as := options
					as.StorageState = signedIn[s.User.Email].ToOptionalStorageState()
					ctx, err := own.NewContext(as)
					if err != nil {
						e.Problems = []string{err.Error()}
						continue
					}
					e.Problems = visit(ctx, base, s, filepath.Join(out, e.Desktop), filepath.Join(out, e.Phone))
					_ = ctx.Close()
				}
			}
		})
	}
	wg.Wait()
	return t, nil
}

func signIn(browser playwright.Browser, base, email string, options playwright.BrowserNewContextOptions) (*playwright.StorageState, error) {
	ctx, err := devserver.SignIn(browser, base, email, options)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ctx.Close() }()
	return ctx.StorageState()
}

// atOnce is how many entries are visited at a time.
const atOnce = 8

// turns are the entries to visit one after another, each turn beside the others. Opening
// Today moves its "Since you last looked", so a User's entries that open it share a turn,
// in the table's order. No other visit changes what another shows.
func turns(entries []Entry) [][]*Entry {
	var all [][]*Entry
	today := map[string]int{}
	for i := range entries {
		e := &entries[i]
		if opened(e.State) != "/" {
			all = append(all, []*Entry{e})
			continue
		}
		at, ok := today[e.State.User.Email]
		if !ok {
			at = len(all)
			today[e.State.User.Email] = at
			all = append(all, nil)
		}
		all[at] = append(all[at], e)
	}
	return all
}

// opened is the page the tour loads for `s`: a sheet is opened from its first Opener.
func opened(s story.State) string {
	if s.IsSheet() {
		return s.Openers[0]
	}
	return s.Path
}

// patience is in milliseconds.
var patience = playwright.Float(5000)

// visit loads the same document at phone width after desktop: the server is asked for the
// page once, so a page a visit changes, as Today is, is the same in both. Problems are
// why it isn't the state `s` says, a visit that failed included.
func visit(ctx playwright.BrowserContext, base string, s story.State, desktopFile, phoneFile string) []string {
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

	target := opened(s)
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

	whole := !s.IsSheet() && s.SheetButton == ""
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
	if err := screenshot(page, desktopFile, whole, problem); err != nil {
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
	// By URL and left on: a func would hold every request to ask it, and a route that
	// ends while the page loads can leave one held for ever.
	if err := phonePage.Route(regexp.MustCompile("^"+regexp.QuoteMeta(document)+"$"), func(r playwright.Route) {
		_ = r.Fulfill(playwright.RouteFulfillOptions{Status: &status, Headers: headers, Body: body})
	}); err != nil {
		return failed(err)
	}
	if _, err := phonePage.Goto(document); err != nil {
		return failed(err)
	}
	if _, p := show(phonePage, s); len(p) > 0 {
		problem("at phone width: " + strings.Join(p, "; "))
	}
	if err := screenshot(phonePage, phoneFile, whole, func(p string) { problem("at phone width: " + p) }); err != nil {
		return failed(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(problems)
}

// visibleText leaves out what a closed fold hides. It is as written, not as rendered, as
// CheckStates reads it: a textarea's and an uppercased label's are there.
func visibleText(l playwright.Locator) (string, error) {
	text, err := l.Evaluate(`e => {
		const nodes = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
		let text = "";
		while (nodes.nextNode()) {
			if (nodes.currentNode.parentElement.checkVisibility()) text += nodes.currentNode.data + " ";
		}
		return text;
	}`, nil, playwright.LocatorEvaluateOptions{Timeout: patience})
	if err != nil {
		return "", err
	}
	s, _ := text.(string)
	return strings.Join(strings.Fields(s), " "), nil
}

// show opens a sheet as the User does, by each of its Taps in turn, then its SheetButton.
// `shownIn` is the element whose text holds what `s` Sees: the sheet, or the page's
// main content.
func show(page playwright.Page, s story.State) (shownIn string, problems []string) {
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
	if s.SheetButton != "" {
		button := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: s.SheetButton, Exact: playwright.Bool(true)}).First()
		sheet, err := button.GetAttribute("commandfor", playwright.LocatorGetAttributeOptions{Timeout: patience})
		if err != nil || sheet == "" {
			return "", []string{fmt.Sprintf("no button %q opens a sheet", s.SheetButton)}
		}
		shownIn = "dialog#" + sheet
		if err := button.Click(playwright.LocatorClickOptions{Timeout: patience}); err != nil {
			return "", []string{fmt.Sprintf("press %q: %v", s.SheetButton, err)}
		}
		if err := page.Locator(shownIn + "[open]").WaitFor(playwright.LocatorWaitForOptions{Timeout: patience}); err != nil {
			return "", []string{fmt.Sprintf("the sheet %q opens didn't open", s.SheetButton)}
		}
	}
	return shownIn, nil
}

// screenshot is of all the page when `whole`, shot in a window as tall as the page, so
// what is fixed to the window's bottom, as the phone's tabs are, is at the page's; else
// it is the window, which is all an open sheet is drawn over. A page taller than tallest
// is cut there, a `problem`.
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
	if err := devserver.Settle(page); err != nil {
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

// pathAndQuery is as the states table writes it.
func pathAndQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.RequestURI()
}

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// slug is "today" for Today's.
func slug(path string) string {
	s := strings.Trim(notWord.ReplaceAllString(strings.ToLower(path), "-"), "-")
	if s == "" {
		return "today"
	}
	return s
}
