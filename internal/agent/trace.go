package agent

import "fmt"

// Each TraceEventKind is shown by a fixed line, a Message, and what the model or a tool
// said is kept verbatim in its Text.
type TraceEventKind string

const (
	RunStarted TraceEventKind = "started"
	// ModelAsked's first Text is what the Run was asked, such as the pasted recipe, after
	// the Brief's StablePrompt if it has one.
	ModelAsked   TraceEventKind = "asked"
	ModelSaid    TraceEventKind = "said"
	ToolCalled   TraceEventKind = "called"
	ToolAnswered TraceEventKind = "answered"
	// ToolFailed's Text went back to the model.
	ToolFailed TraceEventKind = "refused"
	// ModelRetrying: asking the model failed with Text, and Attempt of Retries asks again
	// after WaitMillis.
	ModelRetrying TraceEventKind = "retrying"
	TokensUsed    TraceEventKind = "tokens"
	// RunFailed's Text says more when there is more.
	RunFailed TraceEventKind = "failed"
	RunEnded  TraceEventKind = "ended"
)

type TraceEvent struct {
	Kind          TraceEventKind `json:"-"`
	Model         string         `json:"model,omitempty"`
	Turn          int            `json:"turn,omitempty"`
	Tool          string         `json:"tool,omitempty"`
	Text          string         `json:"text,omitempty"`
	Attempt       int            `json:"attempt,omitempty"`
	Retries       int            `json:"retries,omitempty"`
	WaitMillis    int64          `json:"wait_millis,omitempty"`
	Usage         *Usage         `json:"usage,omitempty"`
	FailureReason FailureReason  `json:"reason,omitempty"`
	RunStatus     string         `json:"status,omitempty"`
}

// Trace receives a Run's Trace Events as they happen. Emit must work after the Run's
// context is cancelled, so a cancellation can still be recorded.
type Trace interface {
	Emit(TraceEvent)
}

type FailureReason string

const (
	TurnLimit            FailureReason = "turn_limit"
	ModelRefused         FailureReason = "model_refused"
	OutOfTokens          FailureReason = "out_of_tokens"
	OutOfTokensInThought FailureReason = "out_of_tokens_thinking"
	UnexpectedStop       FailureReason = "unexpected_stop"
	ModelFailed          FailureReason = "model_failed"
	// NoResult: the model ended its turn without leaving what the Run is for.
	NoResult FailureReason = "no_result"
	// Crashed, NoModel and Interrupted are the Run engine's own.
	Crashed     FailureReason = "crashed"
	NoModel     FailureReason = "no_model"
	Interrupted FailureReason = "interrupted"
)

// Failure's Detail is verbatim.
type Failure struct {
	Reason FailureReason
	Detail string
}

func (f *Failure) Error() string { return fmt.Sprintf("%s: %s", f.Reason, f.Detail) }
