// Package rulellm answers Runs without asking a model: our own rules work out each answer
// from the Run's prompt, at no cost. ADR 0025 says where it is used.
package rulellm

import (
	"context"
	"slices"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
)

// LLM plans a Cycle with no Plan from its Recipe Library, repairs one that has a Plan,
// drafts a ready-made Recipe when the User asks for another Plan, and reads a pasted
// recipe, submitting each through the Run's own tools. It keeps nothing between turns:
// each reads the Run's whole conversation.
type LLM struct {
	// Pause is before each turn of a planning Run.
	Pause time.Duration
	Story StoryPlan
}

func (m LLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	if !slices.ContainsFunc(req.Tools, func(t agent.ToolSpec) bool { return t.Name == "check_plan" }) {
		return readRecipe(req)
	}
	step, err := m.planningStep(req)
	if err != nil {
		step = fakellm.Fail(err)
	}
	return fakellm.New(step.Wait(m.Pause)).Send(ctx, req)
}
