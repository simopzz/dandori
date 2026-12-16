// Package agent is the hand-written tool-use loop (ADR-0003): it talks to the model
// through the LLM port, runs the Brief's tools, and records every step of a Run as a
// Trace Event.
package agent

import (
	"context"
	"encoding/json"
	"time"
)

type LLM interface {
	Send(ctx context.Context, req Request) (Response, error)
}

type Request struct {
	Model    string
	System   string
	Messages []Message
	Tools    []ToolSpec
	Effort   Effort
	// Live, if set, is given each piece of the model's turn as it streams.
	Live func(Sign)
}

// Sign is a sign of life of a Run, shown as it happens and not kept.
type Sign struct {
	Kind SignKind
	// Text is a piece of the summary of the model's thinking when the LLM streams it, and
	// the whole summary so far when the Loop passes it on to the Trace.
	Text string
}

type SignKind string

const (
	// SignAsked: the model is asked, again after a retry.
	SignAsked SignKind = "asked"
	// SignThought: the model thinks Text.
	SignThought SignKind = "thought"
	// SignWritten: the model writes a piece of a message or a tool call.
	SignWritten SignKind = "written"
)

// Effort is as the API names it.
type Effort string

const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	EffortXHigh  Effort = "xhigh"
	EffortMax    Effort = "max"
)

type Response struct {
	StopReason StopReason
	Content    []Block
	Usage      Usage
	// Refusal is set when StopReason is StopRefusal.
	Refusal string
}

// Usage counts thinking in Output; CacheRead and CacheWrite are the input tokens read
// from and written to the prompt cache. Ceiling is the most Output the call could write,
// or 0 when the LLM doesn't say.
type Usage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	Thinking   int64 `json:"thinking"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Ceiling    int64 `json:"ceiling,omitempty"`
}

type StopReason string

const (
	StopEndTurn   StopReason = "end_turn"
	StopToolUse   StopReason = "tool_use"
	StopMaxTokens StopReason = "max_tokens"
	StopSequence  StopReason = "stop_sequence"
	StopRefusal   StopReason = "refusal"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role
	Content []Block
}

type BlockType string

const (
	BlockText       BlockType = "text"
	BlockToolUse    BlockType = "tool_use"
	BlockToolResult BlockType = "tool_result"
	// BlockOther is sent back to the model unchanged through Raw.
	BlockOther BlockType = "other"
)

type Block struct {
	Type BlockType
	Text string // text, or a tool result's content

	ToolUseID string // tool_use id, or the tool_use a tool_result answers
	ToolName  string
	Input     json.RawMessage
	IsError   bool
	// Cached marks a cache breakpoint at the end of this text block: what comes before it
	// is cached together, apart from what follows.
	Cached bool

	// Raw lets the adapter send the model's own turn back unchanged. Fakes leave
	// it empty.
	Raw json.RawMessage
}

type ToolSpec struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// RetryableError's After is how long the server asked us to wait.
type RetryableError struct {
	Err   error
	After time.Duration
}

func (e *RetryableError) Error() string { return e.Err.Error() }
func (e *RetryableError) Unwrap() error { return e.Err }
