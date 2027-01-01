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
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/scripts/devserver"
)

// stagesPerWidth is how many pages draw a video's frames at once.
const stagesPerWidth = 4

type frame struct {
	file   string
	length time.Duration
}

// stage is a page of our own that shows the app's pictures with the caption, the pointer
// and the close-ups.
type stage struct {
	page    playwright.Page
	picture []byte
}

func newStage(browser playwright.Browser, base string, w width) (*stage, error) {
	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		Viewport:          &playwright.Size{Width: w.window.Width, Height: w.window.Height + w.bandHeight},
		DeviceScaleFactor: &w.pixelRatio,
	})
	if err != nil {
		return nil, err
	}
	// Its fonts and tokens are the app's, which only the app's own origin may load.
	if err := devserver.Open(page, base, "/static/app.css"); err != nil {
		return nil, err
	}
	return &stage{page: page}, page.SetContent(stageHTML(w))
}

// drawFrames draws the scenes, then the closing card, as pictures in `dir`.
func drawFrames(browser playwright.Browser, base string, w width, scenes []sceneFrame, dir string) ([]frame, error) {
	frames := make([]frame, len(scenes)+1)
	for i := range frames {
		frames[i].file = filepath.Join(dir, fmt.Sprintf("%04d.png", i))
	}
	failed := make([]error, stagesPerWidth)
	var wg sync.WaitGroup
	for n := range stagesPerWidth {
		wg.Go(func() {
			s, err := newStage(browser, base, w)
			if err != nil {
				failed[n] = err
				return
			}
			for i := len(scenes) * n / stagesPerWidth; i < len(scenes)*(n+1)/stagesPerWidth; i++ {
				frames[i].length = scenes[i].length
				if err := s.draw(scenes[i].scene, frames[i].file); err != nil {
					failed[n] = err
					return
				}
			}
			if n == stagesPerWidth-1 {
				card := &frames[len(scenes)]
				card.length = closingCardDuration
				failed[n] = errors.Join(s.page.SetContent(closingCardHTML()), s.screenshot(card.file))
			}
		})
	}
	wg.Wait()
	return frames, errors.Join(failed...)
}

func (s *stage) draw(sc scene, file string) error {
	// Most scenes keep the picture of the one before.
	picture := ""
	if !bytes.Equal(s.picture, sc.picture) {
		s.picture = sc.picture
		picture = "data:image/png;base64," + base64.StdEncoding.EncodeToString(sc.picture)
	}
	if _, err := s.page.Evaluate(`async ({ time, caption, picture, left, top, scale, x, y, shown, pressed }) => {
		document.getElementById("time").textContent = time;
		document.getElementById("caption").textContent = caption;
		const app = document.getElementById("app");
		if (picture) {
			app.src = picture;
			await app.decode();
		}
		app.style.transform = "scale(" + scale + ") translate(" + -left + "px, " + -top + "px)";
		const pointer = document.getElementById("pointer");
		pointer.style.translate = (x - left) * scale + "px " + (y - top) * scale + "px";
		pointer.style.opacity = shown;
		pointer.style.setProperty("--pressed", pressed);
	}`, map[string]any{
		"time": sc.timeLabel, "caption": sc.caption, "picture": picture,
		"left": sc.view.x, "top": sc.view.y, "scale": sc.view.scale,
		"x": sc.pointer.x, "y": sc.pointer.y, "shown": sc.pointerShown, "pressed": sc.pressed,
	}); err != nil {
		return err
	}
	return s.screenshot(file)
}

func (s *stage) screenshot(file string) error {
	if _, err := s.page.Evaluate(`() => document.fonts.ready`); err != nil {
		return err
	}
	_, err := s.page.Screenshot(playwright.PageScreenshotOptions{Path: &file})
	return err
}

// The app's own Hanken Grotesk is font-display optional, so a stage could miss it.
const stageStyle = `<link rel="stylesheet" href="/static/app.css"><style>
	@font-face { font-family: Caption; font-weight: 100 900; font-display: block; src: url(/static/fonts/hanken-grotesk-latin.woff2) }
	body { margin: 0; min-height: 0; background: var(--color-fill); color: var(--color-on-fill); font-family: Caption }
	#band { box-sizing: border-box; display: flex; align-items: center }
	#band > p { margin: 0 }
	#time { color: var(--color-next); font-weight: 800; white-space: nowrap; flex: none }
	#caption { font-weight: 700; line-height: 1.2; text-wrap: balance }
	.desktop > #band { padding: 0 38px; gap: 38px }
	.desktop > #band > #time { width: 328px; font-size: 48px }
	.desktop > #band > #caption { font-size: 32px }
	.phone > #band { padding: 20px 16px 0; flex-direction: column; align-items: start; gap: 4px }
	.phone > #band > #time { font-size: 32px; line-height: 1.1 }
	.phone > #band > #caption { font-size: 23px }
	#screen { position: relative; overflow: hidden }
	#app { display: block; width: 100%; transform-origin: 0 0 }
	#pointer { --pressed: 0; position: absolute; left: 0; top: 0 }
	#pointer > * { position: absolute }
	#pointer > .ring { width: 72px; height: 72px; margin: -36px; border-radius: 50%; border: 5px solid var(--color-next); box-sizing: border-box; scale: calc(0.3 + 0.7 * var(--pressed)); opacity: calc(4 * var(--pressed) * (1 - var(--pressed))) }
	.desktop #pointer > .finger, .phone #pointer > .arrow { display: none }
	#pointer > .arrow { width: 34px; left: -3px; top: -2px; transform-origin: 0 0; scale: calc(1 - 0.6 * var(--pressed) * (1 - var(--pressed))) }
	#pointer > .finger { width: 44px; height: 44px; margin: -22px; border-radius: 50%; background: var(--color-next); opacity: 0.6; scale: calc(1 - var(--pressed) * (1 - var(--pressed))) }
</style>`

func stageHTML(w width) string {
	return stageStyle + fmt.Sprintf(`<div class="%s"><div id="band" style="height: %dpx"><p id="time"></p><p id="caption"></p></div>
		<div id="screen" style="height: %dpx"><img id="app"><div id="pointer"><div class="ring"></div><div class="finger"></div>
		<svg class="arrow" viewBox="0 0 24 32"><path d="M2 1v24l6-5.5 4.2 9.8 4.6-2-4.2-9.6H21z" fill="#000" stroke="#fff" stroke-width="2" stroke-linejoin="round"/></svg></div></div></div>`,
		w.name, w.bandHeight, w.window.Height)
}

func closingCardHTML() string {
	return stageStyle + fmt.Sprintf(`<div style="height: 100vh; box-sizing: border-box; padding: 8vw; display: flex; flex-direction: column; justify-content: center; gap: 24px">
		<p style="margin: 0; font-size: 14vw; line-height: 1; font-weight: 800">Dandori</p>
		<p style="margin: 0; font-size: max(24px, 3.6vw); font-weight: 700; text-wrap: balance">%s</p></div>`, html.EscapeString(closingCaption))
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
