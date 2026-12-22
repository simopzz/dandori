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

// How long a Visitor has been away is real time, on Demo.RealClock.
const (
	putBackAfter = time.Hour
	// takeOverAfter applies only when every kitchen in the Language is in use.
	takeOverAfter          = 10 * time.Minute
	checkLeftKitchensEvery = time.Minute
)

type goneReason int

const (
	// restarted is a token the demo doesn't know: it forgets every one on a restart.
	restarted goneReason = iota
	awayAnHour
	takenOver
)

func (w goneReason) message() web.Message {
	switch w {
	case awayAnHour:
		return msgAwayAnHour
	case takenOver:
		return msgTakenOver
	default:
		return msgRestarted
	}
}

type Demo struct {
	// Clock stands at the story's start until Play leaves it at its "now".
	Clock *clock.Manual
	Auth  *devmode.FakeAuth
	// Model answers the story's Runs, then the LLM `New` was given.
	Model *devmode.Router
	// RealClock is real time, kept apart from Clock, which stands still: how long a
	// Visitor has been away from their kitchen.
	RealClock clock.Clock

	kitchens []devmode.CastMember
	ready    atomic.Bool

	mu   sync.Mutex
	lent map[string]lending // by token
	// shortcut: goneReasons keeps every token whose kitchen went until a restart, a few
	// an hour for each kitchen; drop old ones if the demo ever runs for months
	// between deploys.
	goneReasons map[string]goneReason
}

// App is the app the demo lends kitchens of.
type App struct {
	// Handler is the app without the demo's routes.
	Handler http.Handler
	// Settle waits for every Run going to end.
	Settle     func()
	StopRunsOf func(userID string)
	// DatabaseURL is a superuser's, which the demo's own Postgres has: the demo reads and
	// writes every User's rows past row-level security.
	DatabaseURL string
}

type lending struct {
	// kitchen is its index in kitchens.
	kitchen int
	// access is the access cookie the Visitor was signed in with. The demo's clock stands
	// still, so a sign-in never expires on its own: only this one opens the kitchen.
	access string
	// lastSeen is when, on Demo.RealClock, the Visitor last asked for a page.
	lastSeen time.Time
}

// awayFor is whether the Visitor signed in to `l` has been away `d` at `at`.
func (l lending) awayFor(d time.Duration, at time.Time) bool {
	return l.access != "" && at.Sub(l.lastSeen) >= d
}

// reserved holds kitchen `i` for a browser, before it is signed in or while its kitchen
// is put back, so no one else is lent it, but opens it to no one.
func reserved(i int) lending { return lending{kitchen: i} }

func (l lending) opensTo(access string) bool { return l.access != "" && l.access == access }

// loan is a kitchen as lent to one browser's token.
type loan struct {
	token   string
	kitchen int
}

// New invites `kitchens` Users, alternating Languages, into `auth`, which the app must
// reach at its URL. `configured` answers Runs once the story's are done.
func New(kitchens int, c *clock.Manual, realClock clock.Clock, auth *devmode.FakeAuth, configured agent.LLM) *Demo {
	d := &Demo{Clock: c, RealClock: realClock, Auth: auth, Model: devmode.NewRouter(configured), lent: map[string]lending{}, goneReasons: map[string]goneReason{}}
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

// Play plays every kitchen's story on `app`, then saves a copy of every row in its
// database, the demo_copy schema, for their return. `reader` reads the Recipes the story
// pastes. Until it is done, every page answers that the demo is starting. Then, until
// `ctx` ends, it puts back each kitchen whose Visitor has been away an hour.
func (d *Demo) Play(ctx context.Context, app App, reader agent.LLM, log *slog.Logger) error {
	st := devmode.Stage{App: app.Handler, Clock: d.Clock, Auth: d.Auth, Model: d.Model, Reader: reader, Settle: app.Settle}
	if err := devmode.PlayKitchens(ctx, st, d.kitchens); err != nil {
		return err
	}
	if err := saveCopy(ctx, app.DatabaseURL); err != nil {
		return fmt.Errorf("save a copy of the Demo Kitchens: %w", err)
	}
	d.ready.Store(true)
	s := server{Demo: d, app: app, log: log}
	d.RealClock.Every(ctx, checkLeftKitchensEvery, func(at time.Time) { s.putBackLeftKitchens(ctx, at) })
	return nil
}

// putBackLeftKitchens puts back and frees each kitchen whose Visitor has been away an
// hour at `at`. One that fails to go back stays reserved.
func (s server) putBackLeftKitchens(ctx context.Context, at time.Time) {
	s.mu.Lock()
	away := map[string]int{}
	for token, l := range s.lent {
		if l.awayFor(putBackAfter, at) {
			away[token] = l.kitchen
			s.lent[token] = reserved(l.kitchen)
		}
	}
	s.mu.Unlock()
	for token, i := range away {
		if err := s.putBack(ctx, i); err != nil {
			s.log.ErrorContext(ctx, "put back a Demo Kitchen left an hour", "err", err)
			continue
		}
		s.mu.Lock()
		delete(s.lent, token)
		s.goneReasons[token] = awayAnHour
		s.mu.Unlock()
	}
}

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

// server serves the demo's routes in front of its App.
type server struct {
	*Demo
	app App
	log *slog.Logger
}

// Handler serves `app` to each Visitor in the kitchen lent to their browser, and the "Try
// the demo" page to a browser lent none.
func (d *Demo) Handler(app App, log *slog.Logger) http.Handler {
	s := server{Demo: d, app: app, log: log}
	return web.Languages(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == "/sw.js", p == "/manifest.webmanifest", strings.HasPrefix(p, "/static/"):
			app.Handler.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/_test/"), strings.HasPrefix(p, "/sign-in"), strings.HasPrefix(p, "/auth/"):
			http.NotFound(w, r)
		case !d.ready.Load():
			d.starting(w, r)
		case p == "/healthz":
			app.Handler.ServeHTTP(w, r)
		case r.Method == http.MethodPost && p == "/demo":
			s.lend(w, r)
		case r.Method == http.MethodPost && p == "/demo/start-again":
			s.startAgain(w, r)
		case r.Method == http.MethodPost && p == "/demo/leave":
			s.leave(w, r)
		default:
			if _, ok := d.loanOf(r); ok {
				app.Handler.ServeHTTP(w, r.WithContext(web.WithDemo(r.Context())))
				return
			}
			if reason, l, ok := d.goneReasonOf(r); ok {
				s.cleared(w, r, reason, l)
				return
			}
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) && p == "/" {
				s.entry(w, r)
				return
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	}))
}

// loanOf is the kitchen lent to the browser's demo cookie, signed in as the demo signed
// it in.
func (d *Demo) loanOf(r *http.Request) (loan, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return loan{}, false
	}
	access, err := r.Cookie(auth.AccessCookie)
	if err != nil {
		return loan{}, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.lent[c.Value]
	if !ok || !l.opensTo(access.Value) {
		return loan{}, false
	}
	if !httpx.IsSelfRefresh(r) {
		l.lastSeen = d.RealClock.Now()
		d.lent[c.Value] = l
	}
	return loan{token: c.Value, kitchen: l.kitchen}, true
}

// goneReasonOf is why the kitchen the browser's demo cookie names is no longer its own,
// and the Language it was in. A token still lent, to a sign-in of the browser's from
// before Start again, isn't gone.
func (d *Demo) goneReasonOf(r *http.Request) (goneReason, domain.Language, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return 0, "", false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.lent[c.Value]; ok {
		return 0, "", false
	}
	l, ok := tokenLanguage(c.Value)
	if !ok {
		l = web.LanguageOf(r.Context())
	}
	return d.goneReasons[c.Value], l, true
}

// newToken names a lending in Language `l`, so the kitchen-cleared page speaks it after a
// restart forgets the lending.
func newToken(l domain.Language) string { return string(l) + "-" + rand.Text() }

func tokenLanguage(token string) (domain.Language, bool) {
	prefix, _, _ := strings.Cut(token, "-")
	return domain.ParseLanguage(prefix)
}

// cleared answers a page with why the browser's kitchen, in Language `l`, is gone, and a
// form with a redirect to it, so its Visitor never sees an answer meant for a kitchen.
func (s server) cleared(w http.ResponseWriter, r *http.Request, reason goneReason, l domain.Language) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	ctx := web.WithLanguage(r.Context(), l)
	httpx.Render(w, r.WithContext(ctx), s.log, http.StatusGone, clearedPage(s.Clock.Now(), l, reason.message()))
}

// lend signs the browser in as a free kitchen's User in the Language posted, and leads it
// to Today; a browser already lent one goes back to its own.
func (s server) lend(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.loanOf(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	l, ok := domain.ParseLanguage(r.FormValue("language"))
	if !ok {
		http.Error(w, "language: choose en or it", http.StatusBadRequest)
		return
	}
	ln, tookOver, ok := s.take(newToken(l), l)
	if !ok {
		s.full(w, r, l)
		return
	}
	// The Visitor it was taken from left it as they used it.
	if tookOver {
		if err := s.putBack(context.WithoutCancel(r.Context()), ln.kitchen); err != nil {
			httpx.ServerError(w, r, s.log, "put back a Demo Kitchen taken over", err)
			return
		}
	}
	s.signInto(w, r, ln)
}

// signInto signs the browser in as the User of the kitchen `ln` lends it, and leads it
// to Today.
func (s server) signInto(w http.ResponseWriter, r *http.Request, ln loan) {
	cookies, err := devmode.SignIn(r.Context(), s.app.Handler, s.Auth, s.kitchens[ln.kitchen].Email)
	if err != nil {
		s.free(ln)
		httpx.ServerError(w, r, s.log, "lend a Demo Kitchen", err)
		return
	}
	secure := httpx.IsHTTPS(r)
	// The demo cookie lasts as the sign-in does: a browser that kept one but not the
	// other would be lent a second kitchen.
	maxAge := 0
	l := reserved(ln.kitchen)
	l.lastSeen = s.RealClock.Now()
	for _, c := range cookies {
		c.Secure = secure
		http.SetCookie(w, c)
		maxAge = max(maxAge, c.MaxAge)
		if c.Name == auth.AccessCookie {
			l.access = c.Value
		}
	}
	s.mu.Lock()
	s.lent[ln.token] = l
	s.mu.Unlock()
	http.SetCookie(w, demoCookie(r, ln.token, maxAge))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func demoCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode}
}

func (d *Demo) free(ln loan) {
	d.mu.Lock()
	delete(d.lent, ln.token)
	d.mu.Unlock()
}

// putBackLent ends the browser's sign-in, then puts its kitchen back, which stays
// reserved meanwhile. `ok` is false when the browser is lent none, or its kitchen failed
// to go back, which then stays reserved: it is answered.
func (s server) putBackLent(w http.ResponseWriter, r *http.Request) (ln loan, ok bool) {
	ln, ok = s.loanOf(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return loan{}, false
	}
	s.mu.Lock()
	s.lent[ln.token] = reserved(ln.kitchen)
	s.mu.Unlock()
	// A Visitor who closes the tab mid-return would otherwise leave it half done.
	if err := s.putBack(context.WithoutCancel(r.Context()), ln.kitchen); err != nil {
		httpx.ServerError(w, r, s.log, "put a Demo Kitchen back", err)
		return loan{}, false
	}
	return ln, true
}

// putBack stops kitchen `i`'s Runs, then puts back every row of its User as the copy has
// them, ids included, with foreign key checks off. A table with no column telling a
// User's rows fails it, rather than be left as the Visitor left it.
func (s server) putBack(ctx context.Context, i int) error {
	userID := s.kitchens[i].ID
	s.app.StopRunsOf(userID)
	conn, err := pgx.Connect(ctx, s.app.DatabaseURL)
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

// startAgain puts the browser's kitchen back and signs it in to it afresh.
func (s server) startAgain(w http.ResponseWriter, r *http.Request) {
	if ln, ok := s.putBackLent(w, r); ok {
		s.signInto(w, r, ln)
	}
}

// leave puts the browser's kitchen back and frees it.
func (s server) leave(w http.ResponseWriter, r *http.Request) {
	ln, ok := s.putBackLent(w, r)
	if !ok {
		return
	}
	s.free(ln)
	auth.ClearSession(w, r)
	http.SetCookie(w, demoCookie(r, "", -1))
	http.Redirect(w, r, landingURL, http.StatusSeeOther)
}

// take lends `token` the next kitchen in Language `l`; `tookOver` says another Visitor
// held it, so it must be put back first.
func (d *Demo) take(token string, l domain.Language) (ln loan, tookOver, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	i, takenFrom, ok := d.nextKitchen(l)
	if !ok {
		return loan{}, false, false
	}
	if takenFrom != "" {
		delete(d.lent, takenFrom)
		d.goneReasons[takenFrom] = takenOver
	}
	d.lent[token] = reserved(i)
	return loan{token: token, kitchen: i}, takenFrom != "", true
}

// nextKitchen is the kitchen in Language `l` to lend next: the first not lent, or else
// the one whose Visitor has been away longest, if takeOverAfter, lent to the token
// `takenFrom`. Hold mu.
func (d *Demo) nextKitchen(l domain.Language) (kitchen int, takenFrom string, ok bool) {
	taken := map[int]bool{}
	now := d.RealClock.Now()
	for token, ln := range d.lent {
		taken[ln.kitchen] = true
		if d.kitchens[ln.kitchen].Language == l && ln.awayFor(takeOverAfter, now) &&
			(takenFrom == "" || ln.lastSeen.Before(d.lent[takenFrom].lastSeen)) {
			takenFrom = token
		}
	}
	for i, k := range d.kitchens {
		if k.Language == l && !taken[i] {
			return i, "", true
		}
	}
	if takenFrom == "" {
		return 0, "", false
	}
	return d.lent[takenFrom].kitchen, takenFrom, true
}

// full says every kitchen in Language `l` is in use, offering the other Language if it
// has one to lend.
func (s server) full(w http.ResponseWriter, r *http.Request, l domain.Language) {
	var other domain.Language
	s.mu.Lock()
	for _, o := range domain.Languages {
		if _, _, ok := s.nextKitchen(o); o != l && ok {
			other = o
		}
	}
	s.mu.Unlock()
	httpx.Render(w, r, s.log, http.StatusServiceUnavailable, fullPage(s.Clock.Now(), l, other))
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

func (s server) entry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := entryPage(s.Clock.Now()).Render(r.Context(), w); err != nil {
		httpx.ServerError(w, r, s.log, "render the demo's entry", err)
	}
}
