package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/scripts/stage"
)

// shot is one picture of the landing page, taken of each Language's User at each width.
type shot struct {
	name string
	// path is a page's, or the start of one the story's states table completes.
	path string
	// friday is whether its User has Friday's Meal Out and its Plan Proposal, and
	// approved whether they have approved it.
	friday, approved bool
	// tap is pressed first, where the width shows it.
	tap string
	// crop is none for the window as it opens.
	crop *crop
	// The words the landing page says of the picture, in the order the picture shows
	// them: at both widths, and those only the desktop's has room for.
	words, desktopWords map[domain.Language][]string
	// never are words the picture must not show.
	never map[domain.Language][]string
}

// crop is as wide as `sides`, from the top of `from` to the bottom of `to`, each the
// first its selector finds, with `margin` pixels around.
type crop struct {
	sides, from, to string
	margin          float64
}

// The landing page's words are the prototype's (#690) until the page is built.
var shots = []shot{
	{
		name: "today", path: "/",
		words: map[domain.Language][]string{
			domain.English: {"Now · lunch", "12:30 pm", "Red lentil soup"},
			domain.Italian: {"Ora · pranzo", "12:30", "Pasta e ceci"},
		},
	},
	{
		name: "assumed", path: "/",
		crop: &crop{sides: "#today-plan .rows", from: "#today-plan .row", to: "#today-plan .row:nth-child(3)", margin: 12},
		words: map[domain.Language][]string{
			domain.English: {"7:30 am", "Porridge with apple", "assumed"},
			domain.Italian: {"07:30", "Porridge con mela", "presunto"},
		},
	},
	{
		name: "plan", path: "/plan",
		crop: &crop{sides: ".plan-grid-box", from: "#plan-grid thead", to: "#plan-grid tbody"},
		words: map[domain.Language][]string{
			domain.English: {"Wed", "Fri", "Lunch", "Red lentil soup", "Red lentil soup", "Dinner", "Salmon with potatoes and peas", "Turkey chilli"},
			domain.Italian: {"Mer", "Ven", "Pranzo", "Pasta e ceci", "Pasta e ceci", "Cena", "Pollo con riso e zucchine", "Zuppa di lenticchie rosse"},
		},
		desktopWords: map[domain.Language][]string{
			domain.English: {"Lunch", "Red lentil soup", "Red lentil soup", "Salmon with potatoes and peas", "Snack"},
			domain.Italian: {"Pranzo", "Pasta e ceci", "Pasta e ceci", "Pollo con riso e zucchine", "Spuntino"},
		},
	},
	{
		name: "change", path: "/plan/cycles/", friday: true,
		tap:  ".grid-more button:last-child",
		crop: &crop{sides: "#plan-proposal", from: "#plan-proposal", to: "#plan-grid tbody"},
		words: map[domain.Language][]string{
			domain.English: {"Approve", "Reject…", "Thu", "Fri", "Sat", "Lunch", "Lasagne", "Dinner", "Meal Out", "Turkey chilli"},
			domain.Italian: {"Approva", "Rifiuta…", "Gio", "Ven", "Sab", "Pranzo", "Lasagne", "Cena", "Pasto Fuori", "Zuppa di lenticchie rosse"},
		},
	},
	{
		// It stops at the draft the model asks to check: the answer counts "soft ones",
		// which means nothing outside the app (#741).
		name: "run", path: "/runs/", friday: true,
		crop: &crop{sides: ".conversation", from: ".conversation-heads", to: ".conversation-lines > .say-model:has(> .say-block > .say-line)", margin: 8},
		words: map[domain.Language][]string{
			domain.English: {"Lasagne from the freezer goes to Thursday's lunch.", "Turkey chilli goes to Saturday's dinner", "Check this draft Plan"},
			domain.Italian: {"Lasagne dal congelatore va al pranzo di giovedì.", "Zuppa di lenticchie rosse va alla cena di sabato", "Controlla questa bozza di Piano"},
		},
		never: map[domain.Language][]string{
			domain.English: {"Plan Proposal", "soft ones"},
			domain.Italian: {"Proposta di Piano", "regole flessibili"},
		},
	},
	{
		name: "day", path: "/", friday: true, approved: true,
		crop: &crop{sides: "#today-plan .strip", from: "#today-plan .strip", to: "#today-plan .rows", margin: 12},
		words: map[domain.Language][]string{
			domain.English: {"7:30 pm", "Salmon with potatoes and peas", "start at 6:55 pm", "Out of the freezer tonight", "Lasagne, for lunch tomorrow"},
			domain.Italian: {"19:30", "Pollo con riso e zucchine", "inizia alle 18:55", "Dal congelatore stasera", "Lasagne, per pranzo di domani"},
		},
	},
}

type width struct {
	name   string
	window playwright.Size
}

var (
	desktop = width{"desktop", playwright.Size{Width: 1280, Height: 800}}
	// Not a phone's 844: Today's next row would show as a sliver over the tabs.
	phone = width{"phone", playwright.Size{Width: 390, Height: 820}}
)

// cropWindowHeight fits any page a crop is of, so nothing fixed to the window's bottom
// lies over it.
const cropWindowHeight = 3000

const readmeStill = "readme-today"

// take is the pictures by file name, and why any isn't what the page's words say.
func take(browser playwright.Browser, base string) (map[string][]byte, error) {
	pictures := map[string][]byte{}
	var missed []error
	for _, users := range []struct{ regular, friday story.CastMember }{
		{story.Regular, story.FridayOut},
		{story.Italian, story.FridayOutItalian},
	} {
		approved := false
		for _, s := range shots {
			user := users.regular
			if s.friday {
				user = users.friday
			}
			if s.approved && !approved {
				if err := approve(browser, base, user); err != nil {
					return pictures, errors.Join(append(missed, err)...)
				}
				approved = true
			}
			for _, w := range []width{desktop, phone} {
				name := fmt.Sprintf("%s-%s-%s.webp", s.name, user.Language, w.name)
				picture, err := s.take(browser, base, user, w)
				if err != nil {
					missed = append(missed, fmt.Errorf("%s: %w", name, err))
				}
				if picture != nil {
					pictures[name] = picture
				}
			}
		}
	}
	today := func(w width) []byte {
		return pictures[fmt.Sprintf("today-%s-%s.webp", domain.English, w.name)]
	}
	still, err := sideBySide(browser, today(desktop), today(phone))
	if err != nil {
		missed = append(missed, fmt.Errorf("%s: %w", readmeStill, err))
	} else {
		pictures[readmeStill] = still
	}
	return pictures, errors.Join(missed...)
}

// take returns a picture that misses its words too, with the error naming them.
func (s shot) take(browser playwright.Browser, base string, user story.CastMember, w width) ([]byte, error) {
	window := w.window
	if s.crop != nil {
		window.Height = cropWindowHeight
	}
	page, leave, err := open(browser, base, user, s.pathFor(user), playwright.BrowserNewContextOptions{
		Viewport: &window, DeviceScaleFactor: playwright.Float(2), ReducedMotion: playwright.ReducedMotionReduce,
	})
	if err != nil {
		return nil, err
	}
	defer leave()
	if err := stage.Settle(page); err != nil {
		return nil, err
	}
	if s.tap != "" {
		if err := tapToTheEnd(page.Locator(s.tap)); err != nil {
			return nil, err
		}
	}
	if err := redraw(page); err != nil {
		return nil, err
	}
	clip := playwright.Rect{Width: float64(window.Width), Height: float64(window.Height)}
	if s.crop != nil {
		if clip, err = s.crop.on(page); err != nil {
			return nil, err
		}
	}
	shown, err := textIn(page, clip)
	if err != nil {
		return nil, err
	}
	problems := []error{missing(shown, s.words[user.Language])}
	if w == desktop {
		problems = append(problems, missing(shown, s.desktopWords[user.Language]))
	}
	for _, word := range s.never[user.Language] {
		if strings.Contains(shown, word) {
			problems = append(problems, fmt.Errorf("shows %q", word))
		}
	}
	picture, err := page.Screenshot(playwright.PageScreenshotOptions{
		Clip: &clip, Type: playwright.ScreenshotTypeWebp, Quality: playwright.Int(85), Animations: playwright.ScreenshotAnimationsDisabled,
	})
	return picture, errors.Join(append(problems, err)...)
}

// pathFor finds the page of `user` in the story's states table, for the ids in its path.
func (s shot) pathFor(user story.CastMember) string {
	if !strings.HasSuffix(s.path, "/") || s.path == "/" {
		return s.path
	}
	for _, state := range story.States {
		if state.User.Email == user.Email && strings.HasPrefix(state.Path, s.path) {
			return state.Path
		}
	}
	return s.path
}

// open fails unless `path` answers as itself.
func open(browser playwright.Browser, base string, user story.CastMember, path string, options playwright.BrowserNewContextOptions) (playwright.Page, func(), error) {
	ctx, err := stage.SignIn(browser, base, user.Email, options)
	if err != nil {
		return nil, nil, err
	}
	leave := func() { _ = ctx.Close() }
	page, err := ctx.NewPage()
	if err != nil {
		leave()
		return nil, nil, err
	}
	resp, err := page.Goto(base + path)
	if err == nil && (!resp.Ok() || page.URL() != base+path) {
		err = fmt.Errorf("GET %s answered %d at %s", path, resp.Status(), page.URL())
	}
	if err != nil {
		leave()
		return nil, nil, err
	}
	return page, leave, nil
}

// approve approves the pending Plan Proposal of `user` as they would.
func approve(browser playwright.Browser, base string, user story.CastMember) error {
	page, leave, err := open(browser, base, user, shot{path: "/plan/cycles/"}.pathFor(user), playwright.BrowserNewContextOptions{})
	if err != nil {
		return err
	}
	defer leave()
	if err := page.Locator("#approve button").Click(); err != nil {
		return fmt.Errorf("approve the Plan Proposal of %s: %w", user.Email, err)
	}
	if err := page.Locator("#approve").WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateDetached}); err != nil {
		return fmt.Errorf("the Plan Proposal of %s is still there after Approve: %w", user.Email, err)
	}
	return nil
}

// tapToTheEnd taps `button`, if this width shows it, and waits for it to hide: the grid's
// "more days" does once the last day is in view.
func tapToTheEnd(button playwright.Locator) error {
	visible, err := button.IsVisible()
	if err != nil || !visible {
		return err
	}
	if err := button.Click(); err != nil {
		return err
	}
	return button.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateHidden, Timeout: playwright.Float(5000)})
}

// redraw draws the page again from nothing. After a scroll Chromium at times leaves the
// Plan's sticky column a pixel off the rows beside it, so two runs' pictures differ.
func redraw(page playwright.Page) error {
	_, err := page.Evaluate(`async () => {
		const drawn = () => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
		document.body.style.visibility = "hidden";
		await drawn();
		document.body.style.visibility = "";
		await drawn();
	}`)
	return err
}

func (c crop) on(page playwright.Page) (playwright.Rect, error) {
	var boxes [3]*playwright.Rect
	for i, selector := range []string{c.sides, c.from, c.to} {
		box, err := page.Locator(selector).First().BoundingBox(playwright.LocatorBoundingBoxOptions{Timeout: playwright.Float(5000)})
		if err != nil {
			return playwright.Rect{}, fmt.Errorf("no %s to crop to: %w", selector, err)
		}
		if box == nil {
			return playwright.Rect{}, fmt.Errorf("%s, to crop to, isn't shown", selector)
		}
		boxes[i] = box
	}
	sides, from, to := boxes[0], boxes[1], boxes[2]
	return playwright.Rect{
		X: sides.X - c.margin, Y: from.Y - c.margin,
		Width: sides.Width + 2*c.margin, Height: to.Y + to.Height - from.Y + 2*c.margin,
	}, nil
}

// textIn is the text whole inside `clip` with nothing over it, as written, not as
// rendered: an uppercased label isn't.
func textIn(page playwright.Page, clip playwright.Rect) (string, error) {
	text, err := page.Evaluate(`clip => {
		const nodes = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
		const range = document.createRange();
		let text = "";
		while (nodes.nextNode()) {
			const node = nodes.currentNode;
			range.selectNodeContents(node);
			const lines = [...range.getClientRects()].filter(r => r.width > 0);
			const seen = lines.length > 0 && lines.every(r => {
				if (r.left < clip.x || r.top < clip.y || r.right > clip.x + clip.width || r.bottom > clip.y + clip.height) return false;
				for (const e of document.elementsFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2)) {
					if (e === node.parentElement) return true;
					if (getComputedStyle(e).backgroundColor !== "rgba(0, 0, 0, 0)") return false;
				}
				return false;
			});
			if (seen) text += node.data + " ";
		}
		return text;
	}`, map[string]any{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height})
	if err != nil {
		return "", err
	}
	s, _ := text.(string)
	return strings.Join(strings.Fields(s), " "), nil
}

// missing names the first of `words` that `shown` doesn't have after the ones before it.
func missing(shown string, words []string) error {
	rest := shown
	for i, word := range words {
		_, after, ok := strings.Cut(rest, word)
		if !ok {
			if i == 0 {
				return fmt.Errorf("doesn't show %q in: %s", word, shown)
			}
			return fmt.Errorf("doesn't show %q after %q in: %s", word, words[i-1], shown)
		}
		rest = after
	}
	return nil
}

// sideBySide is the two windows of Today at one height, on no background: GitHub shows it
// on light and dark.
func sideBySide(browser playwright.Browser, desktopPicture, phonePicture []byte) ([]byte, error) {
	if desktopPicture == nil || phonePicture == nil {
		return nil, errors.New("there is no picture of Today to make it from")
	}
	page, err := browser.NewPage()
	if err != nil {
		return nil, err
	}
	defer func() { _ = page.Close() }()
	img := func(picture []byte) string {
		return `<img height="800" src="data:image/webp;base64,` + base64.StdEncoding.EncodeToString(picture) + `">`
	}
	if err := page.SetViewportSize(1800, 900); err != nil {
		return nil, err
	}
	if err := page.SetContent(`<style>body { margin: 0 } div { display: inline-flex; gap: 32px } img { outline: 1px solid #111; outline-offset: -1px }</style><div>` +
		img(desktopPicture) + img(phonePicture) + `</div>`); err != nil {
		return nil, err
	}
	return page.Locator("div").Screenshot(playwright.LocatorScreenshotOptions{
		Type: playwright.ScreenshotTypeWebp, Quality: playwright.Int(85), OmitBackground: playwright.Bool(true),
	})
}
