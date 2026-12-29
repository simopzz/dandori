package app_test

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"golang.org/x/net/html"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/htmlpage"
)

// The Slot whose Meal Out the guide's story starts from.
const fridayDinnerSlot = "2026-11-27 dinner"

func elementsWhere(t *testing.T, page string, is func(*html.Node) bool) (found []*html.Node) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && is(n) {
			found = append(found, n)
		}
	}
	return found
}

func guideStepOf(t *testing.T, page string) string {
	t.Helper()
	guides := elementsWhere(t, page, func(n *html.Node) bool { return htmlpage.Attr(n, "id") == "demo-guide" })
	if len(guides) != 1 {
		t.Fatalf("the page has %d guides, want 1", len(guides))
	}
	return htmlpage.Attr(guides[0], "data-step")
}

// marks fails unless an element with that `mark` for the guide holds the `text`.
func marks(t *testing.T, s *apptest.Scenario, mark, text string) {
	t.Helper()
	marked := markedElements(t, s, mark)
	for _, n := range marked {
		if strings.Contains(htmlpage.ShownText(n), text) {
			return
		}
	}
	t.Errorf("%s: none of the %d elements marked %q shows %q", s.Page().Path, len(marked), mark, text)
}

func marksNo(t *testing.T, s *apptest.Scenario, not ...string) {
	t.Helper()
	for _, mark := range not {
		if n := len(markedElements(t, s, mark)); n != 0 {
			t.Errorf("%s: %d elements are marked %q, want none", s.Page().Path, n, mark)
		}
	}
}

func markedElements(t *testing.T, s *apptest.Scenario, mark string) []*html.Node {
	t.Helper()
	return elementsWhere(t, s.Page().Body, func(n *html.Node) bool { return htmlpage.Attr(n, "data-guide") == mark })
}

var englishKitchen = lentKitchen{"en", firstEnglishKitchenUserID}

func inEnglishDemoKitchen(t *testing.T) *apptest.Scenario {
	t.Helper()
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	tryTheDemo(t, s.Harness, nil, "en")
	s.Open("/")
	return s
}

func logsFridaysMealOut(s *apptest.Scenario) {
	s.Open(deviationPath(fridayDinnerSlot))
	s.Submits("log-meal-out")
}

// The script tells the guide's step from these marks, which the browser tests follow.
func TestTheDemosStoryCanBeFollowedAndPutBack(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	s.Open("/plan")
	marks(t, s, "friday", "Turkey chilli")
	marksNo(t, s, "friday-out", "plan-around", "approve")
	s.Open(fmt.Sprintf("%s?day=2026-11-27", cyclePathOf(t, s, englishKitchen, currentDelivery)))
	marks(t, s, "slot", "Turkey chilli")
	s.Open(deviationPath(fridayDinnerSlot))
	marks(t, s, "meal-out", "Log a Meal Out")
	s.Submits("log-meal-out")

	s.Open("/plan")
	marks(t, s, "friday-out", "Meal Out")
	marks(t, s, "plan-around", "Plan around it")
	marksNo(t, s, "friday")
	s.Submits("plan-around-it")
	run := s.Page().Path
	s.Settle()
	s.Open(run)
	marks(t, s, "proposal", "See the Plan Proposal")

	s.Open("/plan")
	marks(t, s, "approve", "Approve")
	s.Submits("approve")
	marks(t, s, "friday-out", "Meal Out")
	marks(t, s, "next-cycle", "Upcoming")
	marksNo(t, s, "friday", "plan-around", "next-first", "progress", "approve", "send-back")

	s.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	s.PostForm(t, "/demo/leave", nil)
	isAsSaved(t, s.Harness)
}

func TestTheGuideMarksARunGoing(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	logsFridaysMealOut(s)
	s.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
	s.Open("/plan")
	s.Submits("plan-around-it")
	marks(t, s, "run", "")
	s.Open("/plan")
	marks(t, s, "progress", "See progress")
	marksNo(t, s, "plan-around", "approve")
}

// The story is the current Cycle's: planning the next one mustn't move the guide on.
func TestTheGuideMarksOnlyTheCurrentCyclesPlanning(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	next := cyclePathOf(t, s, englishKitchen, upcomingDelivery)
	s.Open(next)
	marksNo(t, s, "approve", "send-back")
	s.Submits("approve")
	s.Open(deviationPath("2026-12-01 dinner"))
	s.Submits("log-meal-out")
	logsFridaysMealOut(s)
	s.Open("/")
	if got := len(markedElements(t, s, "plan-around")); got != 1 {
		t.Errorf("Today marks %d Plan around it, want the current Cycle's alone", got)
	}
	s.Open(next)
	s.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
	marksNo(t, s, "plan-around")
	s.Submits("plan-around-it")
	marksNo(t, s, "run")
	s.Open(next)
	marksNo(t, s, "progress")
	s.Open("/plan")
	marks(t, s, "next-first", "Upcoming")
}

func reachesStep(t *testing.T, s *apptest.Scenario, step string) {
	t.Helper()
	setsCookie(t, s, "guide-step", step)
}

func setsCookie(t *testing.T, s *apptest.Scenario, name, value string) {
	t.Helper()
	site, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	s.Client.Jar.SetCookies(site, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
}

func TestTheGuideArrivesAtTheStepReachedUntilTheKitchenStartsAgain(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	for _, tt := range []struct{ kept, want string }{
		{"ask", "ask"}, {"watch", "watch"}, {"decide", "decide"}, {"done", "done"}, {"<b>", "out"},
	} {
		reachesStep(t, s, tt.kept)
		s.Open("/recipes")
		if got := guideStepOf(t, s.Page().Body); got != tt.want {
			t.Errorf("with %q kept the guide is at %q, want %q", tt.kept, got, tt.want)
		}
	}
	reachesStep(t, s, "done")
	s.Open("/recipes")
	s.Submits("guide-start-again")
	s.IsAt("/")
	if got := guideStepOf(t, s.Page().Body); got != "out" {
		t.Errorf("once the kitchen started again the guide is at %q", got)
	}
	if f := apptest.Form(t, s.Page().Body, "guide-leave-demo"); f.Action != "/demo/leave" {
		t.Errorf("the guide's Leave the demo posts to %s", f.Action)
	}
}

func guideIsFolded(t *testing.T, page string) bool {
	t.Helper()
	folds := elementsWhere(t, page, func(n *html.Node) bool { return n.Data == "details" && htmlpage.Attr(n.Parent, "id") == "demo-guide" })
	if len(folds) != 1 {
		t.Fatalf("the guide has %d folds, want 1", len(folds))
	}
	for _, a := range folds[0].Attr {
		if a.Key == "open" {
			return false
		}
	}
	return true
}

func TestTheGuideStaysFoldedUntilTheKitchenStartsAgain(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	if guideIsFolded(t, s.Page().Body) {
		t.Error("the guide is folded on arrival")
	}
	setsCookie(t, s, "guide", "folded")
	s.Open("/plan")
	if !guideIsFolded(t, s.Page().Body) {
		t.Error("the guide folded on one page is open on the next")
	}
	s.PostForm(t, "/demo/start-again", nil)
	s.Open("/")
	if guideIsFolded(t, s.Page().Body) {
		t.Error("the guide is still folded once the kitchen started again")
	}
}

func TestTheGuideShowsInALentKitchenInItsLanguage(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2))
	if strings.Contains(h.Get(t, "/").Body, "demo-guide") {
		t.Error("the demo's entry has the guide")
	}
	if today := tryTheDemo(t, h, nil, "it"); !strings.Contains(apptest.ElementText(t, today.Body, "demo-guide"), "Questa cucina è tua per un po'.") {
		t.Error("an Italian kitchen's guide isn't in Italian")
	}
}

func TestOnlyTheDemoHasAGuide(t *testing.T) {
	s := ruleBasedKitchen(t, "English")
	s.Open("/plan")
	for _, not := range []string{"demo-guide", "data-guide"} {
		if strings.Contains(s.Page().Body, not) {
			t.Errorf("a page outside the demo has %s", not)
		}
	}
}

func demoBrowser(t *testing.T, width, height int) *apptest.Browser {
	t.Helper()
	b := apptest.Start(t, apptest.WithDemo(2)).Browser(t)
	if err := b.SetViewportSize(width, height); err != nil {
		t.Fatal(err)
	}
	b.Open(t, "/")
	b.Click(t, "Try it in English")
	guideSays(t, b, "This kitchen is yours for a while.")
	return b
}

// outlined is the outline and animation of the first element marked `mark` on screen.
func outlined(t *testing.T, b *apptest.Browser, mark string) string {
	t.Helper()
	css, err := b.Locator(`[data-guide="`+mark+`"]:visible`).First().Evaluate(`(el) => {
		const css = getComputedStyle(el);
		return [css.outlineStyle, css.animationName].join(" ");
	}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	return css.(string)
}

func followsGuide(t *testing.T, b *apptest.Browser, text string) {
	t.Helper()
	if err := b.Locator("#demo-guide").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: text}).Click(); err != nil {
		t.Fatal(err)
	}
}

func guideSays(t *testing.T, b *apptest.Browser, want string) {
	t.Helper()
	said := b.Locator(".guide-words:visible")
	if err := playwright.NewPlaywrightAssertions().Locator(said).ToContainText(want); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserTheGuideOutlinesWhatToPressNext(t *testing.T) {
	b := demoBrowser(t, 1280, 900)
	b.Shot(t, "guide-hello")
	followsGuide(t, b, "Start with Friday")
	guideSays(t, b, "Press Friday's dinner in the grid.")
	if got := outlined(t, b, "friday"); got != "solid guide-next" {
		t.Errorf("Friday's dinner has %q, want a pulsing outline", got)
	}
	b.Shot(t, "guide-friday")
	if err := b.EmulateMedia(playwright.PageEmulateMediaOptions{ReducedMotion: playwright.ReducedMotionReduce}); err != nil {
		t.Fatal(err)
	}
	if got := outlined(t, b, "friday"); got != "solid none" {
		t.Errorf("with reduced motion Friday's dinner has %q, want a still outline", got)
	}
}

func TestBrowserTheGuideFoldsAndShowsAgain(t *testing.T) {
	b := demoBrowser(t, 1280, 900)
	b.Click(t, "Just look around")
	expect := playwright.NewPlaywrightAssertions()
	words, line := b.Locator(".guide-words:visible"), b.GetByText("Wed 25 Nov, 12:30")
	folded := func(when string) {
		t.Helper()
		if err := expect.Locator(words).ToHaveCount(0); err != nil {
			t.Errorf("%s: %v", when, err)
		}
		if err := expect.Locator(line).ToBeVisible(); err != nil {
			t.Errorf("%s: %v", when, err)
		}
	}
	folded("once folded")
	b.Open(t, "/plan")
	folded("on the next page")
	if got := outlined(t, b, "friday"); got != "none none" {
		t.Errorf("with the guide folded Friday's dinner has %q, want no outline", got)
	}
	b.Shot(t, "guide-folded")
	if err := b.GetByText("Show the guide").Click(); err != nil {
		t.Fatal(err)
	}
	guideSays(t, b, "Press Friday's dinner in the grid.")
	_, guideTop := bottomAndTop(t, b.Locator("#demo-guide"))
	if foot, _ := bottomAndTop(t, b.Locator(`[data-guide="friday"]`)); foot > guideTop {
		t.Errorf("shown again, the guide starts at %v, over Friday's dinner, which ends at %v", guideTop, foot)
	}
	b.Open(t, "/")
	guideSays(t, b, "This kitchen is yours for a while.")
}

// settles waits for the sheets to have slid open or closed.
func settles(t *testing.T, b *apptest.Browser) {
	t.Helper()
	if _, err := b.Evaluate(`() => Promise.allSettled(document.getAnimations().filter((a) => a instanceof CSSTransition).map((a) => a.finished))`); err != nil {
		t.Fatal(err)
	}
}

func bottomAndTop(t *testing.T, l playwright.Locator) (bottom, top float64) {
	t.Helper()
	box, err := l.BoundingBox()
	if err != nil || box == nil {
		t.Fatalf("measure: %v", err)
	}
	return box.Y + box.Height, box.Y
}

func TestBrowserTheGuideLeadsThroughTheSheets(t *testing.T) {
	t.Parallel()
	for _, width := range []int{390, 1280, 1600} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			b := demoBrowser(t, width, 844)
			shot := func(name string) {
				settles(t, b)
				b.Shot(t, fmt.Sprintf("guide-%s-%d", name, width))
			}
			guide := b.Locator("#demo-guide")
			if width == 390 {
				if err := playwright.NewPlaywrightAssertions().Locator(guide.GetByText("Leave the demo")).ToBeHidden(); err != nil {
					t.Errorf("a phone's guide offers the ways out before its last step: %v", err)
				}
				foot, _ := bottomAndTop(t, guide)
				if _, tabs := bottomAndTop(t, b.Locator(".tabs .tab").First()); foot > tabs {
					t.Errorf("the guide ends at %v, under the tabs' top at %v", foot, tabs)
				}
			} else if err := playwright.NewPlaywrightAssertions().Locator(guide.GetByText("Leave the demo")).ToBeVisible(); err != nil {
				t.Error(err)
			}
			press := func(mark string) {
				t.Helper()
				settles(t, b)
				_, guideTop := bottomAndTop(t, guide)
				if foot, top := bottomAndTop(t, b.Locator(`[data-guide="`+mark+`"]:visible`).First()); top < 0 || foot > guideTop {
					t.Errorf("%s stands from %v to %v, out of view above the guide at %v", mark, top, foot, guideTop)
				}
				if got := outlined(t, b, mark); got != "solid guide-next" {
					t.Errorf("%s has %q, want the outline", mark, got)
				}
				covered, err := b.Locator(`[data-guide="`+mark+`"]:visible`).First().Evaluate(`(el) => {
					const box = el.getBoundingClientRect();
					return !el.contains(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2));
				}`, nil)
				if err != nil || covered.(bool) {
					t.Errorf("%s is covered (%v)", mark, err)
				}
				if err := b.Locator(`[data-guide="` + mark + `"]:visible`).First().Click(); err != nil {
					t.Fatal(err)
				}
			}
			shot("hello")
			followsGuide(t, b, "Start with Friday")
			guideSays(t, b, "Press Friday's dinner in the grid.")
			press("friday")
			guideSays(t, b, "This is your Friday.")
			shot("day")
			press("slot")
			guideSays(t, b, "Say you're out that evening.")
			shot("meal-out")

			// Usable over the open sheet: it folds and shows again there.
			if err := guide.GetByText("Hide the guide").Click(); err != nil {
				t.Fatal(err)
			}
			if err := guide.GetByText("Show the guide").Click(); err != nil {
				t.Fatal(err)
			}
			guideSays(t, b, "Say you're out that evening.")
			if foot, _ := bottomAndTop(t, guide); foot > 844 {
				t.Errorf("over a sheet the guide ends at %v, out of view", foot)
			}

			press("meal-out")
			if width < 1440 {
				guideSays(t, b, "Friday's dinner is a Meal Out now.")
				shot("close-day")
				press("close-day")
			}
			guideSays(t, b, `Press “Plan around it”`)
			shot("plan-around")
			b.FollowsRun(t, func() { press("plan-around") })
			guideSays(t, b, "The new Plan is ready.")
			shot("proposal")
			press("proposal")
			guideSays(t, b, "You decide.")
			shot("approve")
			press("approve")
			guideSays(t, b, "That's Dandori: life changes, the Plan follows.")
			shot("done")
			for _, text := range []string{"How it's built", "Start again", "Leave the demo"} {
				if err := playwright.NewPlaywrightAssertions().Locator(guide.Locator(".guide-words:visible, .guide-exits").GetByText(text)).ToBeVisible(); err != nil {
					t.Errorf("the guide's last step doesn't show %s: %v", text, err)
				}
			}
		})
	}
}

func guideReaches(t *testing.T, b *apptest.Browser, step, says string) {
	t.Helper()
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("#demo-guide")).ToHaveAttribute("data-step", step); err != nil {
		t.Fatal(err)
	}
	guideSays(t, b, says)
}

func TestBrowserTheGuideFollowsAVisitorWhoStrays(t *testing.T) {
	t.Parallel()
	logs := func(t *testing.T, b *apptest.Browser, slot, press string) {
		t.Helper()
		b.Open(t, deviationPath(slot))
		b.Click(t, press)
		b.LandsAt(t, regexp.MustCompile(`/plan/cycles/`))
	}
	plansAround := func(t *testing.T, b *apptest.Browser) {
		t.Helper()
		b.Open(t, "/plan")
		b.FollowsRun(t, func() { b.Click(t, "Plan around it") })
	}
	rejects := func(t *testing.T, b *apptest.Browser, note string) {
		t.Helper()
		b.Open(t, "/plan")
		b.Click(t, "Reject…")
		if err := b.Locator("#reject textarea").Fill(note); err != nil {
			t.Fatal(err)
		}
		if err := b.Locator("#reject [type=submit]").Click(); err != nil {
			t.Fatal(err)
		}
	}
	const thursday = "2026-11-26 dinner"
	for name, strays := range map[string]func(t *testing.T, h *apptest.Harness, b *apptest.Browser){
		"a rejection before the Meal Out doesn't end the story": func(t *testing.T, _ *apptest.Harness, b *apptest.Browser) {
			logs(t, b, thursday, "Log a Meal Out")
			guideReaches(t, b, "out", "Friday")
			plansAround(t, b)
			guideReaches(t, b, "out", "On Friday you're invited to dinner.")
			rejects(t, b, "")
			guideReaches(t, b, "out", "Press Friday's dinner in the grid.")
			logs(t, b, fridayDinnerSlot, "Log a Meal Out")
			b.Open(t, "/plan")
			guideReaches(t, b, "ask", "Press “Plan around it”")
			plansAround(t, b)
			guideReaches(t, b, "decide", "The new Plan is ready.")
			rejects(t, b, "")
			guideReaches(t, b, "done", "The next Cycle has no Plan yet")
			b.Open(t, "/recipes")
			guideReaches(t, b, "done", "Look at the Recipes and the Grocery List.")
		},
		"Friday skipped, then out, then as planned": func(t *testing.T, _ *apptest.Harness, b *apptest.Browser) {
			logs(t, b, fridayDinnerSlot, "Skip this Slot")
			guideReaches(t, b, "out", "Friday")
			b.Open(t, deviationPath(fridayDinnerSlot))
			b.Opens(t, "Change")
			b.Click(t, "Log a Meal Out")
			b.LandsAt(t, regexp.MustCompile(`/plan/cycles/`))
			b.Open(t, "/recipes")
			guideReaches(t, b, "ask", "The Cycle has changed, its Plan hasn't.")
			b.Open(t, deviationPath(fridayDinnerSlot))
			if err := b.Locator("#remove-deviation [type=submit]").Click(); err != nil {
				t.Fatal(err)
			}
			b.LandsAt(t, regexp.MustCompile(`/plan/cycles/`))
			guideReaches(t, b, "out", "Friday")
		},
		"a Run cancelled, then one sent back with a note": func(t *testing.T, h *apptest.Harness, b *apptest.Browser) {
			logs(t, b, fridayDinnerSlot, "Log a Meal Out")
			h.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
			b.Open(t, "/plan")
			b.Click(t, "Plan around it")
			guideReaches(t, b, "watch", "A new Plan is being made.")
			b.Open(t, "/plan")
			guideReaches(t, b, "watch", "a script stands in for the AI model")
			b.Shot(t, "guide-progress")
			if got := outlined(t, b, "progress"); got != "solid guide-next" {
				t.Errorf("the Run's link has %q, want the outline", got)
			}
			if err := b.Locator(`[data-guide="progress"]`).Click(); err != nil {
				t.Fatal(err)
			}
			b.Click(t, "Cancel")
			b.Sees(t, "ancelled")
			b.Open(t, "/plan")
			guideReaches(t, b, "ask", "Press “Plan around it”")
			plansAround(t, b)
			guideReaches(t, b, "decide", "The new Plan is ready.")
			h.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
			rejects(t, b, "Something lighter")
			guideReaches(t, b, "watch", "A new Plan is being made.")
		},
		"the next Cycle planned first": func(t *testing.T, _ *apptest.Harness, b *apptest.Browser) {
			logs(t, b, fridayDinnerSlot, "Log a Meal Out")
			b.Open(t, "/plan")
			if err := b.Locator(`[data-guide="next-cycle"]`).Click(); err != nil {
				t.Fatal(err)
			}
			b.LandsAt(t, regexp.MustCompile(`/plan/cycles/`))
			if err := b.Locator(`a[href$="/check"]`).Click(); err != nil {
				t.Fatal(err)
			}
			b.LandsAt(t, regexp.MustCompile(`/check$`))
			b.FollowsRun(t, func() {
				if err := b.Locator("#plan-cycle [type=submit]").Click(); err != nil {
					t.Error(err)
				}
			})
			guideReaches(t, b, "ask", "The Cycle has changed, its Plan hasn't.")
			b.Open(t, "/plan")
			guideReaches(t, b, "ask", "The next Cycle is being planned.")
			b.Shot(t, "guide-next-first")
			if got := outlined(t, b, "next-first"); got != "solid guide-next" {
				t.Errorf("the next Cycle's link has %q, want the outline", got)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := apptest.Start(t, apptest.WithDemo(2))
			b := h.Browser(t)
			b.Open(t, "/")
			b.Click(t, "Try it in English")
			guideSays(t, b, "This kitchen is yours for a while.")
			strays(t, h, b)
		})
	}
}

// In Italian, whose names are longer, at its last step, which holds the most.
func TestBrowserTheGuideCutsNothingOff(t *testing.T) {
	b := apptest.Start(t, apptest.WithDemo(2)).Browser(t)
	b.Open(t, "/")
	b.Click(t, "Provala in italiano")
	guideSays(t, b, "Questa cucina è tua per un po'.")
	b.Open(t, deviationPath(fridayDinnerSlot))
	b.Click(t, "Registra un Pasto Fuori")
	guideSays(t, b, "La cena di venerdì ora è un Pasto Fuori.")
	b.Open(t, "/plan")
	b.FollowsRun(t, func() { b.Click(t, "Pianifica di conseguenza") })
	b.Open(t, "/plan")
	b.Click(t, "Approva")
	guideSays(t, b, "Questo è Dandori")
	for _, size := range [][2]int{{320, 568}, {390, 844}, {640, 900}, {844, 390}, {900, 700}, {1280, 900}} {
		if err := b.SetViewportSize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		cut, err := b.Locator("#demo-guide").Evaluate(`(guide) => {
			const cut = [guide, ...guide.querySelectorAll(".guide-steps li")]
				.filter((el) => el.scrollWidth > el.clientWidth || el.scrollHeight > el.clientHeight)
				.map((el) => el.textContent.trim());
			const fold = guide.querySelector(".guide-fold").getBoundingClientRect();
			const exits = guide.querySelector(".guide-exits").getBoundingClientRect();
			if (exits.top < fold.bottom && exits.left < fold.right) cut.push("the fold, under the ways out");
			return cut.join("; ");
		}`, nil)
		if err != nil {
			t.Fatal(err)
		}
		if cut != "" {
			t.Errorf("at %dx%d the guide cuts off %s", size[0], size[1], cut)
		}
	}
}

func TestBrowserLeavingTheDemoLeadsToTheLandingPage(t *testing.T) {
	b := demoBrowser(t, 1280, 900)
	// Made up, so that the test doesn't open the real one.
	if err := b.Route("https://dandori.simopzz.com/", func(r playwright.Route) {
		if err := r.Fulfill(playwright.RouteFulfillOptions{Body: "the landing page"}); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	held := b.Hold(t, "/demo/leave")
	b.Click(t, "Leave the demo")
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("#guide-leave-demo button")).ToBeDisabled(); err != nil {
		t.Errorf("Leave the demo can be pressed again while it is sent: %v", err)
	}
	held.Release()
	b.LandsAt(t, regexp.MustCompile(`^https://dandori\.simopzz\.com/$`))
}
