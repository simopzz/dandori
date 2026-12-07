package app_test

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// saturday is a Cycle whose Delivery comes on Friday 6 November between 10 am and noon,
// before friday ends: the Slots of Friday before noon stay with friday.
var saturday = apptest.CycleFormValues{DeliveryOn: "11/06/2026", DeliveryFrom: "10am", DeliveryTo: "12pm", Ends: "11/07/2026"}

// With a current and an upcoming Cycle, the Cycle page opens on the current one, its
// pending Plan Proposal at the top, with the upcoming one a link away, tagged with how
// planning it stands. Dropping the upcoming one leaves the current one's pending
// Plan Proposal.
func TestTheCyclePageWithACurrentAndAnUpcomingCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Rice bowls for Friday.")
	s.At("Thu 20:00")
	s.OpensCycle(saturday)

	s.Open("/plan")
	s.Sees("Current · Thu, Nov 5 – Fri, Nov 6 Upcoming · Fri, Nov 6 – Sat, Nov 7")
	if got := apptest.CurrentLink(t, s.Page().Body); got != "Current · Thu, Nov 5 – Fri, Nov 6" {
		t.Errorf("the Cycle page shows %q, want the current Cycle", got)
	}
	s.Sees("Cycle · Thu, Nov 5 – Fri, Nov 6")
	s.Sees("Plan Proposal")
	s.Sees("Rice bowls for Friday.")
	s.DoesNotSee("Tentative")

	s.Follows("Upcoming · Fri, Nov 6")
	s.Sees("Cycle · Fri, Nov 6 – Sat, Nov 7")
	s.Sees("Tentative Delivery Fri, Nov 6, 10:00 am to 12:00 pm")
	s.Sees("Plan the Cycle")
	s.DoesNotSee("Rice bowls for Friday.")

	s.DropsCycle()
	s.SeesNotice("Cycle dropped.")
	s.Sees("Cycle · Thu, Nov 5 – Fri, Nov 6")
	s.Sees("Rice bowls for Friday.")
	s.DoesNotSee("Upcoming ·")
}

// The upcoming Cycle's link says how planning it stands, so a Plan Proposal waiting, a
// planning Run going or one failed is never hidden behind the current Cycle.
func TestTheUpcomingCyclesLinkSaysHowPlanningItStands(t *testing.T) {
	cases := []struct {
		name  string
		plans func(t *testing.T, s *apptest.Scenario)
		tag   string
	}{
		{"a Plan Proposal waiting", func(t *testing.T, s *apptest.Scenario) { plansFriday(t, s, "Rice bowls for Friday.") }, "Plan Proposal waiting"},
		{"being planned", func(t *testing.T, s *apptest.Scenario) {
			s.Model.Script(fakellm.Hang())
			s.OpensCycle(friday)
			s.StartsPlanning()
		}, "Being planned"},
		{"failed", func(t *testing.T, s *apptest.Scenario) {
			s.Model.Script(fakellm.Reply("No Plan today."))
			s.OpensCycle(friday)
			s.PlansCycle()
		}, "Failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.OpensCycle(twoDays)
			s.At("Mon 20:00")
			c.plans(t, s)
			s.Open("/plan")
			s.Sees("Current · Mon, Nov 2 – Wed, Nov 4 Upcoming · Thu, Nov 5 – Fri, Nov 6 " + c.tag)
			s.Sees("Cycle · Mon, Nov 2 – Wed, Nov 4")
		})
	}
}

// A Delivery arriving before the current Cycle ends closes it: its pending Plan Proposal
// is rejected, naming the Delivery, and the Cycle that arrived becomes current, free to
// be planned. The beat applies it, with no page opened.
func TestAnEarlyDeliveryRejectsTheClosingCyclesPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Rice bowls for Friday.")
	s.At("Thu 20:00")
	s.OpensCycle(saturday)
	s.At("Fri 12:00")
	var status, closedBy string
	s.Scan(t, &status, `SELECT status FROM plan_proposal`)
	s.Scan(t, &closedBy, `SELECT coalesce(left(ended_by->'closed_by'->>'On', 10), '') FROM plan_proposal`)
	if status != "rejected" || closedBy != "2026-11-06" {
		t.Errorf("the closing Cycle's Plan Proposal is %s, ended by the Delivery of %q, want rejected by Friday's", status, closedBy)
	}

	s.Open("/plan")
	s.Sees("Cycle · Fri, Nov 6 – Sat, Nov 7")
	s.DoesNotSee("Upcoming ·")
	s.DoesNotSee("Tentative")
	s.DoesNotSee("Rice bowls for Friday.")
	s.Model.Script(fakellm.Hang())
	s.Follows("Plan the Cycle")
	s.StartsPlanning()
	s.Sees("Status Going")
}

// A Delivery arriving before the current Cycle ends cancels the closing Cycle's planning
// Run, which names the Delivery. The upcoming Cycle's own Run is left going when its
// Delivery arrives.
func TestAnEarlyDeliveryCancelsTheClosingCyclesPlanningRun(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(fakellm.Hang())
	s.OpensCycle(friday)
	s.StartsPlanning()
	run := s.Page().Path
	s.At("Thu 20:00")
	s.Open(run)
	s.Sees("Status Going")

	s.OpensCycle(saturday)
	s.At("Fri 12:00")
	var status string
	s.Scan(t, &status, `SELECT status FROM run`)
	if status != "cancelled" {
		t.Errorf("the closing Cycle's planning Run is %s, want cancelled", status)
	}
	s.Open(run)
	s.Sees("Status Cancelled")
	s.Sees("The Delivery of Fri, Nov 6, 10:00 am to 12:00 pm arrived and closed its Cycle.")
}

// Once the next Cycle is opened, the current one's Plan reaches as far as its Delivery
// arriving: the delivery day's earlier Slots stay the current Cycle's, and the later ones
// are the next one's. When it arrives, what is left carries over, and the next Cycle is
// planned from its first Slot after the window.
func TestTheDeliveryDaysEarlierSlotsStayWithTheClosingCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Rice bowls for Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 20:00")
	s.Open("/plan")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Lunch cooked")

	s.OpensCycle(saturday)
	s.Open("/plan")
	s.Sees("Cycle · Thu, Nov 5 – Fri, Nov 6")
	s.Sees("yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.DoesNotSee("Lunch cooked")
	s.DoesNotSee("Snack already in the kitchen")

	s.At("Fri 12:00")
	s.Open("/plan")
	s.Sees("Cycle · Fri, Nov 6 – Sat, Nov 7")
	s.Follows("Plan the Cycle")
	s.Sees("rice 800 g")
	s.Sees("Fridge lasagne × 1") // thawed on Thursday evening for the snack
	s.Sees("Freezer lasagne × 2")
	s.Model.Script(fakellm.Hang())
	s.StartsPlanning()
	got := lastPrompt(t, s)
	for _, want := range []string{"Its Slots run from lunch on Fri 6 Nov to dinner on Sat 7 Nov.", "Portion 3: lasagne, freezer", "800 g rice (Ingredient 1), pantry"} {
		if !strings.Contains(got, want) {
			t.Errorf("the planner of the Cycle arrived isn't told %q:\n%s", want, got)
		}
	}
}

// A Cycle whose Delivery arrives with no Plan becomes current anyway, and is planned as
// current, from its first Slot not yet prepared.
func TestACycleWhoseDeliveryArrivesWithNoPlanBecomesCurrentAndCanBePlanned(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(thursday)
	s.At("Fri 15:00")
	s.Open("/plan")
	s.Sees("Cycle · Thu, Nov 5 – Sun, Nov 15")
	s.DoesNotSee("Tentative")
	s.DoesNotSee("Drop the Cycle")
	s.Model.Script(fakellm.Hang())
	s.Follows("Plan the Cycle")
	s.StartsPlanning()
	s.Sees("Status Going")
	firstPromptHolds(t, s, "Plan every Slot from snack on Fri 6 Nov on.", "Today is Friday 6 November 2026.")
}

// Through a browser: with a current and an upcoming Cycle, the Cycle page opens on the
// current one, its pending Plan Proposal first, the two Cycles linked above its title,
// and the upcoming one's link opens it. On a phone the links stack, the rule between them
// as heavy as their box's, in forced colours too.
func TestBrowserShowsTheCyclePageWithACurrentAndAnUpcomingCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Rice bowls for Friday.")
	s.At("Thu 20:00")
	s.OpensCycle(saturday)

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/plan")
	b.SeesInTurn(t,
		"Current · Thu, Nov 5 – Fri, Nov 6",
		"Upcoming · Fri, Nov 6 – Sat, Nov 7",
		"Cycle · Thu, Nov 5 – Fri, Nov 6",
		"Plan Proposal",
		"Rice bowls for Friday.",
	)
	current := b.Locator("nav.seg-links [aria-current=true]")
	if err := playwright.NewPlaywrightAssertions().Locator(current).ToHaveText("Current · Thu, Nov 5 – Fri, Nov 6"); err != nil {
		t.Errorf("the Cycle page doesn't mark the current Cycle as shown: %v", err)
	}
	b.Shot(t, "cycle-current")

	if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Upcoming · Fri, Nov 6 – Sat, Nov 7"}).Click(); err != nil {
		t.Fatalf("follow the upcoming Cycle: %v", err)
	}
	b.IsAt(t, "/plan/cycles/2")
	b.SeesInTurn(t, "Cycle · Fri, Nov 6 – Sat, Nov 7", "TENTATIVE Delivery Fri, Nov 6, 10:00 am to 12:00 pm", "Plan the Cycle")
	b.Shot(t, "cycle-upcoming-linked")

	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatalf("size the page as a phone: %v", err)
	}
	rule, err := b.Evaluate(`() => {
		const [first, second] = document.querySelectorAll("nav.seg-links a");
		const below = second.querySelector("span");
		return below.getBoundingClientRect().top + below.clientTop - first.getBoundingClientRect().bottom;
	}`)
	if err != nil || fmt.Sprint(rule) != "2" {
		t.Errorf("on a phone the rule between the Cycle links is %vpx, want 2 (%v)", rule, err)
	}
	b.Shot(t, "cycle-links-phone")

	if err := b.EmulateMedia(playwright.PageEmulateMediaOptions{ForcedColors: playwright.ForcedColorsActive}); err != nil {
		t.Fatalf("force colours: %v", err)
	}
	if rule := inkBetweenCycleLinks(t, b); rule != 2 {
		t.Errorf("on a phone in forced colours the rule between the Cycle links is %dpx, want 2", rule)
	}
	b.Shot(t, "cycle-links-phone-forced-colours")
}

// inkBetweenCycleLinks is how many pixels of ink a line down from the first of the
// stacked Cycle links to the second crosses, clear of their words. It reads the screen,
// as forced colours can hide a rule whose box is still there.
func inkBetweenCycleLinks(t *testing.T, b *apptest.Browser) int {
	t.Helper()
	box, err := b.Locator("nav.seg-links a").First().BoundingBox()
	if err != nil || box == nil {
		t.Fatalf("find the first Cycle link: %v", err)
	}
	shot, err := b.Screenshot(playwright.PageScreenshotOptions{Clip: &playwright.Rect{X: box.X + 4, Y: box.Y + box.Height - 6, Width: 1, Height: 14}})
	if err != nil {
		t.Fatalf("take a picture of the Cycle links: %v", err)
	}
	picture, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatalf("read the picture of the Cycle links: %v", err)
	}
	ink := 0
	for y := picture.Bounds().Min.Y; y < picture.Bounds().Max.Y; y++ {
		if r, _, _, _ := picture.At(picture.Bounds().Min.X, y).RGBA(); r < 0x8000 {
			ink++
		}
	}
	return ink
}

// From 640px, where the Cycle links first stand side by side, a Stamp too long for that
// wraps them onto two lines, and the page doesn't scroll sideways, with the browser's
// default font size at 24px too.
func TestBrowserTheCycleLinksWrapWhereTheirStampDoesNotFit(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(twoDays)
	s.At("Mon 20:00")
	plansFriday(t, s, "Rice bowls for Friday.")

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/plan")
	b.SeesInTurn(t, "Upcoming · Thu, Nov 5 – Fri, Nov 6 PLAN PROPOSAL WAITING")
	for _, fontSize := range []string{"16px", "24px"} {
		// Every size is in rem, so the root's font size stands in for the
		// browser's default.
		if _, err := b.Evaluate(`size => { document.documentElement.style.fontSize = size }`, fontSize); err != nil {
			t.Fatalf("set the font size to %s: %v", fontSize, err)
		}
		for _, width := range []int{640, 700} {
			if err := b.SetViewportSize(width, 844); err != nil {
				t.Fatalf("size the page to %dpx: %v", width, err)
			}
			wrapped, err := b.Evaluate(`() => {
				const [first, second] = document.querySelectorAll("nav.seg-links a");
				return second.getBoundingClientRect().top >= first.getBoundingClientRect().bottom;
			}`)
			if err != nil || wrapped != true {
				t.Errorf("at %dpx with a %s font the Cycle links are on two lines: %v, want true (%v)", width, fontSize, wrapped, err)
			}
			if over, err := b.Evaluate(`document.documentElement.scrollWidth - innerWidth`); err != nil || fmt.Sprint(over) != "0" {
				t.Errorf("at %dpx with a %s font the page is %vpx wider than the window, want 0 (%v)", width, fontSize, over, err)
			}
			b.Shot(t, fmt.Sprintf("cycle-links-%d-%s", width, fontSize))
		}
	}
}
