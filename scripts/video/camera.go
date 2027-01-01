package main

import (
	"errors"
	"fmt"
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
	// maxCloseUp is the most times larger a close-up shows the app.
	maxCloseUp float64
	// pointerIsFingertip hides the pointer but as it goes to press: it covers words.
	pointerIsFingertip bool
	// serverAddr is its own server's, as recording changes the kitchen. Neither is mise
	// run dev's, so that server can stay up.
	serverAddr string
}

var widths = []width{
	{"desktop", playwright.Size{Width: 1024, Height: 640}, 128, 1.875, 1.6, false, "127.0.0.1:8097"},
	{"phone", playwright.Size{Width: 390, Height: 740}, 140, 2, 1.3, true, "127.0.0.1:8087"},
}

// machineClock times the filming; the server's own clock stands still.
var machineClock = clock.Real(time.UTC)

const (
	framesPerSecond = 30
	glideDuration   = 700 * time.Millisecond
	zoomDuration    = 700 * time.Millisecond
	scrollDuration  = 800 * time.Millisecond
	pressDuration   = 300 * time.Millisecond
	// answerDuration is how long after a press the app's own movement is filmed: a sheet
	// slides in for 220 ms.
	answerDuration = 300 * time.Millisecond
	// answerSpeed slows that movement down, as a screenshot takes longer than a frame.
	answerSpeed = 0.1
	// changeTimeout is how long an element or a Plan Proposal has to come, wordsTimeout
	// how long an open page has to show its words.
	changeTimeout = 20 * time.Second
	wordsTimeout  = 5 * time.Second
	// barHeight is the most the phone's top bar and tabs cover at each end of the window.
	barHeight = 72
)

type point struct{ x, y float64 }

// view is the part of the app's window on the stage: its top left corner, and how many
// times larger it shows.
type view struct {
	point
	scale float64
}

// scene is what one frame shows: a picture of the app, and what the stage adds to it.
type scene struct {
	timeLabel, caption string
	picture            []byte
	view               view
	pointer            point
	// pointerOpacity goes from 0, unseen, to 1.
	pointerOpacity float64
	// pressProgress is how far through a press the pointer is, from 0 to 1.
	pressProgress float64
}

type sceneFrame struct {
	scene  scene
	length time.Duration
}

// camera films the app's page as scenes, for the stage to draw once the app is done: a
// Run goes on while the camera works. Its steps do nothing after its first error.
type camera struct {
	base    string
	width   width
	appPage playwright.Page
	appCDP  playwright.CDPSession
	scene   scene
	frames  []sceneFrame
	err     error
}

func newCamera(browser playwright.Browser, base string, w width) (*camera, error) {
	appContext, err := devserver.SignIn(browser, base, story.Regular.Email, playwright.BrowserNewContextOptions{
		// So that close-ups are sharp.
		Viewport: &w.window, DeviceScaleFactor: playwright.Float(w.pixelRatio * w.maxCloseUp),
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
	c := &camera{base: base, width: w, scene: scene{
		view: view{scale: 1}, pointer: point{float64(w.window.Width) * 0.6, float64(w.window.Height) * 0.8},
	}}
	if !w.pointerIsFingertip {
		c.scene.pointerOpacity = 1
	}
	if c.appPage, err = appContext.NewPage(); err != nil {
		return nil, err
	}
	c.appPage.SetDefaultTimeout(float64(changeTimeout.Milliseconds()))
	if c.appCDP, err = appContext.NewCDPSession(c.appPage); err != nil {
		return nil, err
	}
	_, err = c.appCDP.Send("Animation.enable", nil)
	return c, err
}

func (c *camera) doUnlessFailed(step func() error) {
	if c.err == nil {
		c.err = step()
	}
}

func (c *camera) shoot(s shot) error {
	if s.at != "" {
		c.moveClock(s.at)
	}
	c.doUnlessFailed(func() (err error) {
		c.scene.caption = s.caption
		c.scene.timeLabel, err = c.timeLabel(s)
		return err
	})
	s.film(c)
	return c.err
}

// timeLabel reads the server's clock, so the label can't say another time than the page.
func (c *camera) timeLabel(s shot) (string, error) {
	if s.timeLabel != "" {
		return s.timeLabel, nil
	}
	now, err := devserver.Clock(c.appPage.Context().Browser(), c.base)
	if err != nil {
		return "", err
	}
	at, err := time.Parse(devserver.ClockFormat, now)
	return at.Format("Mon, 3:04 pm"), err
}

func (c *camera) moveClock(at string) {
	c.doUnlessFailed(func() error { return devserver.SetClock(c.appPage.Context(), c.base, at) })
}

// open cuts to a page, shown whole.
func (c *camera) open(path string) {
	c.doUnlessFailed(func() error {
		c.scene.view = view{scale: 1}
		return devserver.Open(c.appPage, c.base, path)
	})
}

func (c *camera) clickOffCamera(selector string) {
	c.doUnlessFailed(func() error { return c.appPage.Locator(selector).First().Click() })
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

// hold films the page still, once the view shows `words`.
func (c *camera) hold(length time.Duration, words ...string) {
	c.doUnlessFailed(func() error {
		if err := c.waitForWords(words); err != nil {
			return err
		}
		return c.filmPage(length)
	})
}

// closeUpOn films the view closing in on an element, whole unless it is larger than
// the window.
func (c *camera) closeUpOn(selector string) {
	c.doUnlessFailed(func() error {
		box, err := c.boxOf(selector)
		if err != nil {
			return err
		}
		const margin = 16
		width, height := float64(c.width.window.Width), float64(c.width.window.Height)
		scale := max(1, min(c.width.maxCloseUp, width/(box.Width+2*margin), height/(box.Height+2*margin)))
		// In the middle, as near as the window's edges let it be.
		from := func(start, size, whole float64) float64 {
			shown := whole / scale
			return min(max(start-(shown-size)/2, 0), whole-shown)
		}
		return c.moveView(view{point{from(box.X, box.Width, width), from(box.Y, box.Height, height)}, scale})
	})
}

func (c *camera) pullBack() {
	c.doUnlessFailed(func() error { return c.moveView(view{scale: 1}) })
}

func (c *camera) moveView(to view) error {
	if err := c.picturePage(); err != nil {
		return err
	}
	from := c.scene.view
	c.animate(zoomDuration, func(done float64) {
		c.scene.view = view{between(from.point, to.point, done), from.scale + (to.scale-from.scale)*done}
	})
	return nil
}

// pointAt films the mouse pointing something out, which a fingertip would cover.
func (c *camera) pointAt(selector string) {
	if !c.width.pointerIsFingertip {
		// Its corner, as the arrow covers what is below and to the right of its tip.
		c.glideTo(selector, func(box *playwright.Rect) point {
			return point{box.X + box.Width - 6, box.Y + box.Height - 6}
		})
	}
}

// glideTo films the pointer going to an element, which must be on the screen.
func (c *camera) glideTo(selector string, aim func(box *playwright.Rect) point) {
	c.doUnlessFailed(func() error {
		if err := devserver.Settle(c.appPage); err != nil {
			return err
		}
		box, err := c.boxOf(selector)
		if err != nil {
			return err
		}
		if err := c.picturePage(); err != nil {
			return err
		}
		from, to := c.scene.pointer, aim(box)
		if to.x < 0 || to.y < 0 || to.x > float64(c.width.window.Width) || to.y > float64(c.width.window.Height) {
			return fmt.Errorf("%s is off the screen", selector)
		}
		c.animate(glideDuration, func(done float64) {
			c.scene.pointer = between(from, to, done)
			c.scene.pointerOpacity = max(c.scene.pointerOpacity, min(1, 3*done))
		})
		return c.appPage.Mouse().Move(to.x, to.y)
	})
}

// press films the pointer going to an element and pressing it, and the app's answer.
func (c *camera) press(selector string) {
	c.glideTo(selector, func(box *playwright.Rect) point {
		return point{box.X + min(box.Width/2, 90), box.Y + box.Height/2}
	})
	c.doUnlessFailed(func() error {
		if err := c.picturePage(); err != nil {
			return err
		}
		c.animate(pressDuration, func(done float64) { c.scene.pressProgress = done })
		c.scene.pressProgress = 0
		if c.width.pointerIsFingertip {
			c.scene.pointerOpacity = 0
		}
		if err := c.setAppSpeed(answerSpeed); err != nil {
			return err
		}
		if err := c.appPage.Mouse().Click(c.scene.pointer.x, c.scene.pointer.y); err != nil {
			return err
		}
		start := machineClock.Now()
		var moments []moment
		for machineClock.Now().Sub(start).Seconds()*answerSpeed < answerDuration.Seconds() {
			m, err := c.takeMoment()
			if err != nil {
				return err
			}
			moments = append(moments, m)
		}
		moments[0].at = start
		if err := c.setAppSpeed(1); err != nil {
			return err
		}
		realDuration := time.Duration(float64(answerDuration) / answerSpeed)
		c.filmMoments(moments, start, start.Add(realDuration), answerSpeed)
		return nil
	})
}

func (c *camera) setAppSpeed(speed float64) error {
	_, err := c.appCDP.Send("Animation.setPlaybackRate", map[string]any{"playbackRate": speed})
	return err
}

func (c *camera) boxOf(selector string) (*playwright.Rect, error) {
	box, err := c.appPage.Locator(selector).First().BoundingBox()
	if err == nil && box == nil {
		err = fmt.Errorf("%s isn't on the page", selector)
	}
	return box, err
}

// scrollTo films the page scrolling until the element's top is at `topFraction`, a part
// of the window's from its top.
func (c *camera) scrollTo(selector string, topFraction float64) {
	c.doUnlessFailed(func() error {
		fromTo, err := c.appPage.Locator(selector).First().Evaluate(`(e, topFraction) => {
			const end = document.documentElement.scrollHeight - innerHeight;
			const top = scrollY + e.getBoundingClientRect().top - innerHeight * topFraction;
			return [scrollY, Math.max(0, Math.min(top, end))];
		}`, topFraction)
		if err != nil {
			return err
		}
		c.animate(scrollDuration, func(done float64) {
			if err == nil {
				_, err = c.appPage.Evaluate(`([[from, to], done]) => scrollTo({ top: from + (to - from) * done, behavior: "instant" })`, []any{fromTo, done})
			}
			if err == nil {
				err = c.picturePage()
			}
		})
		return err
	})
}

// animate films each frame of `length` once `change` has changed the scene, `done` easing
// from 0 to 1.
func (c *camera) animate(length time.Duration, change func(done float64)) {
	steps := int(length * framesPerSecond / time.Second)
	for i := range steps {
		t := float64(i+1) / float64(steps)
		change(t * t * (3 - 2*t))
		c.filmScene(length / time.Duration(steps))
	}
}

func between(from, to point, done float64) point {
	return point{from.x + (to.x-from.x)*done, from.y + (to.y-from.y)*done}
}

type moment struct {
	at      time.Time
	picture []byte
}

func (c *camera) takeMoment() (moment, error) {
	at := machineClock.Now()
	picture, err := c.appPage.Screenshot()
	return moment{at, picture}, err
}

// filmMoments films what the page showed between two times, at `speed` times the
// real one.
func (c *camera) filmMoments(moments []moment, from, to time.Time, speed float64) {
	for i, m := range moments {
		start, end := m.at, to
		if i+1 < len(moments) && moments[i+1].at.Before(to) {
			end = moments[i+1].at
		}
		if start.Before(from) {
			start = from
		}
		if !end.After(start) {
			continue
		}
		c.scene.picture = m.picture
		c.filmScene(time.Duration(float64(end.Sub(start)) * speed))
	}
}

// filmUntilShown films the page as it changes, `anchor` at its top, from `leadIn` before
// it shows `words` until `tail` after.
func (c *camera) filmUntilShown(anchor string, leadIn, tail time.Duration, words ...string) {
	c.doUnlessFailed(func() error {
		if err := c.appPage.Locator(anchor).WaitFor(); err != nil {
			return err
		}
		if err := devserver.Settle(c.appPage); err != nil {
			return err
		}
		var moments []moment
		var shownAt time.Time
		for start := machineClock.Now(); shownAt.IsZero() || machineClock.Now().Sub(shownAt) < tail; {
			if _, err := c.appPage.Locator(anchor).Evaluate(`(e, barHeight) => {
				if (e.parentElement.getBoundingClientRect().bottom > innerHeight - barHeight)
					scrollBy({ top: e.getBoundingClientRect().top - barHeight, behavior: "instant" });
			}`, barHeight); err != nil {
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
			m, err := c.takeMoment()
			if err != nil {
				return err
			}
			moments = append(moments, m)
		}
		// The last frame must still show them: a Run that has ended says it took 0 s.
		if err := c.missingWords(words); err != nil {
			return err
		}
		from := shownAt.Add(-leadIn)
		if moments[0].at.After(from) {
			return fmt.Errorf("it shows its words %v after it opens, before the %v to film first", shownAt.Sub(moments[0].at), leadIn)
		}
		c.filmMoments(moments, from, shownAt.Add(tail), 1)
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
	v := c.scene.view
	shown, err := devserver.TextIn(c.appPage, playwright.Rect{
		X: v.x, Y: v.y,
		Width: float64(c.width.window.Width) / v.scale, Height: float64(c.width.window.Height) / v.scale,
	}, false)
	return errors.Join(err, devserver.MissingWords(shown, words))
}

func (c *camera) filmPage(length time.Duration) error {
	err := c.picturePage()
	c.filmScene(length)
	return err
}

// picturePage puts the page as it is now in the scene.
func (c *camera) picturePage() error {
	picture, err := c.appPage.Screenshot()
	c.scene.picture = picture
	return err
}

func (c *camera) filmScene(length time.Duration) {
	c.frames = append(c.frames, sceneFrame{c.scene, length})
}
