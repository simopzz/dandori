package demo

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
)

// Asked while the demo is still starting, as on every deploy.
func TestTheDemoMountsNoDevRoutes(t *testing.T) {
	c := clock.NewManual(devmode.StoryStart(time.UTC))
	auth, err := devmode.NewFakeAuth(c)
	if err != nil {
		t.Fatal(err)
	}
	asked := ""
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = r.URL.Path })
	h := New(2, c, c, auth, nil).Handler(App{Handler: app}, slog.New(slog.DiscardHandler))
	for _, path := range []string{"/_test/clock", "/_test/as", "/_test/seed", "/_test/supabase/auth/v1/otp"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
		if asked != "" {
			t.Errorf("POST %s reached the app at %q", path, asked)
		}
	}
}
