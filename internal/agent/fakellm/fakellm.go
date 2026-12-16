// Package fakellm is a scripted LLM, for tests: each request to the model is answered by
// the next scripted Step, so a Run goes the same way every time.
package fakellm

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/simopzz/dandori/internal/agent"
)

// It is safe to script more steps while a Run is using LLM.
type LLM struct {
	mu       sync.Mutex
	steps    []Step
	requests []agent.Request
	toolUses int
	asked    chan struct{} // closed once a request takes the last step scripted
}

func New(steps ...Step) *LLM { return &LLM{steps: steps} }

func (f *LLM) Script(steps ...Step) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, steps...)
}

func (f *LLM) Requests() []agent.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

// RequestsOnceScripted waits until one request has taken each step scripted: a Run asks
// its model after the request that started it has been answered. After five seconds it
// returns those sent so far.
func (f *LLM) RequestsOnceScripted() []agent.Request {
	f.mu.Lock()
	if len(f.steps) > 0 && f.asked == nil {
		f.asked = make(chan struct{})
	}
	asked := f.asked
	f.mu.Unlock()
	if asked != nil {
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
		}
	}
	return f.Requests()
}

type Step struct {
	then   func(req agent.Request) Step
	turn   func(f *LLM) agent.Response
	err    error
	hang   bool
	after  <-chan struct{}
	wait   time.Duration
	thinks []string
}

func Reply(text string) Step {
	return Step{turn: func(*LLM) agent.Response {
		return agent.Response{
			StopReason: agent.StopEndTurn,
			Content:    []agent.Block{{Type: agent.BlockText, Text: text}},
		}
	}}
}

type Call struct {
	Tool  string
	Input any
}

// CallTools says `text` first if it isn't empty.
func CallTools(text string, calls ...Call) Step {
	return Step{turn: func(f *LLM) agent.Response {
		var content []agent.Block
		if text != "" {
			content = append(content, agent.Block{Type: agent.BlockText, Text: text})
		}
		for _, c := range calls {
			input, err := json.Marshal(c.Input)
			if err != nil {
				panic(fmt.Sprintf("fakellm: tool input for %s: %v", c.Tool, err))
			}
			f.toolUses++
			content = append(content, agent.Block{
				Type:      agent.BlockToolUse,
				ToolUseID: fmt.Sprintf("toolu_%d", f.toolUses),
				ToolName:  c.Tool,
				Input:     input,
			})
		}
		return agent.Response{StopReason: agent.StopToolUse, Content: content}
	}}
}

func CallTool(tool string, input any) Step { return CallTools("", Call{tool, input}) }

func Respond(resp agent.Response) Step {
	return Step{turn: func(*LLM) agent.Response { return resp }}
}

// Then makes the step from the request, as a model reads what its tools returned, such as
// the id of what one stored.
func Then(next func(req agent.Request) Step) Step { return Step{then: next} }

func Fail(err error) Step { return Step{err: err} }

// Overloaded fails in a way worth retrying.
func Overloaded() Step {
	return Fail(&agent.RetryableError{Err: fmt.Errorf("overloaded (529)")})
}

// Hang blocks until the request's context is cancelled.
func Hang() Step { return Step{hang: true} }

// After holds the answer back until `ch` is closed, so a test can act while the model
// is "thinking".
func (s Step) After(ch <-chan struct{}) Step {
	s.after = ch
	return s
}

// Thinks streams `parts` of a summary of the model's thinking before anything else the
// step does.
func (s Step) Thinks(parts ...string) Step {
	s.thinks = parts
	return s
}

func (s Step) Wait(d time.Duration) Step {
	s.wait = d
	return s
}

func (f *LLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	f.mu.Lock()
	req.Messages = slices.Clone(req.Messages)
	f.requests = append(f.requests, req)
	n := len(f.requests)
	if len(f.steps) == 0 {
		f.mu.Unlock()
		return agent.Response{}, fmt.Errorf("fakellm: nothing scripted for request %d", n)
	}
	step := f.steps[0]
	f.steps = f.steps[1:]
	if len(f.steps) == 0 && f.asked != nil {
		close(f.asked)
		f.asked = nil
	}
	f.mu.Unlock()
	if step.then != nil {
		step = step.then(req)
	}
	for _, p := range step.thinks {
		if req.Live != nil {
			req.Live(agent.Sign{Kind: agent.SignThought, Text: p})
		}
	}

	if step.hang {
		<-ctx.Done()
		return agent.Response{}, ctx.Err()
	}
	if step.after != nil {
		select {
		case <-step.after:
		case <-ctx.Done():
			return agent.Response{}, ctx.Err()
		}
	}
	if step.wait > 0 {
		select {
		case <-time.After(step.wait):
		case <-ctx.Done():
			return agent.Response{}, ctx.Err()
		}
	}
	if step.err != nil {
		return agent.Response{}, step.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return step.turn(f), nil
}
