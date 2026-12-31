// Package devserver is what the commands that picture the seeded app share: the dev
// server playing the dev story, its clock, and a headless Chromium signed in as one of
// its cast.
package devserver

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/story"
)

// ClockFormat is how the dev panel, and so Clock, writes the server's time.
const ClockFormat = "Mon 2 Jan 2006, 15:04"

// Browser is a headless Chromium, until `stop`.
func Browser() (browser playwright.Browser, stop func(), err error) {
	pw, err := playwright.Run(&playwright.RunOptions{Verbose: false})
	if err != nil {
		return nil, nil, fmt.Errorf("start Playwright (mise run browsers installs it): %w", err)
	}
	browser, err = pw.Chromium.Launch()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("launch Chromium (mise run browsers installs it): %w", err), pw.Stop())
	}
	return browser, func() {
		_ = browser.Close()
		_ = pw.Stop()
	}, nil
}

// Clock is the time the dev server at `base` stands at, in ClockFormat.
func Clock(browser playwright.Browser, base string) (string, error) {
	page, err := browser.NewPage()
	if err != nil {
		return "", err
	}
	defer func() { _ = page.Close() }()
	if _, err := page.Goto(base + "/sign-in"); err != nil {
		return "", fmt.Errorf("open the dev server (start it with DANDORI_DEV_SEED=story mise run dev): %w", err)
	}
	now, err := page.Locator("#dev-panel .dev-panel-now").TextContent(playwright.LocatorTextContentOptions{Timeout: playwright.Float(5000)})
	if err != nil {
		return "", fmt.Errorf("read the dev panel's clock: is the server in dev mode? %w", err)
	}
	return strings.TrimSpace(now), nil
}

// SignIn doesn't follow the dev switch's redirect, so it leaves Today unopened: a visit
// moves its "Since you last looked". story.NoSession's email signs no one in.
func SignIn(browser playwright.Browser, base, email string, options playwright.BrowserNewContextOptions) (playwright.BrowserContext, error) {
	ctx, err := browser.NewContext(options)
	if err != nil || email == story.NoSession.Email {
		return ctx, err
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

// SetClock moves the server's clock to `at`, a local time as 2026-11-25T15:00, once the
// beat on the way is done.
func SetClock(ctx playwright.BrowserContext, base, at string) error {
	resp, err := ctx.Request().Post(base+"/_test/clock", playwright.APIRequestContextPostOptions{Form: map[string]any{"now": at}})
	if err != nil {
		return fmt.Errorf("move the clock to %s: %w", at, err)
	}
	if resp.Status() != http.StatusNoContent {
		return fmt.Errorf("move the clock to %s: the clock switch answered %d", at, resp.Status())
	}
	return nil
}

// Open fails unless `path` answers as itself.
func Open(page playwright.Page, base, path string) error {
	resp, err := page.Goto(base + path)
	if err == nil && (!resp.Ok() || page.URL() != base+path) {
		err = fmt.Errorf("GET %s answered %d at %s", path, resp.Status(), page.URL())
	}
	return err
}

// Settle takes the dev panel away and waits for fonts and for the animations that end: a
// Run going spins for ever.
func Settle(page playwright.Page) error {
	_, err := page.Evaluate(`async () => {
		document.getElementById("dev-panel")?.remove();
		await document.fonts.ready;
		await Promise.all(document.getAnimations()
			.filter(a => a.effect?.getComputedTiming().iterations !== Infinity)
			.map(a => a.finished.catch(() => {})));
	}`)
	return err
}
