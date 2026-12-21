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
	"github.com/simopzz/dandori/internal/auth"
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

// landingURL is where "Leave the demo" leads: production's front page.
const landingURL = "https://dandori.simopzz.com/"

type Demo struct {
	// Clock stands at the story's start until Play leaves it at its "now".
	Clock *clock.Manual
	Auth  *devmode.FakeAuth
	// Model answers the story's Runs, then the LLM `New` was given.
	Model *devmode.Router

	kitchens []devmode.CastMember
	ready    atomic.Bool
	// Set by Play.
	stopRunsOf  func(userID string)
	databaseURL string

	mu   sync.Mutex
	lent map[string]lending // by token
}

type lending struct {
	// kitchen is its index in kitchens.
	kitchen int
	// access is the access cookie the Visitor was signed in with, "" while the kitchen is
	// being put back: the demo's clock stands still, so a sign-in never expires on its
	// own, and only this one opens the kitchen.
	access string
}

// New invites `kitchens` Users, alternating Languages, into `auth`, which the app must
// reach at its URL. `configured` answers Runs once the story's are done.
func New(kitchens int, c *clock.Manual, auth *devmode.FakeAuth, configured agent.LLM) *Demo {
	d := &Demo{Clock: c, Auth: auth, Model: devmode.NewRouter(configured), lent: map[string]lending{}}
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
// `settle` waits for every Run going to end, `stopRunsOf` stops a User's, and `reader`
// reads the Recipes the story pastes. Until it is done, every page answers that the demo
// is starting.
func (d *Demo) Play(ctx context.Context, app http.Handler, settle func(), stopRunsOf func(userID string), reader agent.LLM, databaseURL string) error {
	d.stopRunsOf, d.databaseURL = stopRunsOf, databaseURL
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

// putBack stops kitchen `i`'s Runs, then puts back every row of its User as the copy has
// them, ids included, with foreign key checks off, which takes a superuser. A table with
// no column telling a User's rows fails it, rather than be left as the Visitor left it.
func (d *Demo) putBack(ctx context.Context, i int) error {
	userID := d.kitchens[i].ID
	d.stopRunsOf(userID)
	conn, err := pgx.Connect(ctx, d.databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('demo.kitchen', $1, true)`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			DO $$
			DECLARE
				kitchen uuid := current_setting('demo.kitchen')::uuid;
				t text;
				key text;
			BEGIN
				SET LOCAL session_replication_role = replica;
				FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version' LOOP
					key := CASE WHEN t = 'user' THEN 'id' ELSE 'user_id' END;
					IF NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid = format('public.%I', t)::regclass AND attname = key AND NOT attisdropped) THEN
						RAISE EXCEPTION 'public.% has no %, so a Demo Kitchen can''t be put back', t, key;
					END IF;
					EXECUTE format('DELETE FROM public.%I WHERE %I = $1', t, key) USING kitchen;
					EXECUTE format('INSERT INTO public.%I OVERRIDING SYSTEM VALUE SELECT * FROM demo_copy.%I WHERE %I = $1', t, t, key) USING kitchen;
				END LOOP;
			END $$`)
		return err
	})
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
		case r.Method == http.MethodPost && p == "/demo/start-again":
			d.startAgain(w, r, app, log)
		case r.Method == http.MethodPost && p == "/demo/leave":
			d.leave(w, r, log)
		default:
			if _, _, ok := d.kitchenOf(r); ok {
				app.ServeHTTP(w, r.WithContext(web.WithDemo(r.Context())))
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

// kitchenOf is the kitchen lent to the browser's demo cookie, signed in as the demo
// signed it in.
func (d *Demo) kitchenOf(r *http.Request) (token string, i int, ok bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "", 0, false
	}
	access, err := r.Cookie(auth.AccessCookie)
	if err != nil {
		return "", 0, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.lent[c.Value]
	if !ok || l.access == "" || l.access != access.Value {
		return "", 0, false
	}
	return c.Value, l.kitchen, true
}

// lend signs the browser in as a free kitchen's User in the Language posted, and leads it
// to Today; a browser already lent one goes back to its own.
func (d *Demo) lend(w http.ResponseWriter, r *http.Request, app http.Handler, log *slog.Logger) {
	if _, _, ok := d.kitchenOf(r); ok {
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
	d.signInto(w, r, app, log, token, i)
}

// signInto signs the browser in as kitchen `i`'s User, lent to `token`, and leads it
// to Today.
func (d *Demo) signInto(w http.ResponseWriter, r *http.Request, app http.Handler, log *slog.Logger, token string, i int) {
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
	var access string
	for _, c := range cookies {
		c.Secure = secure
		http.SetCookie(w, c)
		maxAge = max(maxAge, c.MaxAge)
		if c.Name == auth.AccessCookie {
			access = c.Value
		}
	}
	d.mu.Lock()
	d.lent[token] = lending{kitchen: i, access: access}
	d.mu.Unlock()
	http.SetCookie(w, demoCookie(r, token, maxAge))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func demoCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode}
}

// endSignIn keeps the browser's kitchen lent to its demo cookie while it is put back, so
// no one else is lent it half returned, but opens it to no one. `ok` is false when the
// browser is lent none.
func (d *Demo) endSignIn(w http.ResponseWriter, r *http.Request) (token string, i int, ok bool) {
	token, i, ok = d.kitchenOf(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return "", 0, false
	}
	d.mu.Lock()
	d.lent[token] = lending{kitchen: i}
	d.mu.Unlock()
	return token, i, true
}

// startAgain puts the browser's kitchen back and signs it in to it afresh. A kitchen that
// fails to go back stays lent to no one who can open it.
func (d *Demo) startAgain(w http.ResponseWriter, r *http.Request, app http.Handler, log *slog.Logger) {
	token, i, ok := d.endSignIn(w, r)
	if !ok {
		return
	}
	if err := d.putBack(r.Context(), i); err != nil {
		httpx.ServerError(w, r, log, "put a Demo Kitchen back", err)
		return
	}
	d.signInto(w, r, app, log, token, i)
}

// leave puts the browser's kitchen back and frees it.
func (d *Demo) leave(w http.ResponseWriter, r *http.Request, log *slog.Logger) {
	token, i, ok := d.endSignIn(w, r)
	if !ok {
		return
	}
	if err := d.putBack(r.Context(), i); err != nil {
		httpx.ServerError(w, r, log, "put a Demo Kitchen back", err)
		return
	}
	d.mu.Lock()
	delete(d.lent, token)
	d.mu.Unlock()
	for _, name := range []string{auth.AccessCookie, auth.RefreshCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode})
	}
	http.SetCookie(w, demoCookie(r, "", -1))
	http.Redirect(w, r, landingURL, http.StatusSeeOther)
}

// take lends `token` the first kitchen in Language `l` not lent already.
func (d *Demo) take(token string, l domain.Language) (int, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	taken := map[int]bool{}
	for _, lent := range d.lent {
		taken[lent.kitchen] = true
	}
	for i, k := range d.kitchens {
		if k.Language == l && !taken[i] {
			d.lent[token] = lending{kitchen: i}
			return i, true
		}
	}
	return 0, false
}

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
