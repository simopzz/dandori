package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/devmode"
)

// The harness that starts the app for tests lives in apptest, which the production binary
// must never link: it brings the test database with it.
func TestTheBinaryDoesNotLinkTheTestHarness(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if dep == "github.com/simopzz/dandori/internal/apptest" {
			t.Fatalf("cmd/dandori depends on %s, which starts the app for tests", dep)
		}
	}
}

// The dev routes are mounted only in dev mode: without it, a request for one reaches the
// app, which has no such route.
func TestTheDevRoutesAreMountedOnlyInDevMode(t *testing.T) {
	asked := ""
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = r.URL.Path })
	handler(demo.App{Handler: app}, nil, nil, nil).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/_test/clock", nil))
	if asked != "/_test/clock" {
		t.Errorf("the request went to %q, want the app's own handler", asked)
	}
}

// Asked while the demo is still starting, as on every deploy.
func TestTheDemoMountsNoDevRoutes(t *testing.T) {
	c := clock.NewManual(devmode.StoryStart(time.UTC))
	auth, err := devmode.NewFakeAuth(c)
	if err != nil {
		t.Fatal(err)
	}
	asked := ""
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = r.URL.Path })
	h := handler(demo.App{Handler: app}, nil, demo.New(2, c, auth, nil), slog.New(slog.DiscardHandler))
	for _, path := range []string{"/_test/clock", "/_test/as", "/_test/seed", "/_test/supabase/auth/v1/otp"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, nil))
		if asked != "" {
			t.Errorf("POST %s reached the app at %q", path, asked)
		}
	}
}
