package app_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/htmlpage"
)

var noteSheetOpen = regexp.MustCompile(`<dialog id="note-sheet"[^>]* data-open`)

// noteSheet is what the sheet that `button` opens holds, and whether it opens by itself.
func noteSheet(t *testing.T, page, button string) (text string, open bool) {
	t.Helper()
	text, found, err := htmlpage.FindSheetText(page, button)
	if err != nil {
		t.Fatalf("parse the page: %v", err)
	}
	if !found {
		t.Fatalf("no button %q opens a sheet:\n%s", button, apptest.Text(page))
	}
	return text, noteSheetOpen.MatchString(page)
}

// Plan again is pressed or sent with a note once every Slot has passed, so it is refused.
func TestARefusedPlanAgainOpensItsSheetOnlyOnATypedNote(t *testing.T) {
	const reason = "Every Slot of this Cycle has passed: there's nothing left to plan."
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(fakellm.Reply("The kitchen is empty."))
	s.OpensCycle(friday)
	s.PlansCycle()
	s.At("Fri 23:00")

	s.Open("/plan")
	s.Submits("plan-again")
	s.IsRefused()
	s.Sees(reason)
	if text, open := noteSheet(t, s.Page().Body, "Add a note…"); open || strings.Contains(text, reason) {
		t.Errorf("a press with no note opens the sheet (%t), which holds %q", open, text)
	}

	s.SubmitsWith("plan-again-note", map[string]string{"note": "No lasagne."})
	s.IsRefused()
	if text, open := noteSheet(t, s.Page().Body, "Add a note…"); !open || !strings.Contains(text, reason) {
		t.Errorf("a refused note's sheet is open: %t, and holds %q, want it to say why", open, text)
	}
	if got := apptest.Form(t, s.Page().Body, "plan-again-note").Values.Get("note"); got != "No lasagne." {
		t.Errorf("the refused note is %q, want it as typed", got)
	}
}

// A Cycle with no Plan whose planning Run failed, told a note, offers the note again in
// its sheet, on the Cycle's page and on the Run's.
func TestPlanAgainListsTheEarlierNotesAfterItsForm(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(fakellm.Reply("The kitchen is empty."), fakellm.Reply("Still empty."))
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Open("/plan")
	s.SubmitsWith("plan-again-note", map[string]string{"note": "No lasagne."})
	s.Settle()

	for _, path := range []string{"/plan", "/runs/2"} {
		s.Open(path)
		s.Sees("Plan again Add a note…")
		s.Sees("Plan again Close " + planAgainHint + " Planning Note (optional) Plan again Earlier Planning Notes No lasagne.")
		if _, open := noteSheet(t, s.Page().Body, "Add a note…"); open {
			t.Errorf("%s opens its sheet by itself", path)
		}
	}
}

// The Cycle's page is measured at each of its sheets: closed, open and closed again.
func TestBrowserTheCyclePageHoldsStillAsItsNoteSheetsOpen(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesFriday(t, s)
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	expect := playwright.NewPlaywrightAssertions()
	sheet := b.Locator("#note-sheet")
	holdsStill := func(button, title string) {
		t.Helper()
		for _, width := range []int{390, 1280} {
			if err := b.SetViewportSize(width, 900); err != nil {
				t.Fatalf("resize to %d: %v", width, err)
			}
			b.Open(t, "/plan")
			boxes := func() string {
				t.Helper()
				got, err := b.Evaluate(`async () => {
					await document.fonts.ready;
					return [...document.querySelectorAll("main *")].filter(e => !e.closest("dialog")).map(e => {
						const r = e.getBoundingClientRect();
						return [e.tagName, e.className, r.x, r.y, r.width, r.height].join(" ");
					}).join("\n");
				}`)
				if err != nil {
					t.Fatalf("measure the page: %v", err)
				}
				return got.(string)
			}
			closed := boxes()
			b.Click(t, button)
			if err := expect.Locator(sheet.GetByRole("heading", playwright.LocatorGetByRoleOptions{Name: title})).ToBeVisible(); err != nil {
				t.Fatalf("%s at %dpx doesn't open %q: %v", button, width, title, err)
			}
			if err := expect.Locator(sheet.Locator("textarea")).ToBeFocused(); err != nil {
				t.Errorf("%s at %dpx doesn't open on its note: %v", button, width, err)
			}
			if boxes() != closed {
				t.Errorf("%s at %dpx moves the page as it opens", button, width)
			}
			b.Shot(t, fmt.Sprintf("%s-%d", strings.ReplaceAll(strings.ToLower(title), " ", "-"), width))
			if err := sheet.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Close"}).Click(); err != nil {
				t.Fatalf("close the sheet: %v", err)
			}
			if err := expect.Locator(sheet).ToBeHidden(); err != nil {
				t.Errorf("the sheet stays open: %v", err)
			}
			if boxes() != closed {
				t.Errorf("%s at %dpx leaves the page moved once closed", button, width)
			}
			b.ShotPage(t, fmt.Sprintf("page-%s-%d", strings.ReplaceAll(strings.ToLower(title), " ", "-"), width))
		}
	}

	holdsStill("Ask for changes…", "Ask for changes")

	s.DraftsPlan(fridayPlan, "Friday again.")
	s.Open("/plan")
	s.AsksForChanges("Smaller bowls.")
	s.Settle()
	holdsStill("Reject…", "Reject this Plan")

	s.Open("/plan")
	s.RejectsPlanProposal("")
	s.Open(fridaysDinner)
	s.Submits("log-meal-out")
	holdsStill("Add a note…", "Plan around it")

	around := b.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Plan around it"})
	if err := expect.Locator(around).ToHaveCount(1); err != nil {
		t.Errorf("Plan around it isn't on the page once: %v", err)
	}
	s.Model.Script(fakellm.Reply("The kitchen is empty."))
	b.FollowsRun(t, func() {
		if err := around.Click(); err != nil {
			t.Fatalf("plan around it: %v", err)
		}
	})
	b.IsAt(t, "/runs/3")
}

// Approving is refused once the Plan Proposal's first Slot has passed.
func TestBrowserARefusedApprovalOpensRejectSayingWhy(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Rice bowls for Friday.")
	s.At("Fri 08:00")
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/plan")
	b.Click(t, "Approve")
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(b.Locator("#note-sheet")).ToContainText("This Plan Proposal starts at a Slot that has passed"); err != nil {
		t.Errorf("the sheet doesn't say why: %v", err)
	}
	if err := expect.Locator(b.Locator("#note-sheet textarea")).ToBeVisible(); err != nil {
		t.Errorf("the rejection's sheet isn't open: %v", err)
	}
	b.Shot(t, "approval-refused")
}

// The note is clamped to two lines: one is whole at both widths, the other cut at
// 390px alone.
func TestBrowserOffersThePlannersNoteOnlyWhenItIsCutShort(t *testing.T) {
	for _, tt := range []struct {
		summary     string
		phone, desk bool
	}{
		{"Rice bowls for Friday.", false, false},
		{"Rice bowls for lunch and dinner on Friday, with yogurt for breakfast and the lasagne from the freezer as a snack.", true, false},
	} {
		t.Run(tt.summary[:22], func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			plansFriday(s, tt.summary)
			b := s.Browser(t)
			b.SignIn(t, "ada@example.com")
			expect := playwright.NewPlaywrightAssertions()
			read := b.GetByText("Read the planner's note")
			b.Open(t, "/plan")
			for _, at := range []struct {
				width int
				cut   bool
			}{{1280, tt.desk}, {390, tt.phone}, {1280, tt.desk}} { // resized, the page open
				if err := b.SetViewportSize(at.width, 900); err != nil {
					t.Fatalf("resize to %d: %v", at.width, err)
				}
				if err := expect.Locator(read).ToBeVisible(playwright.LocatorAssertionsToBeVisibleOptions{Visible: playwright.Bool(at.cut)}); err != nil {
					t.Errorf("at %dpx the note is offered whole, want %t: %v", at.width, at.cut, err)
				}
			}
			if !tt.phone {
				return
			}
			if err := b.SetViewportSize(390, 900); err != nil {
				t.Fatal(err)
			}
			if err := read.Click(); err != nil {
				t.Fatalf("read the note: %v", err)
			}
			whole, err := b.Evaluate(`() => { const n = document.querySelector(".band-note"); return n.scrollHeight <= n.clientHeight }`)
			if err != nil || whole != true {
				t.Errorf("the note isn't shown whole: %v, %v", whole, err)
			}
		})
	}
}

// The rule is read off the screen: ink down each average's whole height, at the pixels
// where it is ink above it. The ten days' averages are under, over and met.
func TestBrowserTheGridsFirstColumnKeepsItsRuleBesideEveryAverage(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	plansTenDays(t, s, tenDays)
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	ruled := func(what string) {
		t.Helper()
		for _, width := range []int{390, 1280} {
			if err := b.SetViewportSize(width, 900); err != nil {
				t.Fatalf("resize to %d: %v", width, err)
			}
			b.Open(t, "/plan")
			for _, scroll := range []int{0, 60, 2000} {
				heads, err := b.Evaluate(`async left => {
					await document.fonts.ready;
					document.documentElement.style.scrollBehavior = "auto";
					document.getElementById("dev-panel")?.remove();
					const box = document.querySelector(".plan-grid-box");
					box.style.scrollSnapType = "none";
					box.scrollTo({ left, behavior: "instant" });
					document.querySelector(".grid-fit").scrollIntoView({ block: "center", behavior: "instant" });
					await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
					return [...document.querySelectorAll(".grid-fit th")].map(th => {
						const h = th.getBoundingClientRect(), a = th.querySelector(".grid-head-average").getBoundingClientRect();
						return [h.right, h.top + 4, a.top, a.bottom, th.querySelector(".grid-miss") ? 1 : 0].map(Math.round);
					});
				}`, scroll)
				if err != nil {
					t.Fatalf("find the averages: %v", err)
				}
				shot, err := b.Screenshot()
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(shot))
				if err != nil {
					t.Fatal(err)
				}
				missed := 0
				for i, h := range heads.([]any) {
					var n [5]int
					for j, v := range h.([]any) {
						n[j] = v.(int)
					}
					missed += n[4]
					var rule []int
					for x := n[0] - 5; x < n[0]+2; x++ {
						if inked(img, x, n[1]) {
							rule = append(rule, x)
						}
					}
					if len(rule) < 2 {
						t.Errorf("%s at %dpx: no rule at the right of average %d's head", what, width, i+1)
					}
					for _, x := range rule {
						for y := n[2]; y < n[3]-1; y++ {
							if !inked(img, x, y) {
								t.Errorf("%s at %dpx, scrolled %d: average %d breaks the rule at %d,%d", what, width, scroll, i+1, x, y)
								break
							}
						}
					}
				}
				if missed < 2 {
					t.Errorf("%s: %d averages are yellow, want one under and one over", what, missed)
				}
			}
			b.Shot(t, fmt.Sprintf("average-%s-%d", what, width))
		}
	}
	ruled("proposal")
	s.Open("/plan")
	s.Submits("approve")
	if s.Page().StatusCode != http.StatusOK {
		t.Fatalf("approving = %d", s.Page().StatusCode)
	}
	ruled("plan")
}

func inked(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return r < 0x5000 && g < 0x5000 && b < 0x5000
}
