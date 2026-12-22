package agent

import "fmt"

// TraceEventKind is what a Trace Event records. Each is shown by a fixed line, a Message,
// and what the model or a tool said is kept verbatim in its Text.
type TraceEventKind string

const (
	// RunStarted: the Run began, with Model.
	RunStarted TraceEventKind = "started"
	// ModelAsked: the model is asked for its Turn, and on the first Text is what the Run
	// was asked, such as the pasted recipe, after the Brief's StablePrompt if it has one.
	ModelAsked TraceEventKind = "asked"
	// ModelThought: the model thought Text, a summary, before it went on in one attempt
	// at a turn, for ThoughtMillis from when the attempt began, which the Trace measures.
	ModelThought TraceEventKind = "thought"
	// ModelSaid: the model said Text.
	ModelSaid TraceEventKind = "said"
	// ToolCalled: the model called Tool with the input Text.
	ToolCalled TraceEventKind = "called"
	// ToolAnswered: Tool answered Text.
	ToolAnswered TraceEventKind = "answered"
	// ToolFailed: Tool failed, saying Text, which went back to the model.
	ToolFailed TraceEventKind = "refused"
	// ModelRetrying: asking the model failed with Text, and Attempt of Retries asks again
	// after WaitMillis.
	ModelRetrying TraceEventKind = "retrying"
	// TokensUsed: one model turn used Usage.
	TokensUsed TraceEventKind = "tokens"
	// RunFailed: the Run failed for FailureReason, Text saying more when there is more.
	RunFailed TraceEventKind = "failed"
	// RunEnded: the Run ended with RunStatus.
	RunEnded TraceEventKind = "ended"
)

// TraceEvent is one Trace Event of a Run: its kind and data.
type TraceEvent struct {
	Kind          TraceEventKind `json:"-"`
	Model         string         `json:"model,omitempty"`
	Turn          int            `json:"turn,omitempty"`
	Tool          string         `json:"tool,omitempty"`
	Text          string         `json:"text,omitempty"`
	Attempt       int            `json:"attempt,omitempty"`
	Retries       int            `json:"retries,omitempty"`
	WaitMillis    int64          `json:"wait_millis,omitempty"`
	ThoughtMillis int64          `json:"thought_millis,omitempty"`
	Usage         *Usage         `json:"usage,omitempty"`
	FailureReason FailureReason  `json:"reason,omitempty"`
	RunStatus     string         `json:"status,omitempty"`
}

// Trace receives a Run's Trace Events as they happen, and what is shown live of it. Emit
// must work after the Run's context is cancelled, so a cancellation can still
// be recorded.
type Trace interface {
	Emit(TraceEvent)
	Live(Sign)
}

// FailureReason is why a Run failed, shown as a Message.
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
	// ScriptFoundNoPlan: the script standing in for the model in the demo found no Plan
	// that keeps every hard rule.
	ScriptFoundNoPlan FailureReason = "script_found_no_plan"
	// Crashed, NoModel and Interrupted are the Run engine's own.
	Crashed     FailureReason = "crashed"
	NoModel     FailureReason = "no_model"
	Interrupted FailureReason = "interrupted"
)

// Failure is a Run failing for Reason, Detail saying more, verbatim, when there is more.
type Failure struct {
	Reason FailureReason
	Detail string
}

func (f *Failure) Error() string { return fmt.Sprintf("%s: %s", f.Reason, f.Detail) }
