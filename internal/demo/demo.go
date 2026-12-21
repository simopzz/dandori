// Package demo is the public demo's mode of the binary: DANDORI_DEMO_KITCHENS plays the
// dev story's regular User once per Demo Kitchen, on the dev mode's manual clock and fake
// Auth, then lends each kitchen to one Visitor at a time from a button. It mounts none of
// the dev mode's /_test/ routes, its panel or the sign-in pages.
package demo

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// clashes are the settings demo mode refuses beside it: the dev mode's own, and the
// production secrets a demo must never hold.
var clashes = []string{
	"DANDORI_DEV_NOW", "DANDORI_DEV_SEED", "DANDORI_DEV_KEEP", "DANDORI_DEV_USERS",
	"ANTHROPIC_API_KEY", "DANDORI_SUPABASE_URL", "DANDORI_SUPABASE_PUBLISHABLE_KEY",
}

// KitchensFromEnv is how many Demo Kitchens DANDORI_DEMO_KITCHENS asks for, half in each
// Language; 0 when it is unset, which is no demo.
func KitchensFromEnv(getenv func(string) string) (int, error) {
	raw := getenv("DANDORI_DEMO_KITCHENS")
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 2 || n%len(domain.Languages) != 0 {
		return 0, fmt.Errorf("DANDORI_DEMO_KITCHENS: %q is no even number of kitchens, 2 or more", raw)
	}
	for _, name := range clashes {
		if getenv(name) != "" {
			return 0, fmt.Errorf("DANDORI_DEMO_KITCHENS runs the demo, which refuses %s: unset it", name)
		}
	}
	return n, nil
}

// cookieName holds the token a Visitor's browser is lent its kitchen under.
const cookieName = "demo"

type Demo struct {
	// Clock stands at the story's start until Play leaves it at its "now".
	Clock *clock.Manual
	Auth  *devmode.FakeAuth
	// Model answers the story's Runs, then `configured`.
	Model *devmode.Router

	kitchens []devmode.CastMember
	ready    atomic.Bool

	mu sync.Mutex
	// lent is the kitchen each token is lent, by its index in kitchens.
	lent map[string]int
}

// New invites `kitchens` Users, alternating Languages, into `auth`, which the app must
// reach at its URL. `configured` answers Runs once the story's are done.
func New(kitchens int, c *clock.Manual, auth *devmode.FakeAuth, configured agent.LLM) *Demo {
	d := &Demo{Clock: c, Auth: auth, Model: devmode.NewRouter(configured), lent: map[string]int{}}
	for i := range kitchens {
		m := devmode.CastMember{
			Email:    fmt.Sprintf("kitchen-%02d@demo.invalid", i+1),
			ID:       fmt.Sprintf("00000000-0000-4000-9000-%012d", i+1),
			Language: domain.Languages[i%len(domain.Languages)],
		}
		auth.InviteAs(m.Email, m.ID)
		d.kitchens = append(d.kitchens, m)
	}
	return d
}

// Play plays every kitchen's story on `app`, the handler without the demo's routes, then
// saves a copy of every row in `databaseURL`, the demo_copy schema, for their return.
// `settle` waits for every Run going to end, and `reader` reads the Recipes the story
// pastes. Until it is done, every page answers that the demo is starting.
func (d *Demo) Play(ctx context.Context, app http.Handler, settle func(), reader agent.LLM, databaseURL string) error {
	st := devmode.Stage{App: app, Clock: d.Clock, Auth: d.Auth, Model: d.Model, Reader: reader, Settle: settle}
	if err := devmode.PlayKitchens(ctx, st, d.kitchens); err != nil {
		return err
	}
	if err := saveCopy(ctx, databaseURL); err != nil {
		return fmt.Errorf("save a copy of the Demo Kitchens: %w", err)
	}
	d.ready.Store(true)
	return nil
}

// saveCopy needs a superuser, which the demo's own Postgres has: the copy reads past
// row-level security.
func saveCopy(ctx context.Context, databaseURL string) error {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `
		DO $$
		DECLARE t text;
		BEGIN
			DROP SCHEMA IF EXISTS demo_copy CASCADE;
			CREATE SCHEMA demo_copy;
			FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
				EXECUTE format('CREATE TABLE demo_copy.%I AS TABLE public.%I', t, t);
			END LOOP;
		END $$`)
	return err
}

// Handler serves `app` to each Visitor in the kitchen lent to their browser, and the "Try
// the demo" page to a browser lent none.
func (d *Demo) Handler(app http.Handler, log *slog.Logger) http.Handler {
	return web.Languages(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == "/sw.js", p == "/manifest.webmanifest", strings.HasPrefix(p, "/static/"):
			app.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/_test/"), strings.HasPrefix(p, "/sign-in"), strings.HasPrefix(p, "/auth/"):
			http.NotFound(w, r)
		case !d.ready.Load():
			d.starting(w, r)
		case p == "/healthz":
			app.ServeHTTP(w, r)
		case r.Method == http.MethodPost && p == "/demo":
			d.lend(w, r, app, log)
		default:
			if _, ok := d.kitchenOf(r); ok {
				app.ServeHTTP(w, r)
				return
			}
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) && p == "/" {
				d.entry(w, r, log)
				return
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	}))
}

func (d *Demo) kitchenOf(r *http.Request) (int, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	i, ok := d.lent[c.Value]
	return i, ok
}

// lend signs the browser in as a free kitchen's User in the Language posted, and leads it
// to Today; a browser already lent one goes back to its own.
func (d *Demo) lend(w http.ResponseWriter, r *http.Request, app http.Handler, log *slog.Logger) {
	if _, ok := d.kitchenOf(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	l, ok := domain.ParseLanguage(r.FormValue("language"))
	if !ok {
		http.Error(w, "language: choose en or it", http.StatusBadRequest)
		return
	}
	token := rand.Text()
	i, ok := d.take(token, l)
	if !ok {
		// shortcut: a bare 503, until #711 gives the demo its "full" page.
		http.Error(w, web.T(r.Context(), msgFull), http.StatusServiceUnavailable)
		return
	}
	cookies, err := devmode.SignIn(r.Context(), app, d.Auth, d.kitchens[i].Email)
	if err != nil {
		d.mu.Lock()
		delete(d.lent, token)
		d.mu.Unlock()
		httpx.ServerError(w, r, log, "lend a Demo Kitchen", err)
		return
	}
	secure := httpx.IsHTTPS(r)
	// The demo cookie lasts as the sign-in does: a browser that kept one but not the
	// other would be lent a second kitchen.
	maxAge := 0
	for _, c := range cookies {
		c.Secure = secure
		http.SetCookie(w, c)
		maxAge = max(maxAge, c.MaxAge)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// take lends `token` the first kitchen in Language `l` that no other `token` holds.
func (d *Demo) take(token string, l domain.Language) (int, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	taken := map[int]bool{}
	for _, i := range d.lent {
		taken[i] = true
	}
	for i, k := range d.kitchens {
		if k.Language == l && !taken[i] {
			d.lent[token] = i
			return i, true
		}
	}
	return 0, false
}

// startingRetry is how often the starting page reloads.
const startingRetry = 3 * time.Second

func (d *Demo) starting(w http.ResponseWriter, r *http.Request) {
	secs := strconv.Itoa(int(startingRetry.Seconds()))
	w.Header().Set("Refresh", secs)
	w.Header().Set("Retry-After", secs)
	w.WriteHeader(http.StatusServiceUnavailable)
	var lines []startingLine
	for _, l := range domain.Languages {
		lc := web.WithLanguage(r.Context(), l)
		line := startingLine{Language: l, Title: web.T(lc, msgStarting), Text: web.T(lc, msgStartingText)}
		if l == web.LanguageOf(r.Context()) {
			lines = append([]startingLine{line}, lines...)
		} else {
			lines = append(lines, line)
		}
	}
	now := d.Clock.Now()
	_ = startingPage(now, devmode.StoryNow(now.Location()), lines).Render(r.Context(), w)
}

func (d *Demo) entry(w http.ResponseWriter, r *http.Request, log *slog.Logger) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := entryPage(d.Clock.Now()).Render(r.Context(), w); err != nil {
		httpx.ServerError(w, r, log, "render the demo's entry", err)
	}
}
