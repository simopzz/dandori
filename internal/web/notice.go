package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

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

type floatingNotice struct {
	Text   string
	Action *NoticeAction `json:",omitempty"`
}

// redirectWithNotice's page shows `n` once: a reload of it, or Back to it, doesn't.
func redirectWithNotice(w http.ResponseWriter, r *http.Request, path string, n floatingNotice) {
	if n.Text != "" {
		if b, err := json.Marshal(n); err == nil {
			http.SetCookie(w, noticeCookieOf(r, base64.RawURLEncoding.EncodeToString(b), 0))
		}
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

// noticeCookieOf with `maxAge` -1 deletes the cookie.
func noticeCookieOf(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: noticeCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode,
	}
}

// NoticeShownOnce forgets the floating Notice once the page it lands on renders. A
// fragment htmx swaps into part of a page, or a redirect on, as to sign in, leaves it for
// the page after. So does what isn't a page, as the service worker the browser checks for
// on its own, even between a redirect and the page.
func NoticeShownOnce(next http.Handler) http.Handler {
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

// forgetsNotice leaves the cookie on what shows no page.
type forgetsNotice struct {
	http.ResponseWriter
	r           *http.Request
	wroteHeader bool
}

func (f *forgetsNotice) WriteHeader(status int) {
	if !f.wroteHeader {
		f.wroteHeader = true
		isRedirect := status >= 300 && status < 400
		if !isRedirect && strings.HasPrefix(f.Header().Get("Content-Type"), "text/html") {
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

// WithNotice is for a page that confirms something without a redirect, such as the
// Ingredient just picked.
func WithNotice(ctx context.Context, text string) context.Context {
	return withNotice(ctx, floatingNotice{Text: text})
}

func withNotice(ctx context.Context, n floatingNotice) context.Context {
	return context.WithValue(ctx, noticeKey{}, n)
}

// noticeOf's Text is "" for none.
func noticeOf(ctx context.Context) floatingNotice {
	n, _ := ctx.Value(noticeKey{}).(floatingNotice)
	return n
}

// FragmentWithNotice's Notice shows over the page, an open sheet included. `c` is nil for
// an answer that only confirms.
func FragmentWithNotice(c templ.Component, text string) templ.Component {
	return fragmentWithNotice(c, floatingNotice{Text: text})
}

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
