// Package anthropic is the LLM port over the Claude API.
package anthropic

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	semconv "go.opentelemetry.io/otel/semconv/v1.41.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/agent"
)

// maxTokens guards against a runaway, for every Run kind: unused tokens cost nothing (ADR
// 0024). A call that uses it all streams for about 10 minutes.
const maxTokens = 64000

// requestTimeout is a backstop under the Run's own context.
const requestTimeout = 15 * time.Minute

type LLM struct {
	client sdk.Client
}

// New reads credentials from the environment (ANTHROPIC_API_KEY, or a profile from `ant
// auth login`). The SDK does not retry: the agent loop does, so retries show in
// the Trace.
func New(opts ...option.RequestOption) *LLM {
	opts = append([]option.RequestOption{option.WithMaxRetries(0), option.WithRequestTimeout(requestTimeout)}, opts...)
	return &LLM{client: sdk.NewClient(opts...)}
}

// Send goes through the Beta Messages endpoint for the server-side refusal fallback. The
// caller's span gains the provider, the token ceiling, the model that answered, and why a
// call failed.
func (l *LLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(semconv.GenAIProviderNameAnthropic, semconv.GenAIRequestMaxTokens(maxTokens))
	params := sdk.BetaMessageNewParams{
		Model:     req.Model,
		MaxTokens: maxTokens,
		Betas:     []sdk.AnthropicBeta{sdk.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: sdk.BetaFallbacksParamOfDefault(),
		// The automatic breakpoint follows the conversation; the system prompt's own
		// keeps it cached for every Run of its kind, and a stable block's (Block.Cached)
		// for every Run of one User.
		CacheControl: sdk.NewBetaCacheControlEphemeralParam(),
		OutputConfig: sdk.BetaOutputConfigParam{Effort: sdk.BetaOutputConfigEffort(req.Effort)},
		// The default, omitted, streams nothing while the model thinks (ADR 0024).
		Thinking: sdk.BetaThinkingConfigParamUnion{OfAdaptive: &sdk.BetaThinkingConfigAdaptiveParam{
			Display: sdk.BetaThinkingConfigAdaptiveDisplaySummarized,
		}},
	}
	if req.System != "" {
		params.System = []sdk.BetaTextBlockParam{{Text: req.System, CacheControl: sdk.NewBetaCacheControlEphemeralParam()}}
	}
	for _, t := range req.Tools {
		tool, err := toolParam(t)
		if err != nil {
			return agent.Response{}, err
		}
		params.Tools = append(params.Tools, tool)
	}
	for _, m := range req.Messages {
		msg, err := messageParam(m)
		if err != nil {
			return agent.Response{}, err
		}
		params.Messages = append(params.Messages, msg)
	}

	stream := l.client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var msg sdk.BetaMessage
	var err error
	thoughts := 0
	for err == nil && stream.Next() {
		ev := stream.Current()
		if err = msg.Accumulate(ev); err == nil && req.Live != nil {
			live(req.Live, ev, &thoughts)
		}
	}
	err = cmp.Or(err, stream.Err())
	if err == nil && msg.StopReason == "" {
		err = fmt.Errorf("the stream ended before the model stopped: %w", io.ErrUnexpectedEOF)
	}
	if err != nil {
		if ctx.Err() == nil { // a call the caller cut off didn't fail
			span.SetAttributes(semconv.ErrorTypeKey.String(errorType(err)))
		}
		return agent.Response{}, classify(ctx, err)
	}
	// A fallback hands the answer to another model than the one asked.
	span.SetAttributes(semconv.GenAIResponseModel(msg.Model))
	resp := agent.Response{
		StopReason: agent.StopReason(msg.StopReason),
		Usage: agent.Usage{
			Input:      msg.Usage.InputTokens,
			Output:     msg.Usage.OutputTokens,
			Thinking:   msg.Usage.OutputTokensDetails.ThinkingTokens,
			CacheRead:  msg.Usage.CacheReadInputTokens,
			CacheWrite: msg.Usage.CacheCreationInputTokens,
			Ceiling:    maxTokens,
		},
	}
	if d := msg.StopDetails; d.Category != "" && d.Explanation != "" {
		resp.Refusal = fmt.Sprintf("%s: %s", d.Category, d.Explanation)
	} else {
		resp.Refusal = cmp.Or(string(d.Category), d.Explanation)
	}
	// A model that declined mid-answer handed over at a fallback block: of what it wrote
	// before, only text goes back, so its thinking isn't replayed (the API rejects it)
	// and its tool calls aren't run.
	last := -1
	for i, b := range msg.Content {
		if b.Type == "fallback" {
			last = i
		}
	}
	for i, b := range msg.Content {
		if i < last && b.Type != "text" {
			continue
		}
		block := agent.Block{Type: agent.BlockOther, Raw: json.RawMessage(b.RawJSON())}
		switch v := b.AsAny().(type) {
		case sdk.BetaTextBlock:
			block.Type, block.Text = agent.BlockText, v.Text
		case sdk.BetaToolUseBlock:
			block.Type, block.ToolUseID, block.ToolName, block.Input = agent.BlockToolUse, v.ID, v.Name, json.RawMessage(v.JSON.Input.Raw())
		}
		resp.Content = append(resp.Content, block)
	}
	return resp, nil
}

// live passes on the thinking's text, each thinking block after the first a paragraph
// apart, and the start and each piece of what follows; `thoughts` counts the thinking
// blocks begun.
func live(send func(agent.Sign), ev sdk.BetaRawMessageStreamEventUnion, thoughts *int) {
	switch e := ev.AsAny().(type) {
	case sdk.BetaRawContentBlockStartEvent:
		switch e.ContentBlock.AsAny().(type) {
		case sdk.BetaThinkingBlock, sdk.BetaRedactedThinkingBlock:
			if *thoughts++; *thoughts > 1 {
				send(agent.Sign{Kind: agent.SignThought, Text: "\n\n"})
			}
		default:
			send(agent.Sign{Kind: agent.SignWritten})
		}
	case sdk.BetaRawContentBlockDeltaEvent:
		switch d := e.Delta.AsAny().(type) {
		case sdk.BetaThinkingDelta:
			send(agent.Sign{Kind: agent.SignThought, Text: d.Thinking})
		case sdk.BetaSignatureDelta:
		default:
			send(agent.Sign{Kind: agent.SignWritten})
		}
	}
}

func toolParam(t agent.ToolSpec) (sdk.BetaToolUnionParam, error) {
	var schema map[string]any
	if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
		return sdk.BetaToolUnionParam{}, fmt.Errorf("input schema of tool %s: %w", t.Name, err)
	}
	input := sdk.BetaToolInputSchemaParam{Properties: schema["properties"], ExtraFields: map[string]any{}}
	if required, ok := schema["required"].([]any); ok {
		for _, r := range required {
			if name, ok := r.(string); ok {
				input.Required = append(input.Required, name)
			}
		}
	}
	for k, v := range schema {
		if k != "type" && k != "properties" && k != "required" {
			input.ExtraFields[k] = v
		}
	}
	return sdk.BetaToolUnionParam{OfTool: &sdk.BetaToolParam{
		Name:        t.Name,
		Description: sdk.String(t.Description),
		InputSchema: input,
	}}, nil
}

func messageParam(m agent.Message) (sdk.BetaMessageParam, error) {
	var blocks []sdk.BetaContentBlockParamUnion
	for _, b := range m.Content {
		block, err := blockParam(b)
		if err != nil {
			return sdk.BetaMessageParam{}, err
		}
		blocks = append(blocks, block)
	}
	if m.Role == agent.RoleAssistant {
		return sdk.BetaMessageParam{OfAssistant: &sdk.BetaAssistantMessageParam{Content: blocks}}, nil
	}
	return sdk.NewBetaUserMessage(blocks...), nil
}

func blockParam(b agent.Block) (sdk.BetaContentBlockParamUnion, error) {
	if len(b.Raw) > 0 {
		// The model's own block, thinking included, goes back unchanged.
		var u sdk.BetaContentBlockUnion
		if err := json.Unmarshal(b.Raw, &u); err != nil {
			return sdk.BetaContentBlockParamUnion{}, fmt.Errorf("replay content block: %w", err)
		}
		return u.ToParam(), nil
	}
	switch b.Type {
	case agent.BlockText:
		block := sdk.NewBetaTextBlock(b.Text)
		if b.Cached {
			block.OfText.CacheControl = sdk.NewBetaCacheControlEphemeralParam()
		}
		return block, nil
	case agent.BlockToolUse:
		return sdk.NewBetaToolUseBlock(b.ToolUseID, b.Input, b.ToolName), nil
	case agent.BlockToolResult:
		return sdk.NewBetaToolResultBlock(b.ToolUseID, b.Text, b.IsError), nil
	default:
		return sdk.BetaContentBlockParamUnion{}, fmt.Errorf("cannot send a %s block without its raw form", b.Type)
	}
}

// classify marks as worth retrying the rate limits, timeouts, overloaded or failing
// servers, and the network.
func classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	var apiErr *sdk.Error
	if !errors.As(err, &apiErr) {
		// Reaching the API failed: the network, or a timeout. Anything else (a request
		// that can't be built) fails the same way every time.
		var netErr net.Error
		if errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) {
			return &agent.RetryableError{Err: err}
		}
		return err
	}
	switch code := apiErr.StatusCode; {
	case code == http.StatusRequestTimeout, code == http.StatusConflict,
		code == http.StatusTooManyRequests, code >= 500, retryableMidStream(apiErr):
		return &agent.RetryableError{Err: err, After: retryAfter(apiErr.Response)}
	}
	return err
}

// retryableMidStream says whether an error event that came after the stream's 200 is
// worth retrying: its type is all that says what went wrong.
func retryableMidStream(apiErr *sdk.Error) bool {
	if apiErr.StatusCode >= 400 {
		return false
	}
	switch apiErr.Type() {
	case sdk.ErrorTypeRateLimitError, sdk.ErrorTypeTimeoutError, sdk.ErrorTypeAPIError, sdk.ErrorTypeOverloadedError:
		return true
	}
	return false
}

// errorType is the API's status code, or its error type for one mid-stream, a timeout, a
// stream cut off, or else the Go error's type.
func errorType(err error) string {
	if apiErr, ok := errors.AsType[*sdk.Error](err); ok {
		if apiErr.StatusCode < 400 {
			return string(apiErr.Type())
		}
		return strconv.Itoa(apiErr.StatusCode)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "stream_cut"
	}
	return fmt.Sprintf("%T", err)
}

// retryAfter reads seconds.
func retryAfter(res *http.Response) time.Duration {
	if res == nil {
		return 0
	}
	if secs, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
		return time.Duration(secs) * time.Second
	}
	return 0
}
