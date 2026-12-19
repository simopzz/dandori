package web

import (
	"log/slog"
	"net/http"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/httpx"
)

// Answer is the answer to a write, as ADR-0009 has it. To htmx, it is Fragment followed
// by Notice in a floating Notice, with Trigger in HX-Trigger. To a plain browser, it is a
// redirect to RedirectTo, whose page says Notice, when that is set, or else Page, saying
// Notice. A boosted form, which swaps the whole body, and one with neither Fragment nor
// Trigger, get what a plain browser does.
type Answer struct {
	// Status is 200 when unset.
	Status                      int
	Page, Fragment              templ.Component
	Notice, Trigger, RedirectTo string
	// NoticeAction, unless nil, is what the Notice offers, such as Undo, which keeps it
	// until the User acts on it or closes it.
	NoticeAction *NoticeAction
}

// Redirects reports whether `a` answers `r` with its redirect whatever its Page and
// Fragment, so a write needn't load what they show.
func (a Answer) Redirects(r *http.Request) bool {
	return a.RedirectTo != "" && !httpx.IsPartial(r)
}

func (a Answer) Write(w http.ResponseWriter, r *http.Request, log *slog.Logger) {
	status := a.Status
	if status == 0 {
		status = http.StatusOK
	}
	if httpx.IsPartial(r) && (a.Fragment != nil || a.Trigger != "") {
		if a.Trigger != "" {
			w.Header().Set("HX-Trigger", a.Trigger)
		}
		body := a.Fragment
		if body == nil {
			body = templ.NopComponent
		}
		if a.Notice != "" {
			body = fragmentWithNotice(a.Fragment, a.notice())
		}
		httpx.Render(w, r, log, status, body)
		return
	}
	if a.RedirectTo != "" { // a plain browser, or htmx from a boosted form
		redirectWithNotice(w, r, a.RedirectTo, a.notice())
		return
	}
	if status == http.StatusUnprocessableEntity {
		// The URL posted to may have no page, or lack the form's query, so a reload would
		// miss it.
		w.Header().Set("HX-Push-Url", "false")
	}
	if a.Notice != "" {
		r = r.WithContext(withNotice(r.Context(), a.notice()))
	}
	httpx.Render(w, r, log, status, a.Page)
}

func (a Answer) notice() floatingNotice {
	return floatingNotice{Text: a.Notice, Action: a.NoticeAction}
}
