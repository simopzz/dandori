package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/httpx"
)

// noticeCookie carries the floating Notice of a plain post across its redirect, to the
// page it lands on, which shows it once.
const noticeCookie = "notice"

// NoticeAction is what a floating Notice offers beside its Close, such as Undo: a button
// named Label posting Fields to URL, as a plain form, so the page it lands on says what
// it did. A Notice offering one stays until the User acts on it or closes it.
type NoticeAction struct {
	Label, URL string
	Fields     url.Values
}

// floatingNotice is a floating Notice: its Text, and what it offers, if anything.
type floatingNotice struct {
	Text   string
	Action *NoticeAction `json:",omitempty"`
}

// redirectWithNotice answers a plain post with a redirect to `path`, whose page shows
// `n`, once: a reload of that page, or Back to it, doesn't show it.
func redirectWithNotice(w http.ResponseWriter, r *http.Request, path string, n floatingNotice) {
	if n.Text != "" {
		if b, err := json.Marshal(n); err == nil {
			http.SetCookie(w, noticeCookieOf(r, base64.RawURLEncoding.EncodeToString(b), 0))
		}
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

// noticeCookieOf is the notice cookie holding `value`, or with `maxAge` -1 its deletion.
func noticeCookieOf(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: noticeCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode,
	}
}

// Notices hands the floating Notice redirectWithNotice left to the page r asks for, for
// Layout to show, and forgets it once that page renders. A fragment htmx swaps into part
// of a page, or a redirect on, as to sign in, leaves it for the page after.
func Notices(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(noticeCookie)
		if err != nil || r.Method != http.MethodGet || r.Header.Get("HX-Request-Type") == "partial" {
			next.ServeHTTP(w, r)
			return
		}
		var n floatingNotice
		if b, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil && json.Unmarshal(b, &n) == nil && n.Text != "" {
			r = r.WithContext(withNotice(r.Context(), n))
		}
		next.ServeHTTP(&forgetsNotice{ResponseWriter: w, r: r}, r)
	})
}

// forgetsNotice deletes the notice cookie with the response's header, unless the response
// is a redirect, which shows no page.
type forgetsNotice struct {
	http.ResponseWriter
	r           *http.Request
	wroteHeader bool
}

func (f *forgetsNotice) WriteHeader(status int) {
	if !f.wroteHeader {
		f.wroteHeader = true
		if status < 300 || status >= 400 {
			http.SetCookie(f.ResponseWriter, noticeCookieOf(f.r, "", -1))
		}
	}
	f.ResponseWriter.WriteHeader(status)
}

func (f *forgetsNotice) Write(b []byte) (int, error) {
	if !f.wroteHeader {
		f.WriteHeader(http.StatusOK)
	}
	return f.ResponseWriter.Write(b)
}

type noticeKey struct{}

// WithNotice is `ctx` with `text` for Layout to show in a floating Notice, for a page
// that confirms something without a redirect, such as the Ingredient just picked.
func WithNotice(ctx context.Context, text string) context.Context {
	return withNotice(ctx, floatingNotice{Text: text})
}

// withNotice is `ctx` with `n` for Layout to show.
func withNotice(ctx context.Context, n floatingNotice) context.Context {
	return context.WithValue(ctx, noticeKey{}, n)
}

// noticeOf is the floating Notice the page in `ctx` shows, its Text "" for none.
func noticeOf(ctx context.Context) floatingNotice {
	n, _ := ctx.Value(noticeKey{}).(floatingNotice)
	return n
}

// FragmentWithNotice is `c`, a fragment htmx swaps, followed by a floating Notice saying
// `text`, which htmx shows over the page, an open sheet included. `c` is nil for an
// answer that only confirms.
func FragmentWithNotice(c templ.Component, text string) templ.Component {
	return fragmentWithNotice(c, floatingNotice{Text: text})
}

// fragmentWithNotice is FragmentWithNotice showing `n`.
func fragmentWithNotice(c templ.Component, n floatingNotice) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if c != nil {
			if err := c.Render(ctx, w); err != nil {
				return err
			}
		}
		return noticePartial(n).Render(ctx, w)
	})
}
