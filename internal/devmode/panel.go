package devmode

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/clock"
)

// The dev panel: a small window the dev server adds to every page of the app, which a
// developer drags where it is out of the way, to sign in as another invited User or move
// the clock without leaving the page.

// panelAsCookie names the User the panel last switched to, which it shows as chosen.
const panelAsCookie = "dandori_dev_as"

// SwitchUser signs in through the app's own sign-in and the fake Auth's mailbox. It
// answers 404 for an email `f` never invited.
func SwitchUser(next http.Handler, f *FakeAuth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := r.FormValue("email")
		if !invited(f, email) {
			http.Error(w, email+" is not invited", http.StatusNotFound)
			return
		}
		v := newVisitor(r.Context(), next, email)
		if err := v.signIn(f); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		for _, c := range v.cookies {
			http.SetCookie(w, c)
		}
		http.SetCookie(w, &http.Cookie{Name: panelAsCookie, Value: email, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func invited(f *FakeAuth, email string) bool {
	for _, e := range f.Invitees() {
		if e == email {
			return true
		}
	}
	return false
}

// WithPanel adds the panel only to an HTML page that closes its body. Anything else, a
// fragment or a stream, passes untouched.
func WithPanel(next http.Handler, c *clock.Manual, f *FakeAuth) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pw := &panelWriter{ResponseWriter: w}
		next.ServeHTTP(pw, r)
		if !pw.buffering {
			return
		}
		page := pw.buf.Bytes()
		if end := bytes.LastIndex(page, []byte("</body>")); end >= 0 {
			var panel bytes.Buffer
			// PROTOTYPE: the demo's guide takes the panel's place, read afresh for
			// each page.
			html, err := os.ReadFile("prototype/demo-arrival/panel.html")
			if err == nil {
				panel.Write(html)
			} else {
				err = panelPage.Execute(&panel, panelOf(r, c, f))
			}
			if err == nil {
				page = append(page[:end:end], append(panel.Bytes(), page[end:]...)...)
			}
		}
		w.WriteHeader(pw.status)
		_, _ = w.Write(page)
	})
}

// panelWriter holds back an HTML answer, to add the panel once whole, and passes any
// other through as it is written.
type panelWriter struct {
	http.ResponseWriter
	decided, buffering bool
	status             int
	buf                bytes.Buffer
}

func (pw *panelWriter) WriteHeader(code int) {
	if pw.decided {
		return
	}
	pw.decided = true
	pw.status = code
	if strings.HasPrefix(pw.Header().Get("Content-Type"), "text/html") {
		pw.buffering = true
		pw.Header().Del("Content-Length")
		return
	}
	pw.ResponseWriter.WriteHeader(code)
}

func (pw *panelWriter) Write(b []byte) (int, error) {
	if !pw.decided {
		if pw.Header().Get("Content-Type") == "" {
			pw.Header().Set("Content-Type", http.DetectContentType(b))
		}
		pw.WriteHeader(http.StatusOK)
	}
	if pw.buffering {
		return pw.buf.Write(b)
	}
	return pw.ResponseWriter.Write(b)
}

func (pw *panelWriter) Flush() {
	if !pw.decided {
		pw.WriteHeader(http.StatusOK)
	}
	if f, ok := pw.ResponseWriter.(http.Flusher); !pw.buffering && ok {
		f.Flush()
	}
}

// Unwrap is the writer underneath, for http.ResponseController.
func (pw *panelWriter) Unwrap() http.ResponseWriter { return pw.ResponseWriter }

type panel struct {
	Now, NowField     string
	PlusHour, PlusDay string
	NextMorning       string
	Users             []string
	As                string
}

func panelOf(r *http.Request, c *clock.Manual, f *FakeAuth) panel {
	const field = "2006-01-02T15:04"
	now := c.Now()
	morning := time.Date(now.Year(), now.Month(), now.Day()+1, 8, 0, 0, 0, now.Location())
	p := panel{
		Now:         now.Format("Mon 2 Jan 2006, 15:04"),
		NowField:    now.Format(field),
		PlusHour:    now.Add(time.Hour).Format(field),
		PlusDay:     now.AddDate(0, 0, 1).Format(field),
		NextMorning: morning.Format(field),
		Users:       f.Invitees(),
	}
	if as, err := r.Cookie(panelAsCookie); err == nil {
		p.As = as.Value
	}
	return p
}

//go:embed panel.html
var panelHTML string

var panelPage = template.Must(template.New("panel").Parse(panelHTML))
