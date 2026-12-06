package app

import (
	"log/slog"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// errorPages answers a page request that `next` answers with a plain-text error, such as
// http.NotFound, httpx.ServerError or the mux's own 404 and 405, with web.ErrorPage
// instead, keeping its status. A refused form (422) already answers with its page, and a
// request swapping part of a page keeps the plain text, so a whole page never lands
// inside it. `signedIn` tells whether the request comes from a signed-in User, as no
// handler has said so for a route that doesn't exist; a failure quotes its span's trace.
func errorPages(clk clock.Clock, log *slog.Logger, signedIn func(*http.Request) bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpx.IsPartial(r) {
			next.ServeHTTP(w, r)
			return
		}
		cw := &errorCatcher{ResponseWriter: w}
		next.ServeHTTP(cw, r)
		if cw.caught == 0 {
			return
		}
		kind := web.ErrorKindOf(cw.caught)
		var traceID string
		if sc := trace.SpanContextFromContext(r.Context()); kind == web.Failed && sc.IsValid() {
			traceID = sc.TraceID().String()
		}
		httpx.Render(w, r, log, cw.caught, web.ErrorPage(kind, cw.caught, signedIn(r), traceID, clk.Now()))
	})
}

// errorCatcher passes an answer through, but for a plain-text error, whose status it
// keeps in `caught` and whose body it drops, for errorPages to answer in its place.
type errorCatcher struct {
	http.ResponseWriter
	caught int
}

func (c *errorCatcher) WriteHeader(status int) {
	if status >= http.StatusBadRequest && status != http.StatusUnprocessableEntity &&
		strings.HasPrefix(c.Header().Get("Content-Type"), "text/plain") {
		c.caught = status
		return
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *errorCatcher) Write(b []byte) (int, error) {
	if c.caught != 0 {
		return len(b), nil
	}
	return c.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the writer under it, to flush a Run's events.
func (c *errorCatcher) Unwrap() http.ResponseWriter { return c.ResponseWriter }
