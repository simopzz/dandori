package app

import (
	"context"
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
// inside it. The page speaks to whoever asked as the signed-in pages would: in the User's
// Language, with the tabs once they have chosen it, their id for Faro. A route for the
// signed-in learns who they are on the way in (forSignedIn and userNoted); for any other,
// `whoAsks` finds out, as those routes do, keeping a session it renews. A failure quotes
// its span's trace.
func errorPages(clk clock.Clock, log *slog.Logger, whoAsks middleware) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if httpx.IsPartial(r) {
				next.ServeHTTP(w, r)
				return
			}
			v := &visit{}
			r = r.WithContext(context.WithValue(r.Context(), visitKey{}, v))
			cw := &errorCatcher{ResponseWriter: w}
			next.ServeHTTP(cw, r)
			if cw.caught == 0 {
				return
			}
			if !v.forSignedIn {
				jar := cookieJar{header: http.Header{}}
				whoAsks(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(jar, r)
				for _, c := range jar.header.Values("Set-Cookie") {
					w.Header().Add("Set-Cookie", c)
				}
			}
			if v.ctx != nil {
				r = r.WithContext(v.ctx)
			}
			kind := web.ErrorKindOf(cw.caught)
			var traceID string
			if sc := trace.SpanContextFromContext(r.Context()); kind == web.Failed && sc.IsValid() {
				traceID = sc.TraceID().String()
			}
			httpx.Render(w, r, log, cw.caught, web.ErrorPage(kind, cw.caught, v.ctx != nil, v.chosen, traceID, clk.Now()))
		})
	}
}

type visit struct {
	// forSignedIn is whether a route for the signed-in took the request, finding out
	// who asks.
	forSignedIn bool
	// ctx is nil until the request found a signed-in User; it speaks their Language once
	// they have `chosen` it.
	ctx    context.Context
	chosen bool
}

type visitKey struct{}

// forSignedIn marks that a route for the signed-in takes the request: what it finds out,
// through userNoted and languageNoted, is all an error page learns of who asks.
func forSignedIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v, ok := r.Context().Value(visitKey{}).(*visit); ok {
			v.forSignedIn = true
		}
		next.ServeHTTP(w, r)
	})
}

func userNoted(next http.Handler) http.Handler { return noted(next, false) }

func languageNoted(next http.Handler) http.Handler { return noted(next, true) }

func noted(next http.Handler, languageChosen bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v, ok := r.Context().Value(visitKey{}).(*visit); ok {
			v.ctx, v.chosen = r.Context(), languageChosen
		}
		next.ServeHTTP(w, r)
	})
}

type cookieJar struct{ header http.Header }

func (j cookieJar) Header() http.Header         { return j.header }
func (j cookieJar) Write(b []byte) (int, error) { return len(b), nil }
func (j cookieJar) WriteHeader(int)             {}

// errorCatcher keeps a plain-text error's status in `caught` and drops its body, for
// errorPages to answer in its place.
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
