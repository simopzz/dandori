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
	"github.com/simopzz/dandori/internal/story"
)

func served(t *testing.T, app http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	fake, err := story.NewFakeAuth(clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	fake.Invite("ada@example.com")
	rec := httptest.NewRecorder()
	h := devmode.WithPanel(app, clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)), fake)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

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
	for name, tc := range map[string]struct{ contentType, body string }{
		"fragment": {"text/html", "<li>a row</li>"},
		"stream":   {"text/event-stream", "data: </body>\n\n"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := served(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				_, _ = w.Write([]byte(tc.body))
				if name == "stream" {
					w.(http.Flusher).Flush()
				}
			})
			if got := rec.Body.String(); got != tc.body {
				t.Fatalf("the %s came back as %q, want %q", name, got, tc.body)
			}
			if name == "stream" && !rec.Flushed {
				t.Fatal("the stream's flush didn't pass through")
			}
		})
	}
}

func TestTheDevPanelSwitchesOnlyToAnInvitedUser(t *testing.T) {
	fake, err := story.NewFakeAuth(clock.NewManual(time.Date(2026, 11, 25, 12, 30, 0, 0, time.UTC)))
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
