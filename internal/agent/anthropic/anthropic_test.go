package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/simopzz/dandori/internal/agent"
)

type sent struct {
	header http.Header
	body   map[string]any
	raw    []byte
}

// api is a fake Claude API answering every request with `status` and `reply`, recording
// what it was sent. A message `reply` with status 200 is streamed.
func api(t *testing.T, status int, reply string) (*LLM, *[]sent) {
	t.Helper()
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s := sent{header: r.Header.Clone(), raw: raw}
		if err := json.Unmarshal(raw, &s.body); err != nil {
			t.Errorf("request body: %v", err)
		}
		got = append(got, s)
		w.Header().Set("Content-Type", "application/json")
		if status != http.StatusOK {
			w.Header().Set("Retry-After", "7")
		} else {
			w.Header().Set("Content-Type", "text/event-stream")
			if !strings.HasPrefix(reply, "event:") {
				reply = streamed(t, reply)
			}
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return New(option.WithBaseURL(srv.URL), option.WithAPIKey("test")), &got
}

// streamed is `message` sent as the API streams it: each block opens empty, its text,
// input or signature comes in a delta, a thinking's text in a delta for each paragraph
// before its signature, and the stop and usage come last.
func streamed(t *testing.T, message string) string {
	t.Helper()
	var msg map[string]any
	if err := json.Unmarshal([]byte(message), &msg); err != nil {
		t.Fatal(err)
	}
	content, _ := msg["content"].([]any)
	end := map[string]any{"delta": map[string]any{"stop_reason": msg["stop_reason"], "stop_sequence": nil, "stop_details": msg["stop_details"]}, "usage": msg["usage"]}
	msg["content"], msg["stop_reason"], msg["stop_details"] = []any{}, nil, nil
	var b strings.Builder
	send := func(typ string, data map[string]any) {
		data["type"] = typ
		j, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", typ, j)
	}
	send("message_start", map[string]any{"message": msg})
	send("ping", map[string]any{})
	for i, c := range content {
		block, _ := c.(map[string]any)
		var delta map[string]any
		var thoughts []string
		switch block["type"] {
		case "text":
			delta, block["text"] = map[string]any{"type": "text_delta", "text": block["text"]}, ""
		case "thinking":
			thinking, _ := block["thinking"].(string)
			thoughts = strings.SplitAfter(thinking, "\n\n")
			delta, block["signature"], block["thinking"] = map[string]any{"type": "signature_delta", "signature": block["signature"]}, "", ""
		case "tool_use":
			input, _ := json.Marshal(block["input"])
			delta, block["input"] = map[string]any{"type": "input_json_delta", "partial_json": string(input)}, map[string]any{}
		}
		send("content_block_start", map[string]any{"index": i, "content_block": block})
		for _, th := range thoughts {
			if th != "" {
				send("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "thinking_delta", "thinking": th}})
			}
		}
		if delta != nil {
			send("content_block_delta", map[string]any{"index": i, "delta": delta})
		}
		send("content_block_stop", map[string]any{"index": i})
	}
	send("message_delta", end)
	send("message_stop", map[string]any{})
	return b.String()
}

const toolCall = `{"id":"msg_1","type":"message","role":"assistant","model":"m","stop_reason":"tool_use",
	"content":[{"type":"thinking","thinking":"","signature":"sig"},
		{"type":"tool_use","id":"tu_1","name":"submit_recipe","input":{"name":"Pasta"}}],
	"usage":{"input_tokens":1200,"output_tokens":300,"output_tokens_details":{"thinking_tokens":250},
		"cache_read_input_tokens":4000,"cache_creation_input_tokens":900}}`

var parse = agent.Request{
	Model:    "claude-opus-5-5",
	System:   "You read recipes.",
	Messages: []agent.Message{{Role: agent.RoleUser, Content: []agent.Block{{Type: agent.BlockText, Text: "Pasta with tomato"}}}},
	Tools:    []agent.ToolSpec{{Name: "submit_recipe", Description: "Submit it.", InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`)}},
	Effort:   agent.EffortMedium,
}

// plan is a request whose first turn opens with a stable block, cached, as a planning
// Run's does.
var plan = func() agent.Request {
	req := parse
	req.Messages = []agent.Message{{Role: agent.RoleUser, Content: []agent.Block{
		{Type: agent.BlockText, Text: "Profile and Recipe Library", Cached: true},
		{Type: agent.BlockText, Text: "Plan the Cycle"},
	}}}
	return req
}()

func TestCacheBreakpointsAndAByteStableSystemPrompt(t *testing.T) {
	sends(t, parse)
}

// A stable block gets the second explicit breakpoint, at its end, on every turn; what
// follows it in the first turn gets none.
func TestASecondBreakpointEndsTheStableBlock(t *testing.T) {
	for i, s := range sends(t, plan) {
		messages, _ := s.body["messages"].([]any)
		if len(messages) == 0 {
			t.Fatalf("turn %d: no messages were sent", i+1)
		}
		first, _ := messages[0].(map[string]any)["content"].([]any)
		if len(first) != 2 {
			t.Fatalf("turn %d: the first message's content = %v, want two blocks", i+1, first)
		}
		stable, _ := first[0].(map[string]any)
		prompt, _ := first[1].(map[string]any)
		if cc, _ := stable["cache_control"].(map[string]any); stable["text"] != "Profile and Recipe Library" || cc["type"] != "ephemeral" {
			t.Errorf("turn %d: the stable block = %v, want its text with an ephemeral cache_control", i+1, stable)
		}
		if _, ok := prompt["cache_control"]; ok || prompt["text"] != "Plan the Cycle" {
			t.Errorf("turn %d: the prompt = %v, want its text with no cache_control", i+1, prompt)
		}
	}
}

// sends sends `req`, then `req`'s next turn after the model's tool call, checking both
// requests have the top-level breakpoint and the same system prompt with its own; it
// returns what the fake API was sent.
func sends(t *testing.T, req agent.Request) []sent {
	t.Helper()
	llm, got := api(t, 200, toolCall)
	first, err := llm.Send(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second := req
	second.Messages = append(second.Messages,
		agent.Message{Role: agent.RoleAssistant, Content: first.Content},
		agent.Message{Role: agent.RoleUser, Content: []agent.Block{{Type: agent.BlockToolResult, ToolUseID: "tu_1", Text: "saved"}}})
	if _, err := llm.Send(context.Background(), second); err != nil {
		t.Fatal(err)
	}

	systems := make([]string, 0, 2)
	for _, s := range *got {
		if cc, _ := s.body["cache_control"].(map[string]any); cc["type"] != "ephemeral" {
			t.Errorf("top-level cache_control = %v, want ephemeral", s.body["cache_control"])
		}
		system, _ := s.body["system"].([]any)
		if len(system) != 1 {
			t.Fatalf("system = %v, want one block", s.body["system"])
		}
		if cc, _ := system[0].(map[string]any)["cache_control"].(map[string]any); cc["type"] != "ephemeral" {
			t.Errorf("system block's cache_control = %v, want ephemeral", cc)
		}
		b, _ := json.Marshal(s.body["system"])
		systems = append(systems, string(b))
	}
	if systems[0] != systems[1] {
		t.Errorf("system prompt changed between turns:\n%s\n%s", systems[0], systems[1])
	}
	// The model's own turn, thinking included, goes back as it came.
	if !strings.Contains(string((*got)[1].raw), `"signature":"sig"`) {
		t.Errorf("the thinking block was not sent back: %s", (*got)[1].raw)
	}
	return *got
}

func TestEveryCallStreamsUnderOneCeiling(t *testing.T) {
	for _, req := range []agent.Request{parse, plan} {
		llm, got := api(t, 200, toolCall)
		if _, err := llm.Send(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		if b := (*got)[0].body; b["stream"] != true || b["max_tokens"] != 64000.0 {
			t.Errorf("stream = %v, max_tokens = %v, want true and 64000", b["stream"], b["max_tokens"])
		}
	}
}

// Every call asks for a summary of the model's thinking, and passes on each piece of it
// as it streams, then each piece of what the model goes on to write.
func TestThinkingIsSummarizedAndPassedOnAsItStreams(t *testing.T) {
	llm, got := api(t, 200, `{"id":"msg_1","type":"message","role":"assistant","model":"m","stop_reason":"tool_use",
		"content":[{"type":"thinking","thinking":"**Reading**\n\nFour portions.","signature":"sig"},
			{"type":"thinking","thinking":"Then the steps.","signature":"sig2"},
			{"type":"text","text":"Reading it."},
			{"type":"tool_use","id":"tu_1","name":"submit_recipe","input":{"name":"Pasta"}}],
		"usage":{"input_tokens":1,"output_tokens":1}}`)
	var heard []agent.Sign
	req := parse
	req.Live = func(ev agent.Sign) { heard = append(heard, ev) }
	resp, err := llm.Send(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if th, _ := (*got)[0].body["thinking"].(map[string]any); th["type"] != "adaptive" || th["display"] != "summarized" {
		t.Errorf("thinking = %v, want adaptive and summarized", (*got)[0].body["thinking"])
	}
	thought, written := agent.Sign{Kind: agent.SignThought}, agent.Sign{Kind: agent.SignWritten}
	want := []agent.Sign{
		{Kind: agent.SignThought, Text: "**Reading**\n\n"}, {Kind: agent.SignThought, Text: "Four portions."},
		thought, // a second thinking block, a paragraph apart
		{Kind: agent.SignThought, Text: "Then the steps."},
		written, written, written, written,
	}
	thought.Text = "\n\n"
	want[2] = thought
	if !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	if len(resp.Content) != 4 || resp.Content[2].Text != "Reading it." {
		t.Errorf("content = %+v", resp.Content)
	}
}

func TestToolInputAndTextComeWholeFromTheStream(t *testing.T) {
	llm, _ := api(t, 200, `{"id":"msg_1","type":"message","role":"assistant","model":"m","stop_reason":"tool_use",
		"content":[{"type":"text","text":"Reading it."},
			{"type":"tool_use","id":"tu_1","name":"submit_recipe","input":{"name":"Pasta","portions":4}}],
		"usage":{"input_tokens":1,"output_tokens":1}}`)
	resp, err := llm.Send(context.Background(), parse)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Content) != 2 || resp.Content[0].Text != "Reading it." || string(resp.Content[1].Input) != `{"name":"Pasta","portions":4}` {
		t.Errorf("content = %+v", resp.Content)
	}
	if resp.StopReason != agent.StopToolUse {
		t.Errorf("stop = %s, want tool_use", resp.StopReason)
	}
}

// A stream that ends before the model stopped was cut off, as a dropped connection.
func TestAFailureMidStreamIsClassifiedAsAStatusWouldBe(t *testing.T) {
	stream := streamed(t, toolCall)
	cut := strings.Index(stream, "event: content_block_stop")
	if cut < 0 {
		t.Fatalf("no content_block_stop in %s", stream)
	}
	begun := stream[:cut]
	for _, tc := range []struct {
		name, reply, errorType string
		retryable              bool
	}{
		{"overloaded", begun + `event: error` + "\n" + `data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}` + "\n\n", "overloaded_error", true},
		{"api error", begun + `event: error` + "\n" + `data: {"type":"error","error":{"type":"api_error","message":"Internal"}}` + "\n\n", "api_error", true},
		{"invalid", begun + `event: error` + "\n" + `data: {"type":"error","error":{"type":"invalid_request_error","message":"no"}}` + "\n\n", "invalid_request_error", false},
		{"ended early", begun, "stream_cut", true},
	} {
		llm, _ := api(t, 200, tc.reply)
		var err error
		attrs := spanOf(t, func(ctx context.Context) { _, err = llm.Send(ctx, parse) })
		retry, ok := errors.AsType[*agent.RetryableError](err)
		if ok != tc.retryable || err == nil {
			t.Errorf("%s: retryable = %v, want %v (%v)", tc.name, ok, tc.retryable, err)
		}
		if ok && retry.After != 0 {
			t.Errorf("%s: after = %v, want the loop's own backoff", tc.name, retry.After)
		}
		if attrs["error.type"] != tc.errorType {
			t.Errorf("%s: error.type = %q, want %s", tc.name, attrs["error.type"], tc.errorType)
		}
	}
}

func TestAConnectionDroppedMidStreamIsWorthRetrying(t *testing.T) {
	stream := streamed(t, toolCall)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, stream[:len(stream)/2])
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	t.Cleanup(srv.Close)
	llm := New(option.WithBaseURL(srv.URL), option.WithAPIKey("test"))
	if _, err := llm.Send(context.Background(), parse); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("err = %v, want an unexpected EOF", err)
	} else if _, ok := errors.AsType[*agent.RetryableError](err); !ok {
		t.Errorf("a dropped stream should be worth retrying, got %v", err)
	}
}

func TestFallbackAndEffort(t *testing.T) {
	for _, effort := range []agent.Effort{agent.EffortMedium, agent.EffortHigh} {
		llm, got := api(t, 200, toolCall)
		req := parse
		req.Effort = effort
		if _, err := llm.Send(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		s := (*got)[0]
		if s.body["fallbacks"] != "default" {
			t.Errorf("fallbacks = %v, want default", s.body["fallbacks"])
		}
		if beta := s.header.Get("anthropic-beta"); !strings.Contains(beta, "server-side-fallback-2026-07-01") {
			t.Errorf("anthropic-beta = %q, want the fallback's beta", beta)
		}
		if cfg, _ := s.body["output_config"].(map[string]any); cfg["effort"] != string(effort) {
			t.Errorf("effort = %v, want %s", cfg["effort"], effort)
		}
	}
}

func TestUsageIncludesTheCache(t *testing.T) {
	llm, _ := api(t, 200, toolCall)
	resp, err := llm.Send(context.Background(), parse)
	if err != nil {
		t.Fatal(err)
	}
	want := agent.Usage{Input: 1200, Output: 300, Thinking: 250, CacheRead: 4000, CacheWrite: 900, Ceiling: 64000}
	if resp.Usage != want {
		t.Errorf("usage = %+v, want %+v", resp.Usage, want)
	}
}

// The span of the call, which the caller makes, says the provider, its token ceiling and
// the model that answered: after a fallback, not the one asked.
func TestTheCallsSpanSaysWhoAnswered(t *testing.T) {
	llm, _ := api(t, 200, toolCall)
	got := spanOf(t, func(ctx context.Context) {
		if _, err := llm.Send(ctx, parse); err != nil {
			t.Fatal(err)
		}
	})
	want := map[attribute.Key]string{"gen_ai.provider.name": "anthropic", "gen_ai.request.max_tokens": "64000", "gen_ai.response.model": "m"}
	if !maps.Equal(got, want) {
		t.Errorf("the call's span attributes = %v, want only %v", got, want)
	}
}

func spanOf(t *testing.T, call func(ctx context.Context)) map[attribute.Key]string {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	ctx, span := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)).Tracer("test").Start(context.Background(), "chat")
	call(ctx)
	span.End()
	ended := spans.GetSpans()
	if len(ended) != 1 {
		t.Fatalf("%d spans ended, want the call's", len(ended))
	}
	got := map[attribute.Key]string{}
	for _, a := range ended[0].Attributes {
		got[a.Key] = a.Value.String()
	}
	return got
}

func TestARefusalSaysWhy(t *testing.T) {
	llm, _ := api(t, 200, `{"id":"msg_1","type":"message","role":"assistant","model":"m","stop_reason":"refusal",
		"stop_details":{"type":"refusal","category":"bio","explanation":"Not this one."},
		"content":[],"usage":{"input_tokens":1,"output_tokens":1}}`)
	resp, err := llm.Send(context.Background(), parse)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StopReason != agent.StopRefusal || resp.Refusal != "bio: Not this one." {
		t.Errorf("stop = %s, refusal = %q", resp.StopReason, resp.Refusal)
	}
}

// The stream opens naming the model asked; the fallback block names the one
// that answered.
func TestAfterAFallbackOnlyTheDecliningModelsTextIsKept(t *testing.T) {
	llm, _ := api(t, 200, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"tool_use",
		"content":[{"type":"thinking","thinking":"","signature":"sig0"},
			{"type":"text","text":"Reading it."},
			{"type":"tool_use","id":"tu_0","name":"submit_recipe","input":{"name":"Pas"}},
			{"type":"fallback","from":{"model":"claude-opus-5-5"},"to":{"model":"claude-opus-5"},"trigger":{"type":"refusal","category":"bio"}},
			{"type":"thinking","thinking":"","signature":"sig1"},
			{"type":"tool_use","id":"tu_1","name":"submit_recipe","input":{"name":"Pasta"}}],
		"usage":{"input_tokens":1,"output_tokens":1}}`)
	var resp agent.Response
	attrs := spanOf(t, func(ctx context.Context) {
		var err error
		if resp, err = llm.Send(ctx, parse); err != nil {
			t.Fatal(err)
		}
	})
	if attrs["gen_ai.response.model"] != "claude-opus-5" {
		t.Errorf("gen_ai.response.model = %q, want the fallback's claude-opus-5", attrs["gen_ai.response.model"])
	}
	var got []string
	for _, b := range resp.Content {
		var typed struct{ Type string }
		_ = json.Unmarshal(b.Raw, &typed)
		got = append(got, typed.Type+b.ToolUseID)
	}
	if want := "text fallback thinking tool_usetu_1"; strings.Join(got, " ") != want {
		t.Errorf("content = %q, want %q", strings.Join(got, " "), want)
	}
}

func TestFailuresAreClassifiedAndNotRetriedByTheSDK(t *testing.T) {
	for _, tc := range []struct {
		status    int
		retryable bool
	}{
		{429, true}, {529, true}, {500, true}, {408, true},
		{400, false}, {401, false}, {404, false},
	} {
		llm, got := api(t, tc.status, `{"type":"error","error":{"type":"x","message":"no"}}`)
		var err error
		attrs := spanOf(t, func(ctx context.Context) { _, err = llm.Send(ctx, parse) })
		if want := strconv.Itoa(tc.status); attrs["error.type"] != want {
			t.Errorf("%d: error.type = %q, want %s", tc.status, attrs["error.type"], want)
		}
		retry, ok := errors.AsType[*agent.RetryableError](err)
		if ok != tc.retryable {
			t.Errorf("%d: retryable = %v, want %v (%v)", tc.status, ok, tc.retryable, err)
		}
		if ok && retry.After != 7*time.Second {
			t.Errorf("%d: after = %v, want Retry-After's 7s", tc.status, retry.After)
		}
		if len(*got) != 1 {
			t.Errorf("%d: the SDK sent %d requests, want 1", tc.status, len(*got))
		}
	}
}

func TestARequestHasATimeLimit(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) }) // runs first, so Close isn't left waiting
	llm := New(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithRequestTimeout(50*time.Millisecond))

	var err error
	attrs := spanOf(t, func(ctx context.Context) { _, err = llm.Send(ctx, parse) })
	if _, ok := errors.AsType[*agent.RetryableError](err); !ok {
		t.Errorf("a timed-out request should be worth retrying, got %v", err)
	}
	if attrs["error.type"] != "timeout" {
		t.Errorf("error.type = %q, want timeout", attrs["error.type"])
	}
	if calls.Load() != 1 {
		t.Errorf("sent %d requests, want 1", calls.Load())
	}
}
