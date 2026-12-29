package agent

import (
	"context"
	"encoding/json"
)

type Brief struct {
	// System is byte-stable for a kind of Run, so it is cached.
	System string
	// StablePrompt, if set, opens the first user turn before Prompt: what varies per User
	// but rarely per Run, cached apart from what follows it.
	StablePrompt string
	Prompt       string
	Tools        []Tool
	// Effort is always set explicitly.
	Effort Effort
	// CheckFinalText, if set, is asked with the last text the model said once it ends its
	// turn: an error fails the Run, such as a *Failure for NoResult when it left nothing.
	CheckFinalText func(ctx context.Context, said string) error
}

// Tool's error goes back to the model as a failed tool result, so it can recover, unless
// it is a *Failure, which fails the Run.
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Run         func(ctx context.Context, input json.RawMessage) (string, error)
}

// EnumOf is `kinds` as an InputSchema's enum.
func EnumOf[K ~string](kinds []K) []byte {
	b, err := json.Marshal(kinds)
	if err != nil {
		panic(err) // a slice of strings always marshals
	}
	return b
}
