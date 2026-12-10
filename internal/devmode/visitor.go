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

// visitor is a User's browser without JavaScript, in-process: it asks `app` for pages and
// posts its forms with their cookies, as the User would, so the seed writes only what the
// app's own forms take.
type visitor struct {
	ctx     context.Context
	app     http.Handler
	email   string
	cookies map[string]*http.Cookie
}

// newVisitor is the browser of the User `email`, signed out, asking `app`.
func newVisitor(ctx context.Context, app http.Handler, email string) *visitor {
	return &visitor{ctx: ctx, app: app, email: email, cookies: map[string]*http.Cookie{}}
}

// do asks the app for `path` with `method` and `form`, and keeps the cookies it sets.
func (v *visitor) do(method, path string, form url.Values) *httptest.ResponseRecorder {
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

// get is the page at `path`, which must answer 200.
func (v *visitor) get(path string) (string, error) {
	rec := v.do(http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		return "", fmt.Errorf("%s: GET %s answered %d", v.email, path, rec.Code)
	}
	return rec.Body.String(), nil
}

// post posts `form` to `path`, which must take it: a plain browser's post the app takes
// redirects, and `to` is where.
func (v *visitor) post(path string, form url.Values) (to string, err error) {
	rec := v.do(http.MethodPost, path, form)
	if rec.Code != http.StatusSeeOther {
		return "", fmt.Errorf("%s: POST %s answered %d: %s", v.email, path, rec.Code, refusal(rec.Body.String()))
	}
	return rec.Header().Get("Location"), nil
}

// tag matches a tag of a page, to read its text.
var tag = regexp.MustCompile(`<[^>]*>`)

// refusal is the text of a refused post's `page`, short enough for an error.
func refusal(page string) string { return short(pageText(page)) }

// pageText is the text of `page`'s main content.
func pageText(page string) string {
	if _, main, ok := strings.Cut(page, "<main"); ok {
		page = main
	}
	return strings.Join(strings.Fields(html.UnescapeString(tag.ReplaceAllString("<"+page, " "))), " ")
}

// short is `text`, cut short enough for an error.
func short(text string) string {
	if len(text) > 1500 {
		text = text[:1500] + "…"
	}
	return text
}

// form is the form `id` on the page at `path`.
func (v *visitor) form(path, id string) (htmlpage.Form, error) {
	page, err := v.get(path)
	if err != nil {
		return htmlpage.Form{}, err
	}
	return formOn(page, path, id)
}

// formOn is the form `id` on `page`, the page at `path`.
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

// submit submits the form `id` on the page at `path`, its fields as shown but for those
// `set` sets, and is where it redirects.
func (v *visitor) submit(path, id string, set url.Values) (string, error) {
	f, err := v.form(path, id)
	if err != nil {
		return "", err
	}
	for field, values := range set {
		f.Values[field] = values
	}
	return v.post(f.Action, f.Values)
}

// link is where the link showing `text` on the page at `path` leads.
func (v *visitor) link(path, text string) (string, error) {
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

// signIn signs the User in by the magic link `mailbox` holds once they asked for one, as
// the sign-in page and the emailed link do.
func (v *visitor) signIn(mailbox *FakeAuth) error {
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

// idIn is the id `to`, a path, ends with after `prefix`, as a redirect names what a post
// made: "/runs/12" after "/runs/".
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
