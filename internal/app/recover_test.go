package app

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/web"
)

// A panicking handler is answered as a server error, as the bar holds for any failure:
// the span an error, the page quoting the trace id, and one logged line with the stack.
// The std log package would leave Grafana holding nothing of it.
func TestAPanickingHandlerIsAServerError(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })
	logged := &bytes.Buffer{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(w http.ResponseWriter, _ *http.Request) {
		panic("unknown Target zucchini")
	})
	handler := otelhttp.NewHandler(through(mux, spanNamed, recovered(slog.New(slog.NewTextHandler(logged, nil)))),
		"request", otelhttp.WithTracerProvider(tp))

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if res.Code != http.StatusInternalServerError {
		t.Errorf("the panic answered %d, want 500", res.Code)
	}
	if len(spans.GetSpans()) != 1 {
		t.Fatalf("%d spans, want the request's; spans: %v", len(spans.GetSpans()), spans.GetSpans())
	}
	request := spans.GetSpans()[0]
	if request.Name != "GET /boom" {
		t.Errorf("the request span is named %q, want %q: recovered must sit inside spanNamed", request.Name, "GET /boom")
	}
	if request.Status.Code != codes.Error {
		t.Errorf("the request span's status %s, want error", request.Status.Code)
	}
	if id := request.SpanContext.TraceID().String(); !strings.Contains(res.Body.String(), id) {
		t.Errorf("the error page %q doesn't show the trace id %s", res.Body.String(), id)
	}
	for _, want := range []string{"a handler panicked", "unknown Target zucchini", "goroutine"} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("the logged line %q doesn't hold %q", logged.String(), want)
		}
	}
}

// A failure a page request meets is answered with the failed page, VOID, quoting its
// trace for a report.
func TestAFailedPageQuotesItsTrace(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(w http.ResponseWriter, _ *http.Request) {
		panic("unknown Target zucchini")
	})
	// No one is signed in: finding out who asks answers nothing.
	signedOut := func(http.Handler) http.Handler { return http.NotFoundHandler() }
	clk := clock.NewManual(time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC))
	handler := otelhttp.NewHandler(through(mux, web.InBrowserLanguage, errorPages(clk, log, signedOut), recovered(log)),
		"request", otelhttp.WithTracerProvider(tp))

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if res.Code != http.StatusInternalServerError {
		t.Errorf("the failure answered %d, want 500", res.Code)
	}
	if ct := res.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("the failure answered %q, want the failed page", ct)
	}
	body := res.Body.String()
	for _, want := range []string{"Something went wrong", `class="stamp stamp-void"`, spans.GetSpans()[0].SpanContext.TraceID().String()} {
		if !strings.Contains(body, want) {
			t.Errorf("the failed page doesn't hold %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "zucchini") {
		t.Errorf("the failed page shows what went wrong to the User:\n%s", body)
	}
}
