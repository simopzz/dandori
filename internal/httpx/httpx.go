// Package httpx holds the small HTTP helpers every feature's handlers share.
package httpx

import (
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/telemetry"
)

// PathID answers 404 if {id} is not a number.
func PathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return ParseID(w, r, r.PathValue("id"))
}

// ParseID answers 404 if `typed` is not a number.
func ParseID(w http.ResponseWriter, r *http.Request, typed string) (int64, bool) {
	id, err := strconv.ParseInt(typed, 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// SelfRefreshHeader marks a request htmx makes on its own to refresh a page, which the
// User didn't ask for.
const SelfRefreshHeader = "Dandori-Self-Refresh"

func IsSelfRefresh(r *http.Request) bool { return r.Header.Get(SelfRefreshHeader) != "" }

// IsHTMX includes a boosted request, and the one htmx sends on Back or Forward, which has
// no HX-Request.
func IsHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" || isBackOrForward(r) }

func isBackOrForward(r *http.Request) bool {
	return r.Header.Get("HX-History-Restore-Request") == "true"
}

// OpensPage reports whether `r` opens a page at its address: a plain browser's, a boosted
// link's or Back's, not one htmx sent to refresh or swap part of the page it is on.
func OpensPage(r *http.Request) bool {
	return !IsHTMX(r) || r.Header.Get("HX-Boosted") == "true" || isBackOrForward(r)
}

// IsPartial reports whether htmx sent `r` to swap part of a page, so a fragment answers
// it: not a boosted one, swapping the whole body, which is answered as a plain browser
// is. htmx 4 marks a request that uses hx-select "full" too, so that one gets the whole
// page to select from, even with an hx-target.
func IsPartial(r *http.Request) bool {
	return IsHTMX(r) && r.Header.Get("HX-Request-Type") != "full"
}

func Render(w http.ResponseWriter, r *http.Request, log *slog.Logger, status int, page templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := page.Render(r.Context(), w); err != nil {
		log.ErrorContext(r.Context(), "render", "path", r.URL.Path, "err", err)
	}
}

// IsHTTPS counts Caddy's X-Forwarded-Proto.
func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// Cookie lasts the browser's session with `maxAge` 0, and is deleted with -1.
func Cookie(r *http.Request, name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: IsHTTPS(r), SameSite: http.SameSiteLaxMode,
	}
}

// ServerError answers 500 without the details but with the span's trace id, for a report
// to quote.
func ServerError(w http.ResponseWriter, r *http.Request, log *slog.Logger, what string, err error) {
	log.ErrorContext(r.Context(), what, "err", err)
	msg := "Something went wrong; see the server log."
	if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
		msg += "\nTrace " + sc.TraceID().String()
	}
	http.Error(w, msg, http.StatusInternalServerError)
}

// Refusal is in English for whoever reads the span. Each feature names its own.
type Refusal string

// Refused records the fields of `errs` after `reason`, never what the User typed.
func Refused(r *http.Request, reason Refusal, errs map[string]string) {
	s := string(reason)
	if len(errs) > 0 {
		s += ": " + strings.Join(slices.Sorted(maps.Keys(errs)), ", ")
	}
	trace.SpanFromContext(r.Context()).SetAttributes(telemetry.Refusal.String(s))
}
