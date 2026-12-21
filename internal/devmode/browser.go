package devmode

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"

	"github.com/simopzz/dandori/internal/htmlpage"
)

// browser posts as one without JavaScript would, so the seed writes only what the app's
// own forms take.
type browser struct {
	ctx     context.Context
	app     http.Handler
	email   string
	cookies map[string]*http.Cookie
}

func newBrowser(ctx context.Context, app http.Handler, email string) *browser {
	return &browser{ctx: ctx, app: app, email: email, cookies: map[string]*http.Cookie{}}
}

func (v *browser) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(v.ctx, method, path, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range v.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	v.app.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(v.cookies, c.Name)
		} else {
			v.cookies[c.Name] = c
		}
	}
	return rec
}

// get fails unless `path` answers 200.
func (v *browser) get(path string) (string, error) {
	rec := v.do(http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		return "", fmt.Errorf("%s: GET %s answered %d", v.email, path, rec.Code)
	}
	return rec.Body.String(), nil
}

// post fails unless the app takes `form`: a plain browser's post the app takes redirects,
// and `to` is where.
func (v *browser) post(path string, form url.Values) (to string, err error) {
	rec := v.do(http.MethodPost, path, form)
	if rec.Code != http.StatusSeeOther {
		return "", fmt.Errorf("%s: POST %s answered %d: %s", v.email, path, rec.Code, refusal(rec.Body.String()))
	}
	return rec.Header().Get("Location"), nil
}

var tag = regexp.MustCompile(`<[^>]*>`)

func refusal(page string) string { return short(pageText(page)) }

func pageText(page string) string {
	if _, main, ok := strings.Cut(page, "<main"); ok {
		page = main
	}
	return strings.Join(strings.Fields(html.UnescapeString(tag.ReplaceAllString("<"+page, " "))), " ")
}

func short(text string) string {
	if len(text) > 1500 {
		text = text[:1500] + "…"
	}
	return text
}

func (v *browser) form(path, id string) (htmlpage.Form, error) {
	page, err := v.get(path)
	if err != nil {
		return htmlpage.Form{}, err
	}
	return formOn(page, path, id)
}

func formOn(page, path, id string) (htmlpage.Form, error) {
	f, found, ids, err := htmlpage.FindForm(page, id)
	if err != nil {
		return f, err
	}
	if !found {
		return f, fmt.Errorf("%s has no form %q; its forms are %q", path, id, ids)
	}
	return f, nil
}

// submit keeps the form's fields as shown but for those `set` sets, and is where
// it redirects.
func (v *browser) submit(path, id string, set url.Values) (string, error) {
	f, err := v.form(path, id)
	if err != nil {
		return "", err
	}
	for field, values := range set {
		f.Values[field] = values
	}
	return v.post(f.Action, f.Values)
}

func (v *browser) link(path, text string) (string, error) {
	page, err := v.get(path)
	if err != nil {
		return "", err
	}
	href, found, err := htmlpage.FindLink(page, text)
	if err == nil && !found {
		err = fmt.Errorf("%s has no link showing %q", path, text)
	}
	return href, err
}

func (v *browser) signIn(mailbox *FakeAuth) error {
	if _, err := v.submit("/sign-in", "sign-in", url.Values{"email": {v.email}}); err != nil {
		return err
	}
	link, ok := mailbox.LastLink(v.email)
	if !ok {
		return fmt.Errorf("%s: no sign-in link was emailed", v.email)
	}
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	_, err = v.submit(u.RequestURI(), "confirm", nil)
	return err
}

// idIn reads what a redirect names a post made: "12" in "/runs/12" after "/runs/".
func idIn(to, prefix string) (string, error) {
	u, err := url.Parse(to)
	if err != nil {
		return "", err
	}
	id, ok := strings.CutPrefix(u.Path, prefix)
	if !ok || id == "" || strings.Contains(id, "/") {
		return "", fmt.Errorf("%q names nothing after %q", to, prefix)
	}
	return id, nil
}

// SignIn signs `email`, an invited User, in on `app` through its own sign-in pages, and
// is the session's cookies, for a browser to be handed.
func SignIn(ctx context.Context, app http.Handler, auth *FakeAuth, email string) ([]*http.Cookie, error) {
	b := newBrowser(ctx, app, email)
	if err := b.signIn(auth); err != nil {
		return nil, err
	}
	var cookies []*http.Cookie
	for _, c := range b.cookies {
		cookies = append(cookies, c)
	}
	return cookies, nil
}
