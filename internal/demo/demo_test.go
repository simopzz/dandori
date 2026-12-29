package demo

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/story"
)

// Asked while the demo is still starting, as on every deploy.
func TestTheDemoMountsNoDevRoutes(t *testing.T) {
	c := clock.NewManual(story.Start(time.UTC))
	auth, err := story.NewFakeAuth(c)
	if err != nil {
		t.Fatal(err)
	}
	asked := ""
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = r.URL.Path })
	h := New(Config{Kitchens: 2, KitchensPerAddress: 2}, c, c, auth, nil).Handler(App{Handler: app}, slog.New(slog.DiscardHandler))
	for _, path := range []string{"/_test/clock", "/_test/as", "/_test/seed", "/_test/supabase/auth/v1/otp"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if asked != "" || rec.Code != http.StatusNotFound {
			t.Errorf("POST %s answered %d and reached the app at %q, want 404 and not reached", path, rec.Code, asked)
		}
	}
}

func TestTheDemosConfig(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		want Config
		err  bool
	}{
		"no demo":               {env: map[string]string{"DANDORI_DEMO_KITCHENS_PER_ADDRESS": "3"}},
		"2 per address":         {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4"}, want: Config{4, 2, 1024}},
		"as many as set":        {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_DEMO_KITCHENS_PER_ADDRESS": "3"}, want: Config{4, 3, 1024}},
		"none per address":      {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_DEMO_KITCHENS_PER_ADDRESS": "0"}, err: true},
		"the rule-based model":  {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_LLM": "rules"}, want: Config{4, 2, 1024}},
		"Claude":                {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_LLM": "claude"}, err: true},
		"a Claude key":          {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "ANTHROPIC_API_KEY": "sk-ant-test"}, err: true},
		"a size of its own":     {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_DEMO_MAX_DATABASE_MB": "50"}, want: Config{4, 2, 50}},
		"no size":               {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_DEMO_MAX_DATABASE_MB": "0"}, err: true},
		"no number per address": {env: map[string]string{"DANDORI_DEMO_KITCHENS": "4", "DANDORI_DEMO_KITCHENS_PER_ADDRESS": "two"}, err: true},
	} {
		got, err := ConfigFromEnv(func(name string) string { return tc.env[name] })
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}
