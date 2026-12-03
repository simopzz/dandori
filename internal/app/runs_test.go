package app_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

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
	s.Sees("Reading a Recipe Going")
	s.Sees("The model asks Dandori submit_recipe")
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
	s.Sees("Reading a Recipe Succeeded")
	s.Sees("Parsed the lasagne.")
	s.Follows("Recipe Draft")
	draftHolds(t, s, map[string]string{"name": "Lasagne"})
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
		s.Sees("Reading a Recipe Cancelled")
		s.Sees("Ended: Cancelled")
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
		s.Sees("Lasagne for 4 Failed")
		s.Follows("Lasagne for 4")
		run := s.Page().Path
		s.Sees("Reading a Recipe Failed")
		s.Sees("Started claude-opus-5-5")
		s.Sees("Dandori stopped while it was going.")
		s.Sees("Ended: Failed")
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
	s.Sees("Runs Lasagne for 4 Going Reading a Recipe Tue, Nov 3 · 10:30 am Two eggs, boiled. Failed Reading a Recipe Tue, Nov 3 · 9:15 am")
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
	s.Sees("The model says Not a recipe.")
}

// In Italian, the Runs page says in Italian when each Run started, date and time apart.
func TestTheRunsPageInItalian(t *testing.T) {
	s := kitchenIn(t, "Italiano")
	s.Exec(t, `
		INSERT INTO run (user_id, kind, asked, started_at)
		SELECT id, 'parse', 'Lasagne per 4', '2026-11-03 10:30+01' FROM "user"`)
	s.Open("/runs")
	s.Sees("Lasagne per 4 In corso Lettura di una Ricetta Mar 3 Nov · 10:30")
}

// The Runs page names a Run by the first line of what it was given that isn't blank, cut
// with an ellipsis when it is long.
func TestTheRunsPageNamesARunByItsFirstLineCutWhenLong(t *testing.T) {
	s := kitchenWith(t)
	s.Model.Script(fakellm.Reply("Not a recipe."), fakellm.Reply("Not a recipe."))
	s.PastesRecipe(strings.Repeat("Pasta e fagioli ", 6))
	s.PastesRecipe("\n\n  Ragù\nSlow-cooked for hours.")

	s.Open("/runs")
	s.Sees("Ragù Failed")
	s.Sees("Pasta e fagioli Pasta e fagioli Pasta e fagioli Pasta e fagi… Failed")
}

// A Browser follows a parse Run's Trace live, as it goes, and once the Run succeeds goes
// to the Recipe Draft it left.
func TestBrowserARunsTraceStreamsLiveAndThePageGoesToItsRecipeDraft(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	b.SignUp(t, "ada@example.com")
	submit, reply := make(chan struct{}), make(chan struct{})
	r := submittedLasagne()
	r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // Ada has no rice
	h.Model.Script(fakellm.CallTool("submit_recipe", r).After(submit), fakellm.Reply("Parsed the lasagne.").After(reply))

	pastesInTheSheet(t, b, pastedLasagne)
	if err := b.WaitForURL("**/runs/*"); err != nil {
		t.Fatalf("pasting does not land on the Run's page: %v", err)
	}
	b.Sees(t, "Asking the model (turn 1)")
	if err := playwright.NewPlaywrightAssertions().Locator(b.GetByText("The model asks Dandori")).ToHaveCount(0); err != nil {
		t.Fatal(err)
	}

	close(submit)
	b.Sees(t, "The model asks Dandori")
	b.Sees(t, "Dandori answers")
	b.Shot(t, "run-live")

	close(reply)
	if err := b.WaitForURL("**/recipe-drafts/*"); err != nil {
		t.Fatalf("the Run's page does not go to its Recipe Draft: %v", err)
	}
	b.Sees(t, "Recipe Draft")
}
