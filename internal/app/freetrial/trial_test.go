//go:build freetrial

// Package freetrial is a PROTOTYPE for #693, never to be merged: does a free model make
// Plans good enough to show? It plays the dev seed's story, then starts the Runs a demo's
// visitor would, answered by the model in TRIAL_MODEL, or by the seed's scripted planner.
package freetrial

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/chatproto"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// scripted answers as the seed's planner does.
type scripted struct{}

func (scripted) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	steps := devmode.PlanningTurns("The scripted planner's summary.", 1, "")
	return fakellm.New(steps[min(len(req.Messages)/2, len(steps)-1)]).Send(ctx, req)
}

var left atomic.Int64

func TestMain(m *testing.M) {
	n, _ := strconv.Atoi(os.Getenv("TRIAL_REQUESTS"))
	left.Store(int64(n))
	os.Exit(m.Run())
}

func TestFreeModel(t *testing.T) {
	model := os.Getenv("TRIAL_MODEL")
	for _, c := range []struct {
		name  string
		who   devmode.CastMember
		start func(t *testing.T, s *apptest.Scenario)
	}{
		// The visitor rejects the pending Plan Proposal of next week with a note.
		{"reject-en", devmode.Regular, rejects("More fish, and something new for one dinner.")},
		{"reject-it", devmode.Italian, rejects("Più pesce, e qualcosa di nuovo per una cena.")},
		// The visitor logs a Meal Out at Friday's dinner and plans the week around it.
		{"mealout-en", devmode.Regular, goesOut},
		{"mealout-it", devmode.Italian, goesOut},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(os.Getenv("TRIAL_OUT"), strings.NewReplacer("/", "_", ":", "_").Replace(model)+os.Getenv("TRIAL_EFFORT"), c.name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			llm := &chatproto.LLM{URL: "https://openrouter.ai/api/v1/chat/completions", Key: os.Getenv("OPENROUTER_API_KEY"), Dir: dir, Left: &left, Patience: 20 * time.Minute}
			var answers agent.LLM = llm
			if model == "scripted" {
				answers = scripted{}
			}
			loc, err := time.LoadLocation(clock.DefaultZone)
			if err != nil {
				t.Fatal(err)
			}
			router := devmode.NewRouter(answers)
			s := apptest.NewScenario(t, apptest.WithClockAt(devmode.StoryStart(loc)), apptest.WithConfig(func(c *app.Config) {
				c.Runs = runs.Config{LLM: router, Model: model} // the app's own retries and waits
			}))
			devmode.InviteCast(s.Auth.FakeAuth)
			if err := devmode.PlayStory(t.Context(), devmode.Stage{App: s.Handler(), Clock: s.Clock, Auth: s.Auth.FakeAuth, Model: router, Reader: recipes.DemoLLM{}, Settle: s.Settle}); err != nil {
				t.Fatal(err)
			}
			s.SignsIn(c.who.Email)
			wall := clock.Real(loc) // how long the Run takes, not the app's time
			began := wall.Now()
			c.start(t, s)
			if !strings.HasPrefix(s.Page().Path, "/runs/") {
				t.Fatalf("no Run started: at %s\n%s", s.Page().Path, apptest.Text(s.Page().Body))
			}
			run := strings.TrimPrefix(s.Page().Path, "/runs/")
			// Not Settle: the story's stress User leaves a Run going for good.
			for status := "going"; status == "going"; time.Sleep(200 * time.Millisecond) {
				s.Scan(t, &status, `SELECT status FROM run WHERE id = $1::bigint`, run)
			}
			took := wall.Now().Sub(began)

			var doc []byte
			s.Scan(t, &doc, resultSQL, run)
			out := map[string]any{}
			if err := json.Unmarshal(doc, &out); err != nil {
				t.Fatal(err)
			}
			out["seconds"], out["calls"] = took.Seconds(), llm.Calls
			doc, _ = json.MarshalIndent(out, "", " ")
			if err := os.WriteFile(filepath.Join(dir, "result.json"), doc, 0o644); err != nil {
				t.Fatal(err)
			}
			fmt.Printf("%s %s: %v in %.0fs, %d requests, %d left\n", model, c.name, out["status"], took.Seconds(), len(llm.Calls), left.Load())
		})
	}
}

func rejects(note string) func(*testing.T, *apptest.Scenario) {
	return func(t *testing.T, s *apptest.Scenario) {
		s.Open(upcoming(t, s))
		s.RejectsPlanProposal(note)
	}
}

func goesOut(t *testing.T, s *apptest.Scenario) {
	s.Open("/plan/slots/2026-11-27/dinner/deviation")
	s.Submits("log-meal-out")
	s.Submits("plan-around-it")
}

// upcoming is the page of the User's last Cycle, whose Plan Proposal is pending.
func upcoming(t *testing.T, s *apptest.Scenario) string {
	var id int64
	s.Scan(t, &id, `SELECT max(c.id) FROM cycle c JOIN "user" u ON u.id = c.user_id WHERE u.email = $1`, whoIs(t, s))
	return fmt.Sprintf("/plan/cycles/%d", id)
}

func whoIs(t *testing.T, s *apptest.Scenario) string {
	s.Open("/profile")
	for _, m := range devmode.Cast {
		if strings.Contains(s.Page().Body, m.Email) {
			return m.Email
		}
	}
	t.Fatal("the Profile names nobody of the cast")
	return ""
}

const resultSQL = `
SELECT jsonb_build_object(
	'status', r.status,
	'summary', coalesce(pp.summary, ''),
	'misses', coalesce(pp.misses, '[]'),
	'days', coalesce(pp.days, '[]'),
	'recipe_drafts', coalesce(to_jsonb(pp.recipe_draft_names), '[]'),
	'trace', (SELECT jsonb_agg(te.data || jsonb_build_object('kind', te.kind) ORDER BY te.seq) FROM trace_event te WHERE te.run_id = r.id)
)
FROM run r LEFT JOIN plan_proposal pp ON pp.run_id = r.id
WHERE r.id = $1::bigint`
