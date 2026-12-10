package devmode_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
)

// served is what WithPanel answers for a GET of / over `app`.
func served(t *testing.T, app http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	fake, err := devmode.NewFakeAuth(clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	fake.Invite("ada@example.com")
	rec := httptest.NewRecorder()
	h := devmode.WithPanel(app, clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)), fake)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

// A full page carries the panel just before its body closes, with the clock's time and
// the invited Users; its status stays the app's.
func TestTheDevPanelJoinsEveryFullPage(t *testing.T) {
	rec := served(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", "52")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte("<html><body><main>Today</main></body></html>"))
	})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Length") != "" {
		t.Fatalf("answered %d, Content-Length %q", rec.Code, rec.Header().Get("Content-Length"))
	}
	panel := strings.Index(body, `id="dev-panel"`)
	if panel < strings.Index(body, "</main>") || panel > strings.LastIndex(body, "</body>") {
		t.Fatalf("the panel isn't just before </body>:\n%s", body)
	}
	for _, want := range []string{"Wed 25 Nov 2026, 12:30", "ada@example.com", "hx-ignore", `value="2026-11-25T13:30"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the panel doesn't show %q", want)
		}
	}
}

// A fragment, which has no body to close, and anything not HTML pass untouched.
func TestTheDevPanelLeavesFragmentsAndStreamsAlone(t *testing.T) {
	for name, app := range map[string]http.HandlerFunc{
		"fragment": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<li>a row</li>"))
		},
		"stream": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: </body>\n\n"))
			w.(http.Flusher).Flush()
		},
	} {
		t.Run(name, func(t *testing.T) {
			rec := served(t, app)
			if strings.Contains(rec.Body.String(), "dev-panel") {
				t.Fatalf("the %s carries the panel:\n%s", name, rec.Body.String())
			}
			if name == "stream" && !rec.Flushed {
				t.Fatal("the stream's flush didn't pass through")
			}
		})
	}
}

// The panel switches only to a User the fake Auth invited.
func TestTheDevPanelSwitchesOnlyToAnInvitedUser(t *testing.T) {
	fake, err := devmode.NewFakeAuth(clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/_test/as", strings.NewReader(url.Values{"email": {"eve@example.com"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	devmode.SwitchUser(http.NotFoundHandler(), fake).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("switching to an uninvited email answered %d", rec.Code)
	}
}
