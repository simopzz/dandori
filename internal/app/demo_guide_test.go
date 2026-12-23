package app_test

import (
	"fmt"
	"net/http"
	"net/url"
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

// guideIsAt fails unless the page open is at the guide's `step`, saying `says`, with the
// element to press next, if `mark` isn't "", marked for its outline and
// showing `pressed`.
func guideIsAt(t *testing.T, s *apptest.Scenario, step, says, mark, pressed string) {
	t.Helper()
	page := s.Page().Body
	if got := guideStepOf(t, page); got != step {
		t.Fatalf("%s: the guide is at %q, want %q", s.Page().Path, got, step)
	}
	if text := apptest.ElementText(t, page, "demo-guide"); !strings.Contains(text, says) {
		t.Errorf("%s: the guide doesn't say %q:\n%s", s.Page().Path, says, text)
	}
	if mark == "" {
		return
	}
	marked := elementsWhere(t, page, func(n *html.Node) bool { return htmlpage.Attr(n, "data-guide") == mark })
	for _, n := range marked {
		if strings.Contains(htmlpage.ShownText(n), pressed) {
			return
		}
	}
	t.Errorf("%s: none of the %d elements marked %q shows %q", s.Page().Path, len(marked), mark, pressed)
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

// The check that keeps the demo true: a change to the app that breaks its story
// fails here.
func TestTheDemosStoryCanBeFollowedAndPutBack(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	guideIsAt(t, s, "out", "This kitchen is yours for a while.", "", "")
	s.Open("/plan")
	guideIsAt(t, s, "out", "Press Friday's dinner in the grid.", "friday", "Turkey chilli")
	s.Open(fmt.Sprintf("%s?day=2026-11-27", cyclePathOf(t, s, englishKitchen, currentDelivery)))
	guideIsAt(t, s, "out", "This is your Friday.", "slot", "Turkey chilli")
	s.Open(deviationPath(fridayDinnerSlot))
	guideIsAt(t, s, "out", "Say you're out that evening.", "meal-out", "Log a Meal Out")
	s.Submits("log-meal-out")

	s.Open("/plan")
	guideIsAt(t, s, "ask", "The Cycle has changed, its Plan hasn't.", "plan-around", "Plan around it")
	s.Submits("plan-around-it")
	run := s.Page().Path
	s.Settle()
	s.Open(run)
	guideIsAt(t, s, "decide", "The new Plan is ready.", "proposal", "See the Plan Proposal")

	s.Open("/plan")
	guideIsAt(t, s, "decide", "You decide.", "approve", "Approve")
	s.Submits("approve")
	guideIsAt(t, s, "done", "The next Cycle has no Plan yet", "", "")
	s.Follows("Open the next Cycle")
	s.IsAt(cyclePathOf(t, s, englishKitchen, upcomingDelivery))

	s.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	s.PostForm(t, "/demo/leave", nil)
	isAsSaved(t, s.Harness)
}

func TestTheGuideFollowsAKitchenChangedAnotherWay(t *testing.T) {
	unanswered := func(s *apptest.Scenario) {
		s.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
	}
	for _, tt := range []struct {
		name       string
		does       func(t *testing.T, s *apptest.Scenario)
		step, says string
	}{
		{"a Meal Out on another Slot", func(_ *testing.T, s *apptest.Scenario) {
			s.Open(deviationPath("2026-11-26 dinner"))
			s.Submits("log-meal-out")
		}, "out", "On Friday you're invited to dinner."},
		{"Friday's dinner skipped", func(_ *testing.T, s *apptest.Scenario) {
			s.Open(deviationPath(fridayDinnerSlot))
			s.Submits("log-skipped")
		}, "out", "On Friday you're invited to dinner."},
		{"Friday's dinner skipped, then a Meal Out", func(_ *testing.T, s *apptest.Scenario) {
			s.Open(deviationPath(fridayDinnerSlot))
			s.Submits("log-skipped")
			logsFridaysMealOut(s)
		}, "ask", "The Cycle has changed, its Plan hasn't."},
		{"the Meal Out removed", func(_ *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			s.Open(deviationPath(fridayDinnerSlot))
			s.Submits("remove-deviation")
		}, "out", "On Friday you're invited to dinner."},
		{"the Run still going", func(_ *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			unanswered(s)
			s.Open("/plan")
			s.Submits("plan-around-it")
		}, "watch", "In this demo a script stands in for the AI model. The checks on the plan are the real ones."},
		{"the Run cancelled", func(_ *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			unanswered(s)
			s.Open("/plan")
			s.Submits("plan-around-it")
			s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))
		}, "ask", "The Cycle has changed, its Plan hasn't."},
		{"the Plan Proposal rejected", func(_ *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			scriptPlansAround(s)
			s.Open("/plan")
			s.Submits("reject")
		}, "done", "The next Cycle has no Plan yet"},
		{"the Plan Proposal sent back with a note", func(_ *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			scriptPlansAround(s)
			unanswered(s)
			s.Open("/plan")
			s.SubmitsWith("reject", map[string]string{"note": "Something lighter"})
		}, "watch", "A new Plan is being made."},
		{"the next Cycle planned before going around Friday", func(t *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			plansNextCycle(t, s)
		}, "ask", "The next Cycle is being planned."},
		{"the next Cycle planned once Friday is", func(t *testing.T, s *apptest.Scenario) {
			logsFridaysMealOut(s)
			scriptPlansAround(s)
			s.Open("/plan")
			s.Submits("approve")
			plansNextCycle(t, s)
		}, "done", "Look at the Recipes and the Grocery List."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := inEnglishDemoKitchen(t)
			tt.does(t, s)
			s.Open("/recipes")
			guideIsAt(t, s, tt.step, tt.says, "", "")
		})
	}
}

func TestTheGuideMarksOnlyTheCurrentCyclesPlanAroundIt(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	next := cyclePathOf(t, s, englishKitchen, upcomingDelivery)
	s.Open(next)
	s.Submits("approve")
	s.Open(deviationPath("2026-12-01 dinner"))
	s.Submits("log-meal-out")
	logsFridaysMealOut(s)
	marks := func() int {
		return len(elementsWhere(t, s.Page().Body, func(n *html.Node) bool { return htmlpage.Attr(n, "data-guide") == "plan-around" }))
	}
	s.Open("/")
	if got := marks(); got != 1 {
		t.Errorf("Today marks %d Plan around it, want the current Cycle's alone", got)
	}
	s.Open(next)
	apptest.Form(t, s.Page().Body, "plan-around-it")
	if got := marks(); got != 0 {
		t.Errorf("the next Cycle's page marks %d Plan around it, want none", got)
	}
}

func TestTheGuideDoesNotLinkThePageItIsOn(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	logsFridaysMealOut(s)
	plansNextCycle(t, s)
	next := cyclePathOf(t, s, englishKitchen, upcomingDelivery)
	s.Open("/recipes")
	s.Follows("Open the next Cycle")
	s.IsAt(next)
	if apptest.HasLink(t, s.Page().Body, "Open the next Cycle") {
		t.Error("on the next Cycle's page the guide links it")
	}
}

func plansNextCycle(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	s.Open(cyclePathOf(t, s, englishKitchen, upcomingDelivery) + "/check")
	s.Submits("plan-cycle")
	s.Settle()
}

func TestTheGuideOffersTheWaysOutOfTheDemo(t *testing.T) {
	s := inEnglishDemoKitchen(t)
	const built = `href="https://github.com/simopzz/dandori#how-its-built"`
	if strings.Contains(s.Page().Body, built) {
		t.Error("the guide links How it's built before its last step")
	}
	logsFridaysMealOut(s)
	scriptPlansAround(s)
	s.Open("/plan")
	s.Submits("approve")
	if !strings.Contains(s.Page().Body, built) {
		t.Error("the guide's last step doesn't link How it's built")
	}
	s.Submits("guide-start-again")
	s.IsAt("/")
	guideIsAt(t, s, "out", "This kitchen is yours for a while.", "", "")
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
	site, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	s.Client.Jar.SetCookies(site, []*http.Cookie{{Name: "guide", Value: "folded", Path: "/"}})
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

// outlined is the outline and animation of the only element marked `mark` on screen.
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
				if err := playwright.NewPlaywrightAssertions().Locator(guide.GetByText(text)).ToBeVisible(); err != nil {
					t.Errorf("the guide's last step doesn't show %s: %v", text, err)
				}
			}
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

// The landing page is another site, which only a page load, not htmx, can be led to. The
// answer is made up, so that the test doesn't open it.
func TestBrowserLeavingTheDemoLoadsAPage(t *testing.T) {
	b := demoBrowser(t, 1280, 900)
	loadsPage := make(chan bool, 1)
	if err := b.Route("**/demo/leave", func(r playwright.Route) {
		loadsPage <- r.Request().IsNavigationRequest()
		if err := r.Fulfill(playwright.RouteFulfillOptions{Body: "left"}); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	b.Click(t, "Leave the demo")
	if !<-loadsPage {
		t.Error("htmx sends Leave the demo, and can't follow its redirect to another site")
	}
}
