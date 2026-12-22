package agent

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Loop struct {
	LLM   LLM
	Model string
	// Retries are only of failures worth retrying; Backoff is the first wait, doubled on
	// every retry.
	Retries int
	Backoff time.Duration
	// MaxTurns stops a model that keeps calling tools from running forever.
	MaxTurns int
}

// Run ends when the model ends its turn without calling a tool. It fails with a *Failure,
// or `ctx`'s error once `ctx` is cancelled.
func (l Loop) Run(ctx context.Context, b Brief, tr Trace) error {
	tools := map[string]Tool{}
	specs := make([]ToolSpec, 0, len(b.Tools))
	for _, t := range b.Tools {
		tools[t.Name] = t
		specs = append(specs, ToolSpec{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}
	first := []Block{{Type: BlockText, Text: b.Prompt}}
	asked := b.Prompt // what the Run was asked, such as the pasted recipe
	if b.StablePrompt != "" {
		first = append([]Block{{Type: BlockText, Text: b.StablePrompt, Cached: true}}, first...)
		asked = b.StablePrompt + "\n\n" + b.Prompt
	}
	req := Request{
		Model:    l.Model,
		System:   b.System,
		Messages: []Message{{Role: RoleUser, Content: first}},
		Tools:    specs,
		Effort:   b.Effort,
	}

	var said string // the model's last message
	for turn := 1; ; turn++ {
		if turn > l.MaxTurns {
			return &Failure{Reason: TurnLimit, Detail: strconv.Itoa(l.MaxTurns)}
		}
		ev := TraceEvent{Kind: ModelAsked, Turn: turn}
		if turn == 1 {
			ev.Text = asked
		}
		tr.Emit(ev)
		resp, err := l.send(ctx, req, tr)
		if err != nil {
			return err
		}
		if resp.Usage != (Usage{}) { // fakes report none
			tr.Emit(TraceEvent{Kind: TokensUsed, Usage: &resp.Usage})
		}
		req.Messages = append(req.Messages, Message{Role: RoleAssistant, Content: resp.Content})
		for _, bl := range resp.Content {
			if bl.Type == BlockText && bl.Text != "" {
				tr.Emit(TraceEvent{Kind: ModelSaid, Text: bl.Text})
				said = bl.Text
			}
		}

		switch resp.StopReason {
		case StopEndTurn, StopSequence:
			if b.CheckFinalText != nil {
				return b.CheckFinalText(ctx, said)
			}
			return nil
		case StopToolUse:
			results, err := runTools(ctx, tools, resp.Content, tr)
			if err != nil {
				return err
			}
			req.Messages = append(req.Messages, Message{Role: RoleUser, Content: results})
		case StopMaxTokens:
			return outOfTokens(resp.Content)
		case StopRefusal:
			return &Failure{Reason: ModelRefused, Detail: resp.Refusal}
		default:
			return &Failure{Reason: UnexpectedStop, Detail: string(resp.StopReason)}
		}
	}
}

func (l Loop) send(ctx context.Context, req Request, tr Trace) (Response, error) {
	wait := l.Backoff
	var thinking strings.Builder
	thought := func() {
		if text := strings.TrimSpace(thinking.String()); text != "" {
			tr.Emit(TraceEvent{Kind: ModelThought, Text: text})
		}
		thinking.Reset()
	}
	// What the model thought is kept as soon as it goes on to write, or when it fails
	// before, as its tokens were spent.
	req.Live = func(ev Sign) {
		if ev.Kind == SignThought {
			thinking.WriteString(ev.Text)
			ev.Text = thinking.String()
		} else {
			thought()
		}
		tr.Live(ev)
	}
	for attempt := 1; ; attempt++ {
		tr.Live(Sign{Kind: SignAsked})
		resp, err := l.LLM.Send(ctx, req)
		thought()
		if err == nil {
			return resp, nil
		}
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		if failure, ok := errors.AsType[*Failure](err); ok { // a script standing in for the model says why
			return Response{}, failure
		}
		retryable, ok := errors.AsType[*RetryableError](err)
		if !ok || attempt > l.Retries {
			return Response{}, &Failure{Reason: ModelFailed, Detail: err.Error()}
		}
		pause := max(wait, retryable.After)
		tr.Emit(TraceEvent{Kind: ModelRetrying, Attempt: attempt, Retries: l.Retries, WaitMillis: pause.Milliseconds(), Text: err.Error()})
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return Response{}, ctx.Err()
		}
		wait *= 2
	}
}

// runTools reports a failing tool to the model, unless it fails with a *Failure, which
// fails the Run.
func runTools(ctx context.Context, tools map[string]Tool, calls []Block, tr Trace) ([]Block, error) {
	var results []Block
	for _, call := range calls {
		if call.Type != BlockToolUse {
			continue
		}
		tr.Emit(TraceEvent{Kind: ToolCalled, Tool: call.ToolName, Text: string(call.Input)})
		result := Block{Type: BlockToolResult, ToolUseID: call.ToolUseID}

		tool, ok := tools[call.ToolName]
		var out string
		var err error
		if !ok {
			err = fmt.Errorf("there is no tool named %q", call.ToolName)
		} else {
			out, err = tool.Run(ctx, call.Input)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if failure, ok := errors.AsType[*Failure](err); ok { // the tool ends the Run
			return nil, failure
		}
		if err != nil {
			tr.Emit(TraceEvent{Kind: ToolFailed, Tool: call.ToolName, Text: err.Error()})
			result.Text, result.IsError = err.Error(), true
		} else {
			tr.Emit(TraceEvent{Kind: ToolAnswered, Tool: call.ToolName, Text: out})
			result.Text = out
		}
		results = append(results, result)
	}
	return results, nil
}

// outOfTokens says when the budget went on thinking, as nothing was then cut off.
func outOfTokens(content []Block) error {
	for _, b := range content {
		if b.Type != BlockOther {
			return &Failure{Reason: OutOfTokens}
		}
	}
	return &Failure{Reason: OutOfTokensInThought}
}
