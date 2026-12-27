package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/scripts/devserver"
)

// shot is one picture of the landing page, taken of each Language's User at each width.
type shot struct {
	name string
	// path is a page's, or the start of one the story's states table completes.
	path string
	// Friday's Meal Out is logged and its Plan Proposal pending, or approved.
	afterMealOut, afterApproval bool
	// tapSelector's button is tapped first, where the width shows it.
	tapSelector string
	// crop is none for the window as it opens.
	crop *crop
	// The words the landing page says of the picture, in the order the picture shows
	// them: at both widths, and those only the desktop's has room for.
	words, desktopWords map[domain.Language][]string
	forbiddenWords      map[domain.Language][]string
}

// crop's selectors each mean the first element they find. Its margin is in pixels.
type crop struct {
	widthOf, topOf, bottomOf string
	margin                   float64
}

// The words are copied from the landing page's prototype: once the page is built, its own
// Messages should be what is checked.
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
		crop: &crop{widthOf: "#today-plan .rows", topOf: "#today-plan .row", bottomOf: "#today-plan .row:nth-child(3)", margin: 12},
		words: map[domain.Language][]string{
			domain.English: {"7:30 am", "Porridge with apple", "assumed"},
			domain.Italian: {"07:30", "Porridge con mela", "presunto"},
		},
	},
	{
		name: "plan", path: "/plan",
		crop: &crop{widthOf: ".plan-grid-box", topOf: "#plan-grid thead", bottomOf: "#plan-grid tbody"},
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
		name: "change", path: cyclePage, afterMealOut: true,
		tapSelector: ".grid-more button:last-child",
		crop:        &crop{widthOf: "#plan-proposal", topOf: "#plan-proposal", bottomOf: "#plan-grid tbody"},
		words: map[domain.Language][]string{
			domain.English: {"Approve", "Reject…", "Thu", "Fri", "Sat", "Lunch", "Lasagne", "Red lentil soup", "Salmon with potatoes and peas", "Dinner", "Spinach and feta frittata", "Meal Out", "Turkey chilli"},
			domain.Italian: {"Approva", "Rifiuta…", "Gio", "Ven", "Sab", "Pranzo", "Lasagne", "Pasta e ceci", "Pollo con riso e zucchine", "Cena", "Salmone con patate e piselli", "Pasto Fuori", "Zuppa di lenticchie rosse"},
		},
	},
	{
		// It stops at the draft the model asks to check: the answer counts "soft ones",
		// which means nothing outside the app.
		name: "run", path: "/runs/", afterMealOut: true,
		crop: &crop{widthOf: ".conversation", topOf: ".conversation-heads", bottomOf: ".conversation-lines > .say-model:has(> .say-block > .say-line)", margin: 8},
		words: map[domain.Language][]string{
			domain.English: {"Lasagne from the freezer goes to Thursday's lunch.", "Turkey chilli goes to Saturday's dinner", "Check this draft Plan"},
			domain.Italian: {"Lasagne dal congelatore va al pranzo di giovedì.", "Zuppa di lenticchie rosse va alla cena di sabato", "Controlla questa bozza di Piano"},
		},
		forbiddenWords: map[domain.Language][]string{
			domain.English: {"Plan Proposal", "soft ones"},
			domain.Italian: {"Proposta di Piano", "regole flessibili"},
		},
	},
	{
		name: "day", path: "/", afterMealOut: true, afterApproval: true,
		crop: &crop{widthOf: "#today-plan .strip", topOf: "#today-plan .strip", bottomOf: "#today-plan .rows", margin: 12},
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

const cyclePage = "/plan/cycles/"

// takeAll is the landing page's pictures by file name, and the README's `still`, with why
// any isn't what the page's words say.
func takeAll(browser playwright.Browser, base string) (pictures map[string][]byte, still []byte, err error) {
	pictures = map[string][]byte{}
	var missed []error
	for _, users := range []struct{ regular, afterMealOut story.CastMember }{
		{story.Regular, story.FridayOut},
		{story.Italian, story.FridayOutItalian},
	} {
		approved := false
		for _, s := range shots {
			user := users.regular
			if s.afterMealOut {
				user = users.afterMealOut
			}
			if s.afterApproval && !approved {
				if err := approve(browser, base, user); err != nil {
					return pictures, nil, errors.Join(append(missed, err)...)
				}
				approved = true
			}
			for _, w := range []width{desktop, phone} {
				name := fmt.Sprintf("%s-%s-%s.webp", s.name, user.Language, w.name)
				picture, err := s.picture(browser, base, user, w)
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
	still, err = sideBySide(browser, today(desktop), today(phone))
	if err != nil {
		missed = append(missed, fmt.Errorf("the README's still: %w", err))
	}
	return pictures, still, errors.Join(missed...)
}

// picture returns one that misses its words too, with the error naming them.
func (s shot) picture(browser playwright.Browser, base string, user story.CastMember, w width) ([]byte, error) {
	window := w.window
	if s.crop != nil {
		window.Height = cropWindowHeight
	}
	page, leave, err := open(browser, base, user, statePath(user, s.path), playwright.BrowserNewContextOptions{
		Viewport: &window, DeviceScaleFactor: playwright.Float(2), ReducedMotion: playwright.ReducedMotionReduce,
	})
	if err != nil {
		return nil, err
	}
	defer leave()
	if err := devserver.Settle(page); err != nil {
		return nil, err
	}
	if s.tapSelector != "" {
		if err := tapToTheEnd(page.Locator(s.tapSelector)); err != nil {
			return nil, err
		}
	}
	if err := redraw(page); err != nil {
		return nil, err
	}
	clip := playwright.Rect{Width: float64(window.Width), Height: float64(window.Height)}
	if s.crop != nil {
		if clip, err = s.crop.clipOn(page); err != nil {
			return nil, err
		}
	}
	shown, err := textIn(page, clip, false)
	if err != nil {
		return nil, err
	}
	shownOrCut, err := textIn(page, clip, true)
	if err != nil {
		return nil, err
	}
	problems := []error{missingWords(shown, s.words[user.Language])}
	if w == desktop {
		problems = append(problems, missingWords(shown, s.desktopWords[user.Language]))
	}
	for _, word := range s.forbiddenWords[user.Language] {
		if strings.Contains(shownOrCut, word) {
			problems = append(problems, fmt.Errorf("shows %q", word))
		}
	}
	picture, err := page.Screenshot(playwright.PageScreenshotOptions{
		Clip: &clip, Type: playwright.ScreenshotTypeWebp, Quality: playwright.Int(85), Animations: playwright.ScreenshotAnimationsDisabled,
	})
	return picture, errors.Join(append(problems, err)...)
}

// statePath completes `path`, when it ends before an id, with the one the story's states
// table has for `user`.
func statePath(user story.CastMember, path string) string {
	if !strings.HasSuffix(path, "/") || path == "/" {
		return path
	}
	for _, state := range story.States {
		if state.User.Email == user.Email && strings.HasPrefix(state.Path, path) {
			return state.Path
		}
	}
	return path
}

// open fails unless `path` answers as itself.
func open(browser playwright.Browser, base string, user story.CastMember, path string, options playwright.BrowserNewContextOptions) (playwright.Page, func(), error) {
	ctx, err := devserver.SignIn(browser, base, user.Email, options)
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
	page, leave, err := open(browser, base, user, statePath(user, cyclePage), playwright.BrowserNewContextOptions{})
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

func (c crop) clipOn(page playwright.Page) (playwright.Rect, error) {
	var boxes [3]*playwright.Rect
	for i, selector := range []string{c.widthOf, c.topOf, c.bottomOf} {
		box, err := page.Locator(selector).First().BoundingBox(playwright.LocatorBoundingBoxOptions{Timeout: playwright.Float(5000)})
		if err != nil {
			return playwright.Rect{}, fmt.Errorf("no %s to crop to: %w", selector, err)
		}
		if box == nil {
			return playwright.Rect{}, fmt.Errorf("%s, to crop to, isn't shown", selector)
		}
		boxes[i] = box
	}
	width, top, bottom := boxes[0], boxes[1], boxes[2]
	return playwright.Rect{
		X: width.X - c.margin, Y: top.Y - c.margin,
		Width: width.Width + 2*c.margin, Height: bottom.Y + bottom.Height - top.Y + 2*c.margin,
	}, nil
}

// textIn is the text whole inside `clip` with nothing over it or, when `cut`, all that is
// even partly inside, covered or not. It is as written, whatever text-transform makes it.
func textIn(page playwright.Page, clip playwright.Rect, cut bool) (string, error) {
	text, err := page.Evaluate(`({ cut, ...clip }) => {
		const right = clip.x + clip.width, bottom = clip.y + clip.height;
		const nodes = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
		const range = document.createRange();
		let text = "";
		while (nodes.nextNode()) {
			const node = nodes.currentNode;
			range.selectNodeContents(node);
			const lines = [...range.getClientRects()].filter(r => r.width > 0);
			if (cut) {
				if (node.parentElement.checkVisibility() && lines.some(r => r.left < right && r.right > clip.x && r.top < bottom && r.bottom > clip.y)) text += node.data + " ";
				continue;
			}
			const seen = lines.length > 0 && lines.every(r => {
				if (r.left < clip.x || r.top < clip.y || r.right > right || r.bottom > bottom) return false;
				for (const e of document.elementsFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2)) {
					if (e === node.parentElement) return true;
					if (getComputedStyle(e).backgroundColor !== "rgba(0, 0, 0, 0)") return false;
				}
				return false;
			});
			if (seen) text += node.data + " ";
		}
		return text;
	}`, map[string]any{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height, "cut": cut})
	if err != nil {
		return "", err
	}
	s, _ := text.(string)
	return strings.Join(strings.Fields(s), " "), nil
}

// missingWords names each of `words` that `shown` doesn't have after the ones before it.
func missingWords(shown string, words []string) error {
	rest := shown
	var missing []string
	for _, word := range words {
		if _, after, ok := strings.Cut(rest, word); ok {
			rest = after
		} else {
			missing = append(missing, word)
		}
	}
	if missing == nil {
		return nil
	}
	return fmt.Errorf("doesn't show %q, in the order of %q, in: %s", missing, words, shown)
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
