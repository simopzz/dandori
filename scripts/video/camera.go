package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/scripts/devserver"
)

// width is one of the video's two: the app's window under a band for the captions.
type width struct {
	name       string
	window     playwright.Size
	bandHeight int
	pixelRatio float64
	// addr is its own server's, as recording changes the kitchen. Neither is mise run
	// dev's, so that server can stay up.
	addr string
}

var widths = []width{
	{"desktop", playwright.Size{Width: 1280, Height: 800}, 160, 1.5, "127.0.0.1:8097"},
	{"phone", playwright.Size{Width: 390, Height: 740}, 140, 2, "127.0.0.1:8087"},
}

// machineClock times the filming; the server's own clock stands still.
var machineClock = clock.Real(time.UTC)

const (
	framesPerSecond = 30
	scrollDuration  = 800 * time.Millisecond
	// tapCircleDuration is how long before a tap its circle shows.
	tapCircleDuration = 700 * time.Millisecond
	// changeTimeout is how long an element or a Plan Proposal has to come, wordsTimeout
	// how long an open page has to show its words.
	changeTimeout = 20 * time.Second
	wordsTimeout  = 5 * time.Second
)

type frame struct {
	file   string
	length time.Duration
}

// camera films the app's page on the stage, a page of our own that adds the caption and
// the tap circle. Its steps do nothing after its first error.
type camera struct {
	base      string
	width     width
	appPage   playwright.Page
	stagePage playwright.Page
	framesDir string
	frames    []frame
	err       error
}

func newCamera(browser playwright.Browser, base string, w width, framesDir string) (*camera, error) {
	appContext, err := devserver.SignIn(browser, base, story.Regular.Email, playwright.BrowserNewContextOptions{
		Viewport: &w.window, DeviceScaleFactor: &w.pixelRatio,
	})
	if err != nil {
		return nil, err
	}
	// The dev panel lies over buttons at phone width, so it goes as soon as a page
	// brings it.
	if err := appContext.AddInitScript(playwright.Script{Content: playwright.String(`
		new MutationObserver(() => document.getElementById("dev-panel")?.remove()).observe(document, { childList: true, subtree: true });
	`)}); err != nil {
		return nil, err
	}
	c := &camera{base: base, width: w, framesDir: framesDir}
	if c.appPage, err = appContext.NewPage(); err != nil {
		return nil, err
	}
	c.appPage.SetDefaultTimeout(float64(changeTimeout.Milliseconds()))
	c.stagePage, err = browser.NewPage(playwright.BrowserNewPageOptions{
		Viewport:          &playwright.Size{Width: w.window.Width, Height: w.window.Height + w.bandHeight},
		DeviceScaleFactor: &w.pixelRatio,
	})
	if err != nil {
		return nil, err
	}
	// The stage's fonts and tokens are the app's, which only its own origin may load.
	return c, devserver.Open(c.stagePage, base, "/static/app.css")
}

func (c *camera) doUnlessFailed(step func() error) {
	if c.err == nil {
		c.err = step()
	}
}

func (c *camera) shoot(s shot) error {
	if s.offCameraSteps != nil {
		s.offCameraSteps(c)
	}
	if s.at != "" {
		c.moveClock(s.at)
	}
	before := c.filmedLength()
	if s.film == nil {
		c.doUnlessFailed(func() error { return c.stagePage.SetContent(closingCardHTML(s.caption)) })
		c.doUnlessFailed(func() error { return c.filmStage(s.length) })
		return c.err
	}
	c.doUnlessFailed(func() error {
		label, err := c.timeLabel(s)
		if err != nil {
			return err
		}
		return c.stagePage.SetContent(captionedStageHTML(c.width, label, s.caption))
	})
	s.film(c)
	c.doUnlessFailed(func() error {
		if got := c.filmedLength() - before; got.Round(time.Millisecond) != s.length {
			return fmt.Errorf("it lasts %v, not %v", got, s.length)
		}
		return nil
	})
	return c.err
}

func (c *camera) filmedLength() time.Duration {
	var d time.Duration
	for _, f := range c.frames {
		d += f.length
	}
	return d
}

// timeLabel reads the server's clock, so the label can't say another time than the page.
func (c *camera) timeLabel(s shot) (string, error) {
	if s.timeLabel != "" {
		return s.timeLabel, nil
	}
	now, err := devserver.Clock(c.stagePage.Context().Browser(), c.base)
	if err != nil {
		return "", err
	}
	at, err := time.Parse(devserver.ClockFormat, now)
	return at.Format("Mon, 3:04 pm"), err
}

func (c *camera) moveClock(at string) {
	c.doUnlessFailed(func() error { return devserver.SetClock(c.appPage.Context(), c.base, at) })
}

func (c *camera) open(path string) {
	c.doUnlessFailed(func() error { return devserver.Open(c.appPage, c.base, path) })
}

// click waits for a sheet to stop sliding in: Playwright scrolls to what is off
// the screen.
func (c *camera) click(selector string) {
	c.doUnlessFailed(func() error {
		if err := devserver.Settle(c.appPage); err != nil {
			return err
		}
		return c.appPage.Locator(selector).First().Click()
	})
}

func (c *camera) waitUntilGone(selector string) {
	c.doUnlessFailed(func() error {
		return c.appPage.Locator(selector).WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateDetached})
	})
}

// reloadUntilPlanProposal reloads the Cycle's page: the Run's end may come between two of
// its updates.
func (c *camera) reloadUntilPlanProposal() {
	c.doUnlessFailed(func() error {
		if err := c.appPage.Locator("#plan-grid").WaitFor(); err != nil {
			return err
		}
		for end := machineClock.Now().Add(changeTimeout); machineClock.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if n, err := c.appPage.Locator(approveButton).Count(); n > 0 || err != nil {
				return err
			}
			if _, err := c.appPage.Reload(); err != nil {
				return err
			}
		}
		return fmt.Errorf("no Plan Proposal at %s", c.appPage.URL())
	})
}

// hold films the page still, once it shows `words`.
func (c *camera) hold(length time.Duration, words ...string) {
	c.doUnlessFailed(func() error {
		if err := c.waitForWords(words); err != nil {
			return err
		}
		return c.filmPage(length)
	})
}

// tap films the page still, then with a circle on the button it then presses.
func (c *camera) tap(selector string, length time.Duration, words ...string) {
	c.hold(length-tapCircleDuration, words...)
	c.doUnlessFailed(func() error {
		button := c.appPage.Locator(selector).First()
		box, err := button.BoundingBox()
		if err != nil {
			return err
		}
		if _, err := c.stagePage.Evaluate(`([x, y]) => {
			const circle = document.getElementById("tap");
			circle.style.left = x + "px";
			circle.style.top = y + "px";
			circle.hidden = false;
		}`, []float64{box.X + box.Width/2, box.Y + box.Height/2}); err != nil {
			return err
		}
		if err := c.filmPage(tapCircleDuration); err != nil {
			return err
		}
		if _, err := c.stagePage.Evaluate(`() => { document.getElementById("tap").hidden = true }`); err != nil {
			return err
		}
		if err := button.Click(); err != nil {
			return err
		}
		// Else what comes under the pointer looks hovered.
		return c.appPage.Mouse().Move(0, 0)
	})
}

// scrollTo films the page scrolling until the element's top is at `topFraction`, a part
// of the window's from its top.
func (c *camera) scrollTo(selector string, topFraction float64) {
	c.doUnlessFailed(func() error {
		distance, err := c.appPage.Locator(selector).First().Evaluate(`(e, topFraction) => {
			const end = document.documentElement.scrollHeight - innerHeight;
			return Math.min(e.getBoundingClientRect().top - innerHeight * topFraction, end - scrollY);
		}`, topFraction)
		if err != nil {
			return err
		}
		const steps = int(scrollDuration * framesPerSecond / time.Second)
		for i := range steps {
			if _, err := c.appPage.Evaluate(`([distance, done]) => {
				window.scrollStart ??= scrollY;
				scrollTo({ top: window.scrollStart + distance * done * done * (3 - 2 * done), behavior: "instant" });
			}`, []any{distance, float64(i+1) / float64(steps)}); err != nil {
				return err
			}
			if err := c.filmPage(scrollDuration / time.Duration(steps)); err != nil {
				return err
			}
		}
		return nil
	})
}

// filmUntilShown films the page as it changes, `anchor` at its top, from `leadIn` before
// it shows `words` until `tail` after.
func (c *camera) filmUntilShown(anchor string, leadIn, tail time.Duration, words ...string) {
	c.doUnlessFailed(func() error {
		type moment struct {
			at      time.Time
			picture []byte
		}
		if err := c.appPage.Locator(anchor).WaitFor(); err != nil {
			return err
		}
		if err := devserver.Settle(c.appPage); err != nil {
			return err
		}
		var moments []moment
		var shownAt time.Time
		for start := machineClock.Now(); shownAt.IsZero() || machineClock.Now().Sub(shownAt) < tail; {
			if _, err := c.appPage.Locator(anchor).Evaluate(`(e) => {
				// The phone's top bar and tabs lie over 72px at each end.
				if (e.parentElement.getBoundingClientRect().bottom > innerHeight - 72)
					scrollBy({ top: e.getBoundingClientRect().top - 72, behavior: "instant" });
			}`, nil); err != nil {
				return err
			}
			if shownAt.IsZero() {
				missing := c.missingWords(words)
				if missing == nil {
					shownAt = machineClock.Now()
				} else if machineClock.Now().Sub(start) > changeTimeout {
					return missing
				}
			}
			at := machineClock.Now()
			picture, err := c.appPage.Screenshot()
			if err != nil {
				return err
			}
			moments = append(moments, moment{at, picture})
		}
		// The last frame must still show them: a Run that has ended says it took 0 s.
		if err := c.missingWords(words); err != nil {
			return err
		}
		from, to := shownAt.Add(-leadIn), shownAt.Add(tail)
		if moments[0].at.After(from) {
			return fmt.Errorf("it shows its words %v after it opens, before the %v to film first", shownAt.Sub(moments[0].at), leadIn)
		}
		for i, m := range moments {
			end := to
			if i+1 < len(moments) && moments[i+1].at.Before(to) {
				end = moments[i+1].at
			}
			start := m.at
			if start.Before(from) {
				start = from
			}
			if end.After(start) {
				if err := c.filmPicture(m.picture, end.Sub(start)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (c *camera) waitForWords(words []string) error {
	for end := machineClock.Now().Add(wordsTimeout); ; time.Sleep(50 * time.Millisecond) {
		if err := devserver.Settle(c.appPage); err != nil {
			return err
		}
		missing := c.missingWords(words)
		if missing == nil { // what has just come may still be fading in
			return devserver.Settle(c.appPage)
		}
		if machineClock.Now().After(end) {
			return missing
		}
	}
}

func (c *camera) missingWords(words []string) error {
	window := playwright.Rect{Width: float64(c.width.window.Width), Height: float64(c.width.window.Height)}
	shown, err := devserver.TextIn(c.appPage, window, false)
	return errors.Join(err, devserver.MissingWords(shown, words))
}

func (c *camera) filmPage(length time.Duration) error {
	picture, err := c.appPage.Screenshot()
	if err != nil {
		return err
	}
	return c.filmPicture(picture, length)
}

func (c *camera) filmPicture(picture []byte, length time.Duration) error {
	if _, err := c.stagePage.Evaluate(`async (src) => {
		const app = document.getElementById("app");
		app.src = src;
		await app.decode();
	}`, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(picture)); err != nil {
		return err
	}
	return c.filmStage(length)
}

func (c *camera) filmStage(length time.Duration) error {
	if _, err := c.stagePage.Evaluate(`() => document.fonts.ready`); err != nil {
		return err
	}
	file := filepath.Join(c.framesDir, fmt.Sprintf("%04d.png", len(c.frames)))
	if _, err := c.stagePage.Screenshot(playwright.PageScreenshotOptions{Path: &file}); err != nil {
		return err
	}
	c.frames = append(c.frames, frame{file, length})
	return nil
}

// The app's own Hanken Grotesk is font-display optional, so a stage could miss it.
const stageStyle = `<link rel="stylesheet" href="/static/app.css"><style>
	@font-face { font-family: Caption; font-weight: 100 900; font-display: block; src: url(/static/fonts/hanken-grotesk-latin.woff2) }
	body { margin: 0; min-height: 0; background: var(--color-fill); color: var(--color-on-fill); font-family: Caption }
	#band { box-sizing: border-box; display: flex; align-items: center }
	#band > p { margin: 0 }
	#time { color: var(--color-next); font-weight: 800; white-space: nowrap; flex: none }
	#caption { font-weight: 700; line-height: 1.2; text-wrap: balance }
	.desktop { padding: 0 48px; gap: 48px }
	.desktop > #time { width: 410px; font-size: 60px }
	.desktop > #caption { font-size: 40px }
	.phone { padding: 20px 16px 0; flex-direction: column; align-items: start !important; gap: 4px }
	.phone > #time { font-size: 32px; line-height: 1.1 }
	.phone > #caption { font-size: 23px }
	#screen { position: relative }
	#app { display: block; width: 100% }
	#tap { position: absolute; width: 48px; height: 48px; margin: -24px; border-radius: 50%; background: var(--color-next); opacity: 0.6 }
</style>`

func captionedStageHTML(w width, timeLabel, caption string) string {
	return stageStyle + fmt.Sprintf(`<div id="band" class="%s" style="height: %dpx"><p id="time">%s</p><p id="caption">%s</p></div>
		<div id="screen"><img id="app"><div id="tap" hidden></div></div>`, w.name, w.bandHeight, html.EscapeString(timeLabel), html.EscapeString(caption))
}

func closingCardHTML(caption string) string {
	return stageStyle + fmt.Sprintf(`<div style="height: 100vh; box-sizing: border-box; padding: 8vw; display: flex; flex-direction: column; justify-content: center; gap: 24px">
		<p style="margin: 0; font-size: 14vw; line-height: 1; font-weight: 800">Dandori</p>
		<p style="margin: 0; font-size: max(24px, 3.6vw); font-weight: 700; text-wrap: balance">%s</p></div>`, html.EscapeString(caption))
}

// encodeMP4 gives ffmpeg each frame as many times as it lasts: its list of files with
// durations gets the last one's wrong.
func encodeMP4(frames []frame, mp4 string) error {
	cmd := exec.Command("ffmpeg", "-v", "error",
		"-f", "image2pipe", "-c:v", "png", "-framerate", strconv.Itoa(framesPerSecond), "-i", "-",
		"-vf", "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p",
		"-c:v", "libx264", "-crf", "20", "-preset", "slow",
		"-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-movflags", "+faststart", mp4)
	var problems bytes.Buffer
	cmd.Stderr = &problems
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := errors.Join(writeFrames(in, frames), in.Close(), cmd.Wait()); err != nil {
		return fmt.Errorf("ffmpeg: %w\n%s", err, problems.String())
	}
	return nil
}

func writeFrames(w io.Writer, frames []frame) error {
	var end time.Duration
	written := 0
	for _, f := range frames {
		picture, err := os.ReadFile(f.file)
		if err != nil {
			return err
		}
		end += f.length
		// Rounded from the start, so that no rounding adds up.
		for ; written < int(math.Round(end.Seconds()*framesPerSecond)); written++ {
			if _, err := w.Write(picture); err != nil {
				return err
			}
		}
	}
	return nil
}
