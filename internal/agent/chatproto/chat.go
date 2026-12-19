// Package chatproto is a PROTOTYPE for #693, never to be merged: the LLM port over
// OpenAI-style streamed chat completions, to try OpenRouter's free models.
package chatproto

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/clock"
)

// Call is what one request took.
type Call struct {
	// Refused is how many times the provider was overloaded first, for Waited seconds.
	Refused       int         `json:"refused,omitempty"`
	Waited        float64     `json:"waited_s,omitempty"`
	Status        int         `json:"status"`
	FirstSign     float64     `json:"first_sign_s"`
	Seconds       float64     `json:"seconds"`
	Finish        string      `json:"finish"`
	Usage         agent.Usage `json:"usage"`
	Cost          float64     `json:"cost"`
	ThoughtPieces int         `json:"thought_pieces"`
	ToolPieces    int         `json:"tool_pieces"`
	BadToolJSON   int         `json:"bad_tool_json"`
	Error         string      `json:"error,omitempty"`
}

type LLM struct {
	URL, Key, Dir string
	// Left is how many requests may still be sent, shared by every trial.
	Left *atomic.Int64
	// Patience is how long to wait out an overloaded provider.
	Patience time.Duration

	mu    sync.Mutex
	Calls []Call
}

type message struct {
	Role       string     `json:"role"`
	Content    *string    `json:"content"`
	Reasoning  string     `json:"reasoning,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type apiError struct {
	Code     any             `json:"code"`
	Message  string          `json:"message"`
	Metadata json.RawMessage `json:"metadata"`
}

type chunk struct {
	Choices []struct {
		Piece struct {
			Content   string     `json:"content"`
			Reasoning string     `json:"reasoning"`
			ToolCalls []toolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Prompt     int64   `json:"prompt_tokens"`
		Completion int64   `json:"completion_tokens"`
		Cost       float64 `json:"cost"`
		Out        struct {
			Reasoning int64 `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
		In struct {
			Cached int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Error *apiError `json:"error"`
}

const maxTokens = 64000

var wall = clock.Real(time.UTC) // how long a call takes, not the app's time

func (l *LLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	if !strings.HasSuffix(req.Model, ":free") {
		return agent.Response{}, fmt.Errorf("%s is not a free model", req.Model)
	}
	if l.Left.Add(-1) < 0 {
		return agent.Response{}, fmt.Errorf("the trial's own request limit is spent")
	}
	body, err := json.Marshal(l.body(req))
	if err != nil {
		return agent.Response{}, err
	}
	c := Call{}
	began := wall.Now()
	resp, raw, err := l.send(ctx, body, req.Live, began, &c)
	// Wait out an overloaded provider, so a trial judges the Plans apart from how often
	// the model answers. Refused calls don't count toward OpenRouter's daily limit.
	for until := began.Add(l.Patience); err != nil && c.Status == http.StatusTooManyRequests && !strings.Contains(err.Error(), "free-models-per-day") && wall.Now().Before(until); {
		select {
		case <-time.After(20 * time.Second):
		case <-ctx.Done():
			return resp, ctx.Err()
		}
		refused, waited := c.Refused+1, wall.Now().Sub(began).Seconds()
		c = Call{Refused: refused, Waited: waited}
		resp, raw, err = l.send(ctx, body, req.Live, wall.Now(), &c)
	}
	c.Seconds = wall.Now().Sub(began).Seconds() - c.Waited
	if err != nil {
		c.Error = err.Error()
	}
	l.mu.Lock()
	l.Calls = append(l.Calls, c)
	n := len(l.Calls)
	l.mu.Unlock()
	_ = os.WriteFile(filepath.Join(l.Dir, fmt.Sprintf("%02d-request.json", n)), body, 0o644)
	_ = os.WriteFile(filepath.Join(l.Dir, fmt.Sprintf("%02d-response.txt", n)), raw, 0o644)
	return resp, err
}

func (l *LLM) body(req agent.Request) map[string]any {
	var msgs []message
	if req.System != "" {
		msgs = append(msgs, message{Role: "system", Content: &req.System})
	}
	for _, m := range req.Messages {
		var texts []string
		out := message{Role: string(m.Role)}
		for _, b := range m.Content {
			switch b.Type {
			case agent.BlockText:
				texts = append(texts, b.Text)
			case agent.BlockOther:
				out.Reasoning = b.Text
			case agent.BlockToolUse:
				tc := toolCall{Index: len(out.ToolCalls), ID: b.ToolUseID, Type: "function"}
				tc.Function.Name, tc.Function.Arguments = b.ToolName, string(b.Input)
				out.ToolCalls = append(out.ToolCalls, tc)
			case agent.BlockToolResult:
				text := b.Text
				if b.IsError {
					text = "Error: " + text
				}
				msgs = append(msgs, message{Role: "tool", ToolCallID: b.ToolUseID, Content: &text})
			}
		}
		if len(texts) > 0 {
			text := strings.Join(texts, "\n\n")
			out.Content = &text
		}
		if out.Content != nil || len(out.ToolCalls) > 0 || out.Reasoning != "" {
			msgs = append(msgs, out)
		}
	}
	var tools []map[string]any
	for _, t := range req.Tools {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": t.Description, "parameters": t.InputSchema,
		}})
	}
	return map[string]any{
		"model": req.Model, "messages": msgs, "tools": tools, "stream": true, "max_tokens": maxTokens,
		"reasoning": map[string]any{"effort": cmp.Or(os.Getenv("TRIAL_EFFORT"), string(req.Effort))},
		"usage":     map[string]any{"include": true},
	}
}

func (l *LLM) send(ctx context.Context, body []byte, live func(agent.Sign), began time.Time, c *Call) (agent.Response, []byte, error) {
	none := agent.Response{}
	if live == nil {
		live = func(agent.Sign) {}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, l.URL, bytes.NewReader(body))
	if err != nil {
		return none, nil, err
	}
	hr.Header.Set("Authorization", "Bearer "+l.Key)
	hr.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(hr)
	if err != nil {
		return none, nil, &agent.RetryableError{Err: err}
	}
	defer res.Body.Close()
	c.Status = res.StatusCode
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		err := fmt.Errorf("HTTP %d: %s", res.StatusCode, raw)
		if strings.Contains(string(raw), "free-models-per-day") || (res.StatusCode != http.StatusTooManyRequests && res.StatusCode < 500) {
			return none, raw, err // a spent day, or a request that fails the same way every time
		}
		after, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return none, raw, &agent.RetryableError{Err: err, After: time.Duration(after) * time.Second}
	}

	var raw bytes.Buffer
	var said, thought strings.Builder
	var calls []toolCall
	sign := func(s agent.Sign) {
		if c.FirstSign == 0 {
			c.FirstSign = wall.Now().Sub(began).Seconds()
		}
		live(s)
	}
	in := bufio.NewReader(io.TeeReader(res.Body, &raw))
	for {
		line, readErr := in.ReadString('\n')
		data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:")
		if data = strings.TrimSpace(data); ok && data != "[DONE]" {
			var ch chunk
			if err := json.Unmarshal([]byte(data), &ch); err != nil {
				return none, raw.Bytes(), &agent.RetryableError{Err: fmt.Errorf("a chunk is not JSON: %w", err)}
			}
			if ch.Error != nil {
				return none, raw.Bytes(), &agent.RetryableError{Err: fmt.Errorf("mid-stream error %v: %s %s", ch.Error.Code, ch.Error.Message, ch.Error.Metadata)}
			}
			if u := ch.Usage; u != nil {
				c.Cost = u.Cost
				c.Usage = agent.Usage{Input: u.Prompt - u.In.Cached, CacheRead: u.In.Cached, Output: u.Completion, Thinking: u.Out.Reasoning, Ceiling: maxTokens}
			}
			for _, choice := range ch.Choices {
				if choice.FinishReason != "" {
					c.Finish = choice.FinishReason
				}
				d := choice.Piece
				if d.Reasoning != "" {
					c.ThoughtPieces++
					thought.WriteString(d.Reasoning)
					sign(agent.Sign{Kind: agent.SignThought, Text: d.Reasoning})
				}
				if d.Content != "" {
					said.WriteString(d.Content)
					sign(agent.Sign{Kind: agent.SignWritten})
				}
				for _, t := range d.ToolCalls {
					c.ToolPieces++
					for len(calls) <= t.Index {
						calls = append(calls, toolCall{})
					}
					into := &calls[t.Index]
					if t.ID != "" {
						into.ID = t.ID
					}
					if t.Function.Name != "" {
						into.Function.Name = t.Function.Name
					}
					into.Function.Arguments += t.Function.Arguments
					sign(agent.Sign{Kind: agent.SignWritten})
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return none, raw.Bytes(), &agent.RetryableError{Err: readErr}
		}
	}

	out := agent.Response{Usage: c.Usage}
	switch c.Finish {
	case "stop":
		out.StopReason = agent.StopEndTurn
	case "tool_calls":
		out.StopReason = agent.StopToolUse
	case "length":
		out.StopReason = agent.StopMaxTokens
	case "content_filter":
		out.StopReason = agent.StopRefusal
	default:
		return none, raw.Bytes(), &agent.RetryableError{Err: fmt.Errorf("the stream ended with finish reason %q", c.Finish)}
	}
	if thought.Len() > 0 {
		out.Content = append(out.Content, agent.Block{Type: agent.BlockOther, Text: thought.String()})
	}
	if said.Len() > 0 {
		out.Content = append(out.Content, agent.Block{Type: agent.BlockText, Text: said.String()})
	}
	for _, t := range calls {
		args := t.Function.Arguments
		if !json.Valid([]byte(args)) {
			c.BadToolJSON++
			args = "{}"
		}
		out.Content = append(out.Content, agent.Block{Type: agent.BlockToolUse, ToolUseID: t.ID, ToolName: t.Function.Name, Input: json.RawMessage(args)})
	}
	if len(calls) > 0 {
		out.StopReason = agent.StopToolUse // some providers end a tool call with "stop"
	}
	return out, raw.Bytes(), nil
}
