package devmode

import (
	"context"
	"errors"
	"sync"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/db"
)

// Router lets planning still work after seeding: requests nothing was queued for go to
// the configured model.
type Router struct {
	configured agent.LLM

	mu     sync.Mutex
	queued map[string][]agent.LLM // by User id, each answering one request
}

// NewRouter's `configured` may be nil when the dev server has no model.
func NewRouter(configured agent.LLM) *Router {
	return &Router{configured: configured, queued: map[string][]agent.LLM{}}
}

// Queue's steps each answer one request of the User's.
func (r *Router) Queue(userID string, steps ...fakellm.Step) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range steps {
		r.queued[userID] = append(r.queued[userID], fakellm.New(s))
	}
}

func (r *Router) QueueModel(userID string, m agent.LLM, turns int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for range turns {
		r.queued[userID] = append(r.queued[userID], m)
	}
}

// Forget drops what a Run that ended early left queued, so the configured model answers
// the User's next Run.
func (r *Router) Forget(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.queued, userID)
}

func (r *Router) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	userID, _ := db.UserID(ctx)
	r.mu.Lock()
	var next agent.LLM
	if q := r.queued[userID]; len(q) > 0 {
		next, r.queued[userID] = q[0], q[1:]
	}
	r.mu.Unlock()
	if next != nil {
		return next.Send(ctx, req)
	}
	if r.configured == nil {
		return agent.Response{}, errors.New("the dev server has no model: set DANDORI_DEMO_LLM or ANTHROPIC_API_KEY")
	}
	return r.configured.Send(ctx, req)
}
