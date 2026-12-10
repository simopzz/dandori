package devmode_test

import (
	"context"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/devmode"
)

// said is the text of the turn `r` answers the request of the User `ctx` carries with.
func said(t *testing.T, r *devmode.Router, ctx context.Context) string {
	t.Helper()
	resp, err := r.Send(ctx, agent.Request{})
	if err != nil {
		t.Fatalf("the router failed: %v", err)
	}
	return resp.Content[0].Text
}

// The turns queued for a User answer that User's requests first, in order; once they are
// spent, and for every other User, the configured model answers.
func TestTheRouterAnswersWithTheTurnsQueuedForTheUserFirst(t *testing.T) {
	configured := fakellm.New(fakellm.Reply("configured 1"), fakellm.Reply("configured 2"))
	r := devmode.NewRouter(configured)
	r.Queue("ada", fakellm.Reply("queued 1"), fakellm.Reply("queued 2"))
	ada := db.WithUser(context.Background(), "ada")
	bob := db.WithUser(context.Background(), "bob")

	if got := said(t, r, ada); got != "queued 1" {
		t.Errorf("ada's first turn is %q, want the first queued", got)
	}
	if got := said(t, r, bob); got != "configured 1" {
		t.Errorf("bob's turn is %q, want the configured model's", got)
	}
	if got := said(t, r, ada); got != "queued 2" {
		t.Errorf("ada's second turn is %q, want the second queued", got)
	}
	if got := said(t, r, ada); got != "configured 2" {
		t.Errorf("ada's third turn is %q, want the configured model's once the queue is spent", got)
	}
}

// Without a configured model, a request nothing was queued for fails.
func TestTheRouterFailsWithoutAModel(t *testing.T) {
	r := devmode.NewRouter(nil)
	if _, err := r.Send(db.WithUser(context.Background(), "ada"), agent.Request{}); err == nil {
		t.Error("the router answered with no model and nothing queued")
	}
}
