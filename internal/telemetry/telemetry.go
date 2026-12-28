// Package telemetry sends the server's spans and logs over OTLP to wherever
// OTEL_EXPORTER_OTLP_ENDPOINT points, with OTEL_EXPORTER_OTLP_HEADERS' token: Grafana
// Cloud in production. It is ops-level: what the server did, beside the Kitchen Ledger's
// record of what happened in the kitchen. Without an endpoint, as locally and in tests,
// nothing is exported. With DANDORI_PYROSCOPE_URL too, and its user and token, it pushes
// continuous profiles to Grafana Cloud Profiles, and a root span links to its own.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	otelpyroscope "github.com/grafana/otel-profiling-go"
	"github.com/grafana/pyroscope-go"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/simopzz/dandori/internal/db"
)

type Telemetry struct {
	// TracerProvider makes no spans without an endpoint.
	TracerProvider trace.TracerProvider
	// LoggerProvider is nil without an endpoint.
	LoggerProvider log.LoggerProvider
	shutdown       []func(context.Context) error
}

// The OTLP exporters read the endpoint and its headers themselves.
func Setup(ctx context.Context) (*Telemetry, error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return &Telemetry{TracerProvider: noop.NewTracerProvider()}, nil
	}
	res, err := Resource(ctx)
	if err != nil {
		return nil, err
	}
	spans, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	records, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(spans), sdktrace.WithResource(res))
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(records)), sdklog.WithResource(res))
	t := &Telemetry{TracerProvider: tp, LoggerProvider: lp, shutdown: []func(context.Context) error{tp.Shutdown, lp.Shutdown}}
	profilesURL := os.Getenv("DANDORI_PYROSCOPE_URL")
	if profilesURL == "" {
		return t, nil
	}
	profiler, err := pyroscope.Start(pyroscope.Config{
		ApplicationName:   "dandori",
		Tags:              profileTags(res),
		ServerAddress:     profilesURL,
		BasicAuthUser:     os.Getenv("DANDORI_PYROSCOPE_USER"),
		BasicAuthPassword: os.Getenv("DANDORI_PYROSCOPE_TOKEN"),
		Logger:            uploadErrorLogger{Logger(os.Stderr, lp)},
		ProfileTypes: []pyroscope.ProfileType{
			pyroscope.ProfileCPU,
			pyroscope.ProfileAllocObjects, pyroscope.ProfileAllocSpace,
			pyroscope.ProfileInuseObjects, pyroscope.ProfileInuseSpace,
			pyroscope.ProfileGoroutines,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("profiles: %w", err)
	}
	t.TracerProvider = otelpyroscope.NewTracerProvider(tp)
	// The profiler goes first, so its last upload is logged while the logs still export.
	// Stop alone drops the last window's heap and goroutine profiles, and may drop queued
	// uploads: Flush waits for them.
	stop := func(context.Context) error { profiler.Flush(true); return profiler.Stop() }
	t.shutdown = append([]func(context.Context) error{stop}, t.shutdown...)
	return t, nil
}

// A profile carries the span's service.version and deployment.environment.name, under the
// same names, so it is filtered like a span.
func profileTags(res *resource.Resource) map[string]string {
	tags := map[string]string{}
	for _, k := range []attribute.Key{"service.version", "deployment.environment.name"} {
		if v, ok := res.Set().Value(k); ok {
			tags[string(k)] = v.AsString()
		}
	}
	return tags
}

// pyroscope-go's info and debug lines are dropped.
type uploadErrorLogger struct{ log *slog.Logger }

func (l uploadErrorLogger) Infof(string, ...any)  {}
func (l uploadErrorLogger) Debugf(string, ...any) {}
func (l uploadErrorLogger) Errorf(format string, args ...any) {
	l.log.Error("profiles: " + fmt.Sprintf(format, args...))
}

// The attributes Dandori puts on a request's span, listed in docs/agents/grafana.md.
const (
	UserID         attribute.Key = "dandori.user.id"
	SignedIn       attribute.Key = "dandori.signed_in"
	Language       attribute.Key = "dandori.language"
	HTMX           attribute.Key = "dandori.htmx"
	HTMXBoosted    attribute.Key = "dandori.htmx.boosted"
	Refusal        attribute.Key = "dandori.refusal"
	AcceptLanguage attribute.Key = "http.request.header.accept-language"
	ReferringHost  attribute.Key = "dandori.referring_host"
)

// DemoMilestone is on the demo's own spans, as docs/agents/grafana.md lists them.
const DemoMilestone attribute.Key = "dandori.demo.milestone"

// The attributes Dandori puts on a Run's span and on its calls to the model, as
// docs/agents/grafana.md lists them.
const (
	RunID     attribute.Key = "dandori.run.id"
	RunKind   attribute.Key = "dandori.run.kind"
	RunStatus attribute.Key = "dandori.run.status"
)

// Version is set at build with -ldflags
// "-X github.com/simopzz/dandori/internal/telemetry.Version=<sha>".
var Version = "dev"

func ShortVersion() string { return Version[:min(len(Version), 7)] }

// The environment's OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES, last, win.
func Resource(ctx context.Context) (*resource.Resource, error) {
	return resource.New(ctx, resource.WithTelemetrySDK(),
		resource.WithAttributes(attribute.String("service.name", "dandori"), attribute.String("service.version", Version)),
		resource.WithFromEnv())
}

func (t *Telemetry) Shutdown(ctx context.Context) error {
	var errs []error
	for _, shutdown := range t.shutdown {
		errs = append(errs, shutdown(ctx))
	}
	return errors.Join(errs...)
}

// A line Logger logs with a span's context carries the span's ids, trace_id and span_id,
// on `w`, so it links to the span; the OTLP record carries them as its own. A line logged
// in a signed-in User's request carries their id, dandori.user.id, on both,
// unless WithUserUnnamed.
func Logger(w io.Writer, logs log.LoggerProvider) *slog.Logger {
	var h slog.Handler = adding{slog.NewTextHandler(w, nil), spanIDs}
	if logs != nil {
		h = slog.NewMultiHandler(h, otelslog.NewHandler("github.com/simopzz/dandori", otelslog.WithLoggerProvider(logs)))
	}
	return slog.New(adding{h, userID})
}

func spanIDs(ctx context.Context) []slog.Attr {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		return []slog.Attr{slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String())}
	}
	return nil
}

type userUnnamedKey struct{}

// WithUserUnnamed keeps the User's id off the request's spans and log lines, and off
// those of the Runs it starts.
func WithUserUnnamed(ctx context.Context) context.Context {
	return context.WithValue(ctx, userUnnamedKey{}, true)
}

func UserUnnamed(ctx context.Context) bool { return ctx.Value(userUnnamedKey{}) != nil }

// NameUser puts the User's id on `span`, unless `ctx` is WithUserUnnamed.
func NameUser(ctx context.Context, span trace.Span, userID string) {
	if !UserUnnamed(ctx) {
		span.SetAttributes(UserID.String(userID))
	}
}

func userID(ctx context.Context) []slog.Attr {
	if id, ok := db.UserID(ctx); ok && !UserUnnamed(ctx) {
		return []slog.Attr{slog.String(string(UserID), id)}
	}
	return nil
}

type adding struct {
	slog.Handler
	attrs func(context.Context) []slog.Attr
}

func (h adding) Handle(ctx context.Context, r slog.Record) error {
	if attrs := h.attrs(ctx); len(attrs) > 0 {
		r = r.Clone()
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx, r)
}

func (h adding) WithAttrs(attrs []slog.Attr) slog.Handler {
	return adding{h.Handler.WithAttrs(attrs), h.attrs}
}

func (h adding) WithGroup(name string) slog.Handler {
	return adding{h.Handler.WithGroup(name), h.attrs}
}
