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
// signed-in learns who they are on the way in (asked and seen); for any other, `whoAsks`
// finds out, as those routes do, keeping a session it renews. A failure quotes its
// span's trace.
func errorPages(clk clock.Clock, log *slog.Logger, whoAsks func(http.Handler) http.Handler, next http.Handler) http.Handler {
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
		if !v.asked {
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

// visit is who a request's error page speaks to, as the handlers learn it on the way in.
type visit struct {
	// asked is whether a route for the signed-in took the request, finding out who asks.
	asked bool
	// ctx is the request's context once it found a signed-in User, nil until then; it
	// speaks their Language once they have `chosen` it.
	ctx    context.Context
	chosen bool
}

type visitKey struct{}

// asked marks that a route for the signed-in, `next`, takes the request: what it finds
// out, through seen, is all an error page learns of who asks.
func asked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v, ok := r.Context().Value(visitKey{}).(*visit); ok {
			v.asked = true
		}
		next.ServeHTTP(w, r)
	})
}

// seen records the request's context, a signed-in User's, for its error page, and whether
// their Language is `chosen` by now, then serves `next`.
func seen(chosen bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v, ok := r.Context().Value(visitKey{}).(*visit); ok {
			v.ctx, v.chosen = r.Context(), chosen
		}
		next.ServeHTTP(w, r)
	})
}

// cookieJar answers nothing but keeps the cookies a handler sets, in `header`.
type cookieJar struct{ header http.Header }

func (j cookieJar) Header() http.Header         { return j.header }
func (j cookieJar) Write(b []byte) (int, error) { return len(b), nil }
func (j cookieJar) WriteHeader(int)             {}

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
