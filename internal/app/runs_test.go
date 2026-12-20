package app_test

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// asksAgain is the model asked a second time, closing `asked`, then answered by `next`:
// by then the Run's Trace holds what submit_recipe answered.
func asksAgain(asked chan struct{}, next fakellm.Step) fakellm.Step {
	return fakellm.Then(func(agent.Request) fakellm.Step {
		close(asked)
		return next
	})
}

// Without JavaScript, a Run's page shows its Trace so far and a link to see it further
// along; once the Run has succeeded, the link to the Recipe Draft it left.
func TestARunsPageWithoutJavaScriptShowsItsTraceSoFarAndALink(t *testing.T) {
	s := kitchenWith(t, rice)
	asked, release := make(chan struct{}), make(chan struct{})
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), asksAgain(asked, fakellm.Reply("Parsed the lasagne.").After(release)))
	s.StartsPastingRecipe(pastedLasagne)
	run := s.Page().Path

	<-asked
	s.Open(run)
	s.Sees("Lasagne for 4 Status Going")
	s.Sees("Here is the Recipe: Lasagne")
	s.Sees("4 Portions, 30 min active.")
	s.Sees("The model is working")
	s.Follows("See how it's going")
	if s.Page().Path != run {
		t.Errorf("the link to see the Run further along leads to %s, want %s", s.Page().Path, run)
	}

	close(release)
	s.Settle()
	if logged := s.Logged(); !strings.Contains(logged, "a Run ended") || !strings.Contains(logged, "status=succeeded") {
		t.Errorf("the app doesn't log the Run's end:\n%s", logged)
	}
	s.Follows("See how it's going")
	s.Sees("Status Succeeded")
	s.Sees("Parsed the lasagne.")
	s.Follows("Recipe Draft")
	draftHolds(t, s, map[string]string{"name": "Lasagne"})
}

// The model thinks before it answers, for two and a half minutes: the Run's page keeps
// what it thought, folded under how long that took, before what it went on to do.
func TestARunKeepsWhatTheModelThoughtFoldedUnderHowLongItTook(t *testing.T) {
	s := kitchenWith(t, rice)
	asked, release := make(chan struct{}), make(chan struct{})
	s.Model.Script(
		asksAgain(asked, fakellm.CallTool("submit_recipe", submittedLasagne()).
			Thinks("**Reading the recipe**\n\n", "Four portions of lasagne.").After(release)),
		fakellm.Reply("Parsed the lasagne."))
	s.StartsPastingRecipe(pastedLasagne)
	run := s.Page().Path
	<-asked
	s.Clock.Set(s.Clock.Now().Add(2*time.Minute + 28*time.Second))
	close(release)
	s.Settle()

	s.Open(run)
	s.Sees("Thought for 2:28 Reading the recipe Four portions of lasagne. The model Here is the Recipe: Lasagne")
}

// A Run that fails while the model thinks still keeps what it thought, each attempt's.
func TestARunThatFailsWhileTheModelThinksKeepsWhatItThought(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(
		fakellm.Overloaded().Thinks("Four portions."),
		fakellm.Fail(errors.New("the model is unreachable")).Thinks("Four portions, ", "of lasagne."))
	s.PastesRecipe(pastedLasagne)

	s.Sees("Thought for 0:00 Four portions. Asking the model again")
	s.Sees("Thought for 0:00 Four portions, of lasagne. Asking the model failed: the model is unreachable")
}

// Cancelling a Run going ends it as cancelled, and the Recipe Draft its model had already
// submitted is never shown: a Recipe Draft is only a succeeded Run's. Cancelling it again
// lands on its page as before.
func TestCancellingARunEndsItCancelledWithNoRecipeDraft(t *testing.T) {
	s := kitchenWith(t, rice)
	asked := make(chan struct{})
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), asksAgain(asked, fakellm.Hang()))
	s.StartsPastingRecipe(pastedLasagne)
	run := s.Page().Path
	<-asked
	s.Open(run)

	cancel := apptest.Form(t, s.Page().Body, "cancel-run")
	for range 2 {
		s.CancelsRun(cancel)
		if res := s.Page(); res.StatusCode != http.StatusOK || res.Path != run {
			t.Fatalf("cancelling the Run = %d at %s, want its page %s", res.StatusCode, res.Path, run)
		}
		// The page cancelling lands on already tells the end: Cancel waits for the Run.
		s.Sees("Status Cancelled")
		s.Sees("Cancelled Ended at 12:00 am")
		if body := s.Page().Body; strings.Contains(body, `href="/recipe-drafts/`) || strings.Contains(body, "Dandori stopped") {
			t.Errorf("a cancelled Run's page links a Recipe Draft or shows a failure:\n%s", apptest.Text(body))
		}
	}
	if strings.Contains(s.Page().Body, `id="cancel-run"`) {
		t.Errorf("a cancelled Run is still offered for cancelling")
	}

	s.Open("/recipes")
	if shown := apptest.Text(s.Page().Body); strings.Contains(shown, "Lasagne") {
		t.Errorf("the Recipe Library shows a cancelled Run's Recipe Draft:\n%s", shown)
	}
	var id int64
	s.Scan(t, &id, `SELECT id FROM recipe_draft`)
	if res := s.Get(t, fmt.Sprintf("/recipe-drafts/%d", id)); res.StatusCode != http.StatusNotFound {
		t.Errorf("a cancelled Run's Recipe Draft opened with %d, want 404", res.StatusCode)
	}
}

// A Run a crash left going, for every User, is failed once Dandori starts: its page says
// Dandori stopped while it was going, offers no Cancel, and its stream ends at once.
func TestARunACrashLeftGoingIsFailedOnceDandoriStarts(t *testing.T) {
	s := kitchenWith(t)
	s.Invite("bob@example.com")
	s.SwitchesTo("bob@example.com")
	s.ChoosesLanguage("English")
	s.Exec(t, `
		WITH r AS (
			INSERT INTO run (user_id, kind, asked, started_at)
			SELECT id, 'parse', 'Lasagne for 4', '2026-11-02 00:00+01' FROM "user" RETURNING id, user_id)
		INSERT INTO trace_event (run_id, seq, user_id, at, kind, data)
		SELECT id, 1, user_id, '2026-11-02 00:00+01', 'started', '{"model": "claude-opus-5-5"}' FROM r`)

	s.Restarts()
	for _, email := range []string{"bob@example.com", "ada@example.com"} {
		s.SwitchesTo(email)
		s.Open("/runs")
		s.Sees("Lasagne for 4 Reading a Recipe Failed")
		s.Follows("Lasagne for 4")
		run := s.Page().Path
		s.Sees("Lasagne for 4 Status Failed")
		s.Sees("Model claude-opus-5-5")
		s.Sees("Dandori stopped while it was going. Failed Ended at 12:00 am")
		if strings.Contains(s.Page().Body, `id="cancel-run"`) {
			t.Errorf("%s's Run a crash left is offered for cancelling", email)
		}
		if stream := s.Get(t, run+"/events").Body; !strings.Contains(stream, "event: end\ndata: failed") {
			t.Errorf("%s's Run's stream doesn't end:\n%s", email, stream)
		}
	}
}

// The Runs page, which the navigation reaches, lists the User's Runs newest first, each
// named by the first line of what it was given, with its status, kind and when it
// started, and opening its Trace while it goes and after it ends.
func TestTheRunsPageListsTheUsersRunsNewestFirst(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.Reply("Not a recipe."), fakellm.Hang())
	s.At("Tue 09:15")
	s.PastesRecipe("Two eggs, boiled.")
	ended := s.Page().Path
	s.At("Tue 10:30")
	s.StartsPastingRecipe(pastedLasagne)
	going := s.Page().Path

	s.Open("/")
	s.Follows("Runs")
	s.Sees("Tue, Nov 3 · 10:30 am Lasagne for 4 Reading a Recipe Going Tue, Nov 3 · 9:15 am Two eggs, boiled. Reading a Recipe Failed")
	s.Follows("Lasagne for 4")
	if s.Page().Path != going {
		t.Errorf("the newest Run opens %s, want %s", s.Page().Path, going)
	}
	s.Sees("Started")

	s.Open("/runs")
	s.Follows("Two eggs, boiled.")
	if s.Page().Path != ended {
		t.Errorf("the ended Run opens %s, want %s", s.Page().Path, ended)
	}
	s.Sees("Failed")
	s.Sees("The model Not a recipe.")
}

// In Italian, the Runs page says in Italian when each Run started, date and time apart.
func TestTheRunsPageInItalian(t *testing.T) {
	s := kitchenIn(t, "Italiano")
	s.Exec(t, `
		INSERT INTO run (user_id, kind, asked, started_at)
		SELECT id, 'parse', 'Lasagne per 4', '2026-11-03 10:30+01' FROM "user"`)
	s.Open("/runs")
	s.Sees("Mar 3 Nov · 10:30 Lasagne per 4 Lettura di una Ricetta In corso")
}

// The Runs page names a Run by the first line of what it was given that isn't blank, cut
// with an ellipsis when it is long.
func TestTheRunsPageNamesARunByItsFirstLineCutWhenLong(t *testing.T) {
	s := kitchenWith(t)
	s.Model.Script(fakellm.Reply("Not a recipe."), fakellm.Reply("Not a recipe."))
	s.PastesRecipe(strings.Repeat("Pasta e fagioli ", 6))
	s.PastesRecipe("\n\n  Ragù\nSlow-cooked for hours.")

	s.Open("/runs")
	s.Sees("Ragù Reading a Recipe Failed")
	s.Sees("Pasta e fagioli Pasta e fagioli Pasta e fagioli Pasta e fagi… Reading a Recipe Failed")
}

// Ada reads what the model sent, under a long paragraph, as the Run ends: the page stays
// where Ada was, with the fold still open and focused, and offers the Recipe Draft at its
// end. At 1280px "In this Run" arrives beside the conversation, which must not rewrap.
func TestBrowserARunThatEndsKeepsTheReadersPlaceAndOffersItsRecipeDraft(t *testing.T) {
	for _, width := range []int{390, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			runEndsAsAdaReads(t, width)
		})
	}
}

func runEndsAsAdaReads(t *testing.T, width int) {
	t.Helper()
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	if err := b.SetViewportSize(width, 500); err != nil {
		t.Fatalf("size the page: %v", err)
	}
	b.SignUp(t, "ada@example.com")
	submit, reply := make(chan struct{}), make(chan struct{})
	r := submittedLasagne()
	r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // Ada has no rice
	reading := strings.Repeat("The quantities are for four, and the oven time is as written. ", 12)
	h.Model.Script(fakellm.CallTools(reading, fakellm.Call{Tool: "submit_recipe", Input: r}).After(submit), fakellm.Reply("Parsed the lasagne.").After(reply))

	pastesInTheSheet(t, b, pastedLasagne)
	b.LandsAt(t, regexp.MustCompile(`/runs/[^/]+$`))
	run := b.URL()
	b.Sees(t, "Read this recipe.")
	b.Sees(t, "The model is working")
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(b.GetByText("Here is the Recipe:")).ToHaveCount(0); err != nil {
		t.Fatal(err)
	}

	close(submit)
	b.Sees(t, "Here is the Recipe: Lasagne, 4 Portions, 30 min active.")
	b.Sees(t, "Saved as a Recipe Draft for you to check.")
	b.Shot(t, fmt.Sprintf("run-live-%d", width))
	// It is there, empty, before the Run ends: a screen reader hears only what changes
	// in it.
	offer := b.Locator(".conversation [role=status]")
	if err := expect.Locator(offer).ToHaveText(""); err != nil {
		t.Fatal(err)
	}
	b.Opens(t, "Details")
	if _, err := b.Evaluate(`document.activeElement.scrollIntoView({block: "center"})`); err != nil {
		t.Fatal(err)
	}
	const place = `document.querySelector(".say-model summary").getBoundingClientRect().top`
	before := measure(t, b, place)

	close(reply)
	if err := expect.Locator(offer).ToContainText("The Recipe is ready to check."); err != nil {
		t.Fatal(err)
	}
	b.Sees(t, "Parsed the lasagne.")
	if b.URL() != run {
		t.Errorf("the Run's page goes to %s as it ends, want it to stay on %s", b.URL(), run)
	}
	if after := measure(t, b, place); math.Abs(after-before) > 1 {
		t.Errorf("what Ada was reading moves from %vpx to %vpx as the Run ends", before, after)
	}
	if kept, err := b.Evaluate(`document.activeElement.matches(".say-model details[open] > summary")`); err != nil || kept != true {
		t.Errorf("the fold Ada opened isn't open and focused once the Run ends (%v)", err)
	}
	if err := expect.Locator(b.Locator("#run-live, #cancel-run")).ToHaveCount(0); err != nil {
		t.Error(err)
	}
	if err := offer.ScrollIntoViewIfNeeded(); err != nil {
		t.Fatal(err)
	}
	b.Shot(t, fmt.Sprintf("run-ended-%d", width))

	if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Check the Recipe"}).Click(); err != nil {
		t.Fatal(err)
	}
	b.LandsAt(t, regexp.MustCompile(`/recipe-drafts/[^/]+$`))
	b.Sees(t, "Recipe Draft")
}

func TestAParseRunOffersItsRecipeDraftWhileItWaits(t *testing.T) {
	for _, l := range []struct{ language, line, button, draft, discard string }{
		{"English", "The Recipe is ready to check.", "Check the Recipe", "a Recipe Draft", "Discard"},
		{"Italiano", "La Ricetta è pronta da controllare.", "Controlla la Ricetta", "una Bozza di Ricetta", "Scarta"},
	} {
		t.Run(l.language, func(t *testing.T) {
			s := kitchenIn(t, l.language)
			r := submittedLasagne()
			r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // no rice in the kitchen
			s.Model.Script(fakellm.CallTool("submit_recipe", r), fakellm.Reply("Done."))
			s.PastesRecipe(pastedLasagne)
			run := s.Page().Path
			s.Sees(l.line + " " + l.button)

			s.Follows(l.button)
			draftHolds(t, s, map[string]string{"name": "Lasagne"})
			s.Follows(l.discard)
			s.Submits("remove-step")
			s.Open(run)
			s.Sees(l.draft)
			s.DoesNotSee(l.line)
			s.DoesNotSee(l.button)
		})
	}
}

func TestAFailedRunOffersNothingToCheck(t *testing.T) {
	s := kitchenWith(t)
	s.Model.Script(fakellm.Reply("Not a recipe."))
	s.PastesRecipe(pastedLasagne)
	s.Sees("Status Failed")
	s.DoesNotSee("ready to check")
}

func TestAPlanningRunOffersItsPlanProposalUntilItIsDecided(t *testing.T) {
	const line, button = "The new Plan is ready for you to decide.", "See the Plan Proposal"
	for _, decision := range []string{"approve", "reject"} {
		t.Run(decision, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			plansMisoSalmon(t, s)
			run := s.Page().Path
			s.Sees(line + " " + button)

			s.Follows(button)
			s.IsAt("/plan/cycles/1")
			s.Submits(decision)
			s.Open(run)
			s.Sees("It made a Plan Proposal")
			s.DoesNotSee(line)
			s.DoesNotSee(button)
		})
	}
}

func TestAPlanningRunOffersItsPlanProposalInItalian(t *testing.T) {
	s := plannerOf(t, "ada@example.com")
	s.Open("/profile")
	s.ChangesLanguage("Italiano")
	stockKitchen(s)
	s.DraftsPlan(fridayPlan, "Riso per venerdì.")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "18:00", DeliveryTo: "20:00", Ends: "06/11/2026"})
	s.PlansCycle()
	s.Sees("Il nuovo Piano è pronto: decidi tu. Vedi la Proposta di Piano")
}

// The Cycle of Thu, Nov 5 – Fri, Nov 6 closes as the next one's Delivery arrives, with
// its Plan Proposal never decided: that rejects it, and no page is left to decide it on.
func TestAPlanningRunOfAClosedCycleOffersNoPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansMisoSalmon(t, s)
	run := s.Page().Path
	s.At("2026-11-06 10:00")
	s.OpensCycle(closesWeekend)
	s.At("2026-11-07 13:00")
	s.Open(run)
	s.Sees("It made a Plan Proposal Rejected")
	s.DoesNotSee("See the Plan Proposal")
}

// Ada pastes a recipe the model thinks over for a minute and a half without a word more,
// and opens its Run's page again meanwhile.
func TestBrowserTheModelsThinkingShowsInPlaceThenFolds(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	b.SignUp(t, "ada@example.com")
	answer := make(chan struct{})
	r := submittedLasagne()
	r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // Ada has no rice
	h.Model.Script(
		fakellm.CallTool("submit_recipe", r).Thinks("**Reading the recipe**\n\n", "Four portions of lasagne.").After(answer),
		fakellm.Reply("Parsed the lasagne.").After(make(chan struct{})))

	pastesInTheSheet(t, b, pastedLasagne)
	b.LandsAt(t, regexp.MustCompile(`/runs/[^/]+$`))
	expect := playwright.NewPlaywrightAssertions()
	live, log := b.Locator("#run-thought"), b.Locator(".conversation-lines")
	if err := expect.Locator(live).ToHaveText("Four portions of lasagne."); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(b.Locator("#run-live")).ToContainText("The model is working · thinking · 0:0"); err != nil {
		t.Fatal(err)
	}
	// It ticks each second from when the model was last heard from.
	if err := expect.Locator(b.Locator("#run-live")).ToContainText(regexp.MustCompile(`thinking · 0:0[2-9], last word [2-9] s ago`)); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(log).Not().ToContainText("Four portions"); err != nil {
		t.Fatal(err)
	}
	b.Shot(t, "run-thinking")
	h.Clock.Set(h.Clock.Now().Add(95 * time.Second))
	again, err := b.Context().NewPage()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.Goto(b.URL()); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(again.Locator("#run-thought")).ToHaveText("Four portions of lasagne."); err != nil {
		t.Fatal(err)
	}
	// Its clock goes on from the server's, and fails nothing.
	quiet := regexp.MustCompile(`thinking · 1:3\d\. Nothing from the model for 1:3\d: it may still be working`)
	if err := expect.Locator(again.Locator("#run-live")).ToContainText(quiet); err != nil {
		t.Fatal(err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}

	close(answer)
	if err := expect.Locator(log.Locator(".say-thought")).ToContainText("Thought for 1:35"); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(live).ToBeEmpty(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(b.Locator("#run-live")).ToContainText("waiting for the model · 0:00, nothing from it yet"); err != nil {
		t.Fatal(err)
	}
	b.Sees(t, "Saved as a Recipe Draft for you to check.")
	b.Shot(t, "run-thought-folded")
}

// Ada leaves a Run's page by a boosted link while the Run goes on: its live line's clock
// stops with it.
func TestBrowserLeavingARunsPageStopsItsLiveClock(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	// Counts the one-second timers running, across boosted swaps, which keep the window.
	if err := b.AddInitScript(playwright.Script{Content: playwright.String(`
		window.secondTimers = new Set();
		const set = window.setInterval, clear = window.clearInterval;
		window.setInterval = (fn, ms, ...rest) => {
			const id = set(fn, ms, ...rest);
			if (ms === 1000) secondTimers.add(id);
			return id;
		};
		window.clearInterval = (id) => { secondTimers.delete(id); clear(id); };`)}); err != nil {
		t.Fatal(err)
	}
	b.SignUp(t, "ada@example.com")
	h.Model.Script(fakellm.Reply("Not a recipe.").After(make(chan struct{})))

	pastesInTheSheet(t, b, pastedLasagne)
	b.LandsAt(t, regexp.MustCompile(`/runs/[^/]+$`))
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("#run-live")).ToContainText("The model is working · "); err != nil {
		t.Fatal(err)
	}
	if n, err := b.Evaluate(`secondTimers.size`); err != nil || n != 1 {
		t.Fatalf("on the Run's page %v one-second timers run, want 1: %v", n, err)
	}

	if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Profile"}).Click(); err != nil {
		t.Fatal(err)
	}
	b.IsAt(t, "/profile")
	if n, err := b.Evaluate(`secondTimers.size`); err != nil || n != 0 {
		t.Fatalf("after leaving the Run's page %v one-second timers run, want none: %v", n, err)
	}
}

// A planning Run's page tells its exchanges with the model in plain words, each answer
// stamped: a Recipe drafted, a draft Plan breaking hard rules, one checked, then stored,
// which its Technical details count. Its facts say it made a Plan Proposal, waiting, and
// its Recipe Draft, linked while it waits; once the Plan Proposal is approved, both say
// so, the Recipe Draft named alone.
func TestAPlanningRunsPageTellsItsConversationAndWhatItMade(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(
		fakellm.CallTool("draft_recipe", misoSalmon()),
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", brokenDraftPlan(t, req)) }),
		fakellm.Then(func(req agent.Request) fakellm.Step {
			return fakellm.CallTool("check_plan", fridayDinnerDraftPlan(t, req, -1))
		}),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 2}),
		fakellm.Reply("Miso salmon for Friday's dinner."),
	)
	s.OpensCycle(friday)
	s.PlansCycle()
	run := s.Page().Path

	s.Sees("Planning the Cycle of Thu, Nov 5 – Fri, Nov 6")
	s.Sees("Status Succeeded")
	s.Sees("It made a Plan Proposal Waiting for you and a Recipe Draft: Miso salmon")
	s.Sees("Tool calls draft_recipe × 1 (1 Drafted), check_plan × 2 (1 Breaks rules, 1 Checked), submit_plan × 1 (1 Stored)")
	s.Sees("Plan this Cycle. I sent your Profile, your Targets, your Recipe Library and what the kitchen will hold when the Delivery comes.")
	s.Sees("Draft a new Recipe: Miso salmon")
	s.Sees("2 Portions, 15 min active.")
	s.Sees("Drafted Saved as a Recipe Draft.")
	s.Sees("Check this draft Plan: 2 Prep Sessions on Fri, Nov 6.")
	s.Sees("Breaks rules Draft Plan 1 breaks")
	s.Sees("Checked Draft Plan 2 keeps every hard rule")
	s.Sees("Make draft Plan 2 the Plan Proposal.")
	s.Sees("Stored Stored as your Plan Proposal.")
	s.Sees("In this Run A Plan Proposal Waiting for you A Recipe Draft Miso salmon")
	if got := apptest.Link(t, s.Page().Body, "Miso salmon"); !strings.HasPrefix(got, "/plan/drafts/") {
		t.Errorf("the Run's Recipe Draft links to %q, want its page while it waits", got)
	}
	if got := apptest.Link(t, s.Page().Body, "a Plan Proposal"); got != "/plan/cycles/1" {
		t.Errorf("the Run's Plan Proposal links to %q, want its Cycle", got)
	}

	s.Open("/plan")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Open(run)
	s.Sees("It made a Plan Proposal Approved and a Recipe Draft: Miso salmon")
	s.Sees("In this Run A Plan Proposal Approved A Recipe Draft Miso salmon")
	if strings.Contains(s.Page().Body, `href="/plan/drafts/`) {
		t.Errorf("an approved Plan Proposal's Run still links its Recipe Draft")
	}
}

// A rejected Plan Proposal's Run names its Recipe Drafts, which no longer open, without
// linking them.
func TestARejectedPlanProposalsRunNamesItsRecipeDraftsUnlinked(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansMisoSalmon(t, s)
	run := s.Page().Path

	s.Open("/plan")
	s.Submits("reject")
	s.SeesNotice("Plan Proposal rejected.")
	s.Open(run)
	s.Sees("It made a Plan Proposal Rejected and a Recipe Draft: Miso salmon")
	if strings.Contains(s.Page().Body, `href="/plan/drafts/`) {
		t.Errorf("a rejected Plan Proposal's Run still links its Recipe Draft")
	}
	s.Open("/runs")
	if strings.Contains(s.Page().Body, `href="/plan/drafts/`) {
		t.Errorf("the Runs page links a rejected Plan Proposal's Recipe Draft")
	}
}

// A planning Run whose Cycle was dropped is titled by its kind, a Message, never by what
// it asked the model, which is in English.
func TestAPlanningRunOfADroppedCycleIsTitledByItsKind(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	release := make(chan struct{})
	s.Model.Script(fakellm.Reply("Friday.").After(release))
	s.OpensCycle(friday)
	s.StartsPlanning()
	run := s.Page().Path
	s.DropsCycle()
	close(release)
	s.Settle()

	s.Open(run)
	if !strings.Contains(s.Page().Body, "<title>Planning a Cycle · Dandori</title>") {
		t.Errorf("the dropped Cycle's planning Run is not titled Planning a Cycle:\n%s", s.Page().Body)
	}
	s.Open("/runs")
	s.Sees("12:00 am Planning a Cycle Cancelled") // its kind not said again under its title
}

// The Runs page searches its Runs by Recipe or Cycle, as the User types, and by kind;
// without htmx a search opens the page searched.
func TestTheRunsPageSearchesByRecipeOrCycleAndByKind(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Friday.")
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Parsed the lasagne."))
	s.PastesRecipe(pastedLasagne)
	s.Model.Script(fakellm.Reply("Not a recipe."))
	s.PastesRecipe("Two eggs, boiled.")

	s.Open("/runs")
	s.Sees("Lasagne Reading a Recipe Made a Recipe Draft Succeeded")
	s.Sees("Planning the Cycle of Thu, Nov 5 – Fri, Nov 6 Planning a Cycle Made a Plan Proposal Succeeded")

	list := s.HTMXGet(t, "/runs/list?q=lasagne")
	if shown := apptest.Text(list.Body); strings.Contains(list.Body, "<html") || !strings.Contains(shown, "Lasagne") ||
		strings.Contains(shown, "Two eggs") || strings.Contains(shown, "Planning the Cycle") {
		t.Errorf("searching the Runs for lasagne swaps in:\n%s", shown)
	}
	// The choice of kinds is swapped with the list, so choosing one keeps the search.
	if got := apptest.Link(t, list.Body, "Reading a Recipe"); got != "/runs?kind=parse&q=lasagne" {
		t.Errorf("after searching for lasagne, the kind filter links parse Runs as %q", got)
	}
	s.Open("/runs?q=nov+5")
	s.Sees("Planning the Cycle of Thu, Nov 5 – Fri, Nov 6")
	s.DoesNotSee("Lasagne")
	s.Open("/runs?kind=parse")
	s.Sees("Lasagne")
	s.Sees("Two eggs, boiled.")
	s.DoesNotSee("Planning the Cycle")
	if got := apptest.Link(t, s.Page().Body, "Planning a Cycle"); got != "/runs?kind=planning" {
		t.Errorf("the kind filter links planning Runs as %q", got)
	}
	s.Open("/runs?q=ragù")
	s.Sees("No Run matches.")
}
