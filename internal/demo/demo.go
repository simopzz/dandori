// Package demo is the public demo's mode of the binary: DANDORI_DEMO_KITCHENS plays the
// story's regular User once per Demo Kitchen, on a manual clock and with its fake Auth,
// then lends each kitchen to one Visitor at a time from a button. It mounts none of the
// dev mode's /_test/ routes, its panel or the sign-in pages.
package demo

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/auth"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/internal/telemetry"
	"github.com/simopzz/dandori/internal/web"
)

// clashes are the settings demo mode refuses beside it: the dev mode's own, and the
// production secrets a demo must never hold, Claude's key for ADR 0025's reasons.
var clashes = []string{
	"DANDORI_DEV_NOW", "DANDORI_DEV_SEED", "DANDORI_DEV_KEEP", "DANDORI_DEV_USERS",
	"ANTHROPIC_API_KEY", "DANDORI_SUPABASE_URL", "DANDORI_SUPABASE_PUBLISHABLE_KEY",
}

// DefaultKitchensPerAddress is a guess at how many people share an address.
const DefaultKitchensPerAddress = 2

const DefaultMaxDatabaseMB = 1024

type Config struct {
	// Kitchens is how many Demo Kitchens there are, half in each Language; 0 is no demo.
	Kitchens int
	// KitchensPerAddress is how many one address may hold at a time, across Languages.
	KitchensPerAddress int
	// MaxDatabaseMB is the size past which the demo stops, to start again wiped: the disk
	// is production's too. Under what the story alone takes, it never stays open longer
	// than a minute.
	MaxDatabaseMB int
}

// ConfigFromEnv is zero, whatever else is set, when DANDORI_DEMO_KITCHENS is unset.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	raw := getenv("DANDORI_DEMO_KITCHENS")
	if raw == "" {
		return Config{}, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 2 || n%len(domain.Languages) != 0 {
		return Config{}, fmt.Errorf("DANDORI_DEMO_KITCHENS: %q is no even number of kitchens, 2 or more", raw)
	}
	perAddress := DefaultKitchensPerAddress
	if raw := getenv("DANDORI_DEMO_KITCHENS_PER_ADDRESS"); raw != "" {
		if perAddress, err = strconv.Atoi(raw); err != nil || perAddress < 1 {
			return Config{}, fmt.Errorf("DANDORI_DEMO_KITCHENS_PER_ADDRESS: %q is no number of kitchens, 1 or more", raw)
		}
	}
	maxDatabaseMB := DefaultMaxDatabaseMB
	if raw := getenv("DANDORI_DEMO_MAX_DATABASE_MB"); raw != "" {
		if maxDatabaseMB, err = strconv.Atoi(raw); err != nil || maxDatabaseMB < 1 {
			return Config{}, fmt.Errorf("DANDORI_DEMO_MAX_DATABASE_MB: %q is no number of megabytes, 1 or more", raw)
		}
	}
	for _, name := range clashes {
		if getenv(name) != "" {
			return Config{}, fmt.Errorf("DANDORI_DEMO_KITCHENS runs the demo, which refuses %s: unset it", name)
		}
	}
	// The rule-based model answers the demo's Runs for now: ADR 0025 says what Claude
	// would need first.
	if getenv("DANDORI_LLM") == "claude" {
		return Config{}, errors.New("DANDORI_DEMO_KITCHENS runs the demo, which refuses DANDORI_LLM=claude: set it to rules, or unset it")
	}
	return Config{Kitchens: n, KitchensPerAddress: perAddress, MaxDatabaseMB: maxDatabaseMB}, nil
}

// cookieName holds the token a Visitor's browser is lent its kitchen under.
const cookieName = "demo"

// These are real time, on Demo.RealClock.
const (
	putBackAfter = time.Hour
	// takeOverAfter applies only when every kitchen in the Language is in use, or the
	// address asking holds all it may.
	takeOverAfter             = 10 * time.Minute
	checkKitchensAndSizeEvery = time.Minute
)

type goneReason int

const (
	// restarted is a token the demo doesn't know: it forgets every one on a restart.
	restarted goneReason = iota
	awayAnHour
	takenOver
	// takenByOwnAddress is a kitchen another browser at its address asked for.
	takenByOwnAddress
	// startAgainFailed is a kitchen put back whose Visitor couldn't be signed in to it.
	startAgainFailed
)

func (w goneReason) message() web.Message {
	switch w {
	case awayAnHour:
		return msgAwayAnHour
	case takenOver:
		return msgTakenOver
	case takenByOwnAddress:
		return msgTakenByOwnAddress
	case startAgainFailed:
		return msgStartAgainFailed
	default:
		return msgRestarted
	}
}

type Demo struct {
	// Clock stands at the story's start until Play leaves it at its "now", or at "now"
	// from the start for kitchens already played.
	Clock *clock.Manual
	Auth  *story.FakeAuth
	// Model answers the story's Runs, then the LLM `New` was given.
	Model *story.Router
	// RealClock is real time, kept apart from Clock, which stands still: how long a
	// Visitor has been away from their kitchen, and when to check the database's size.
	RealClock clock.Clock

	kitchens           []story.CastMember
	kitchensPerAddress int
	maxDatabaseMB      int
	ready              atomic.Bool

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
	// Stop ends the demo, for whatever runs it to start it again from Wipe.
	Stop func()
	// DatabaseURL is a superuser's, which the demo's own Postgres has: the demo reads and
	// writes every User's rows past row-level security.
	DatabaseURL    string
	TracerProvider trace.TracerProvider
}

type lending struct {
	// kitchen is its index in kitchens.
	kitchen int
	// access is the access cookie the Visitor was signed in with. The demo's clock stands
	// still, so a sign-in never expires on its own: only this one opens the kitchen.
	access string
	// lastSeen is when, on Demo.RealClock, the Visitor last asked for a page.
	lastSeen time.Time
	// address is where the kitchen was asked for, wherever its Visitor moves; zero once
	// it counts against none. It is kept nowhere else, and never logged.
	address netip.Prefix
	counted milestonesCounted
}

// milestonesCounted are kept through Start again, which is the same loan. Hold mu.
type milestonesCounted map[web.DemoMilestone]bool

// awayFor is whether the Visitor signed in to `l` has been away `d` at `at`.
func (l lending) awayFor(d time.Duration, at time.Time) bool {
	return l.access != "" && at.Sub(l.lastSeen) >= d
}

// reserved holds a kitchen for a browser, before it is signed in or while its kitchen is
// put back, so no one else is lent it, but opens it to no one.
func reserved(ln loan) lending {
	return lending{kitchen: ln.kitchen, address: ln.address, counted: ln.counted}
}

func (l lending) opensTo(access string) bool { return l.access != "" && l.access == access }

// loan is a kitchen as lent to one browser's token.
type loan struct {
	token   string
	kitchen int
	address netip.Prefix
	counted milestonesCounted
}

// New invites a User for each of `cfg.Kitchens`, alternating Languages, into `auth`,
// which the app must reach at its URL. `configured` answers Runs once the story's
// are done.
func New(cfg Config, c *clock.Manual, realClock clock.Clock, auth *story.FakeAuth, configured agent.LLM) *Demo {
	d := &Demo{Clock: c, RealClock: realClock, Auth: auth, Model: story.NewRouter(configured), kitchensPerAddress: cfg.KitchensPerAddress, maxDatabaseMB: cfg.MaxDatabaseMB, lent: map[string]lending{}, goneReasons: map[string]goneReason{}}
	for i := range cfg.Kitchens {
		m := story.CastMember{
			Email:    fmt.Sprintf("kitchen-%02d@demo.invalid", i+1),
			ID:       fmt.Sprintf("00000000-0000-4000-9000-%012d", i+1),
			Language: domain.Languages[i%len(domain.Languages)],
		}
		auth.InviteAs(m.Email, m.ID)
		d.kitchens = append(d.kitchens, m)
	}
	return d
}

// Wipe empties the demo's database, which outlives the app's container on a deploy, for
// the app to migrate and Play to fill again. A demo's always has a demo_copy schema: a
// database with tables but no such schema is another's, given by mistake, and refused.
func Wipe(ctx context.Context, databaseURL string) error {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `
		DO $$
		BEGIN
			IF to_regnamespace('demo_copy') IS NULL AND EXISTS (SELECT FROM pg_tables WHERE schemaname = 'public') THEN
				RAISE EXCEPTION 'database % has tables that are not a demo''s', current_database();
			END IF;
			DROP SCHEMA IF EXISTS demo_copy CASCADE;
			DROP SCHEMA IF EXISTS public CASCADE;
			CREATE SCHEMA public;
			CREATE SCHEMA demo_copy;
		END $$`)
	return err
}

// Play plays every kitchen's story on `app`, then saves a copy of every row in its
// database, the demo_copy schema, for their return.
func (d *Demo) Play(ctx context.Context, app App) error {
	st := story.Stage{App: app.Handler, Clock: d.Clock, Auth: d.Auth, Model: d.Model, Settle: app.Settle}
	if err := story.PlayKitchens(ctx, st, d.kitchens); err != nil {
		return err
	}
	if err := saveCopy(ctx, app.DatabaseURL); err != nil {
		return fmt.Errorf("save a copy of the Demo Kitchens: %w", err)
	}
	return nil
}

// Open starts lending the kitchens a Play left in `app`'s database: before it, a
// kitchen's pages answer that the demo is starting. Clock must stand at the story's
// "now", as Play leaves it. Until `ctx` ends, each kitchen whose Visitor has been away an
// hour is put back, and the demo stops once its database is past Config.MaxDatabaseMB.
func (d *Demo) Open(ctx context.Context, app App, log *slog.Logger) {
	d.ready.Store(true)
	s := server{Demo: d, app: app, log: log}
	d.RealClock.Every(ctx, checkKitchensAndSizeEvery, func(at time.Time) {
		if s.stopIfDatabaseTooLarge(ctx) {
			return
		}
		s.putBackLeftKitchens(ctx, at)
	})
}

// stopIfDatabaseTooLarge is whether it stopped the demo.
func (s server) stopIfDatabaseTooLarge(ctx context.Context) bool {
	sizeMB, err := databaseMB(ctx, s.app.DatabaseURL)
	if err != nil {
		s.log.ErrorContext(ctx, "measure the demo's database", "err", err)
		return false
	}
	if sizeMB <= s.maxDatabaseMB {
		return false
	}
	s.log.WarnContext(ctx, "the demo stops, to start again: its database is too large", "mb", sizeMB, "max_mb", s.maxDatabaseMB)
	s.app.Stop()
	return true
}

func databaseMB(ctx context.Context, databaseURL string) (int, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)
	var mb int
	err = conn.QueryRow(ctx, `SELECT pg_database_size(current_database()) / (1024 * 1024)`).Scan(&mb)
	return mb, err
}

// putBackLeftKitchens puts back and frees each kitchen whose Visitor has been away an
// hour at `at`.
func (s server) putBackLeftKitchens(ctx context.Context, at time.Time) {
	s.mu.Lock()
	var left []loan
	for token, l := range s.lent {
		if l.awayFor(putBackAfter, at) {
			// Of no address: it counts against its own no more.
			ln := loan{token: token, kitchen: l.kitchen}
			left = append(left, ln)
			s.goneReasons[token] = awayAnHour
			s.lent[token] = reserved(ln)
		}
	}
	s.mu.Unlock()
	for _, ln := range left {
		s.putBackAndFree(ctx, ln)
	}
}

// putBackAndFree puts back and frees a kitchen already reserved. One that fails to go
// back stays reserved, which is logged.
func (s server) putBackAndFree(ctx context.Context, ln loan) {
	if err := s.putBack(ctx, ln); err != nil {
		s.log.ErrorContext(ctx, "put back a Demo Kitchen its Visitor left", "err", err)
		return
	}
	s.mu.Lock()
	delete(s.lent, ln.token)
	s.mu.Unlock()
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
	pages := web.InBrowserLanguage(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The kitchen's id on every request would tell a Visitor's path.
		ctx := telemetry.WithUserUnnamed(r.Context())
		r = r.WithContext(web.WithRulesAnswering(web.WithDemo(ctx)))
		p := r.URL.Path
		switch {
		case p == "/privacy", p == "/sw.js", p == "/manifest.webmanifest", strings.HasPrefix(p, "/static/"):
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
			if ln, ok := d.loanOf(r); ok {
				app.Handler.ServeHTTP(w, s.withGuide(r, ln))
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Out here, web.InBrowserLanguage's own redirects carry it too.
		w.Header().Set("X-Robots-Tag", "noindex")
		pages.ServeHTTP(w, r)
	})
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
	return loan{token: c.Value, kitchen: l.kitchen, address: l.address, counted: l.counted}, true
}

// goneReasonOf is why the kitchen the browser's demo cookie names is no longer its own,
// and the Language it was in: at once, while the kitchen is still put back. A token still
// lent, to a sign-in of the browser's from before Start again, isn't gone.
func (d *Demo) goneReasonOf(r *http.Request) (goneReason, domain.Language, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return 0, "", false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	reason, gone := d.goneReasons[c.Value]
	if _, ok := d.lent[c.Value]; ok && !gone {
		return 0, "", false
	}
	l, ok := tokenLanguage(c.Value)
	if !ok {
		l = web.LanguageOf(r.Context())
	}
	return reason, l, true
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
	// A browser may keep a 410, and show it over the next kitchen's Today.
	w.Header().Set("Cache-Control", "no-store")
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
	ln, t := s.take(newToken(l), l, addressOf(r))
	switch t.refusal {
	case kitchensInUse:
		s.full(w, r, l)
		return
	case addressAtLimit:
		ctx := web.WithLanguage(r.Context(), l)
		httpx.Render(w, r.WithContext(ctx), s.log, http.StatusTooManyRequests, addressAtLimitPage(s.Clock.Now()))
		return
	}
	ctx := context.WithoutCancel(r.Context())
	if t.exchanged.token != "" {
		s.putBackAndFree(ctx, t.exchanged)
	}
	// The Visitor it was taken from left it as they used it.
	if t.tookOver {
		if err := s.putBack(ctx, ln); err != nil {
			httpx.ServerError(w, r, s.log, "put back a Demo Kitchen taken over", err)
			return
		}
	}
	// The pages with no session speak the kitchen's Language too.
	web.KeepLanguage(w, r, l)
	if s.signInto(w, r, ln) {
		s.countFirst(r.Context(), ln, web.DemoKitchenLent)
	}
}

// countFirst makes a span of the loan's first time at `m`. It is under no request, whose
// address could tell which kitchen it was.
func (s server) countFirst(ctx context.Context, ln loan, m web.DemoMilestone) {
	s.mu.Lock()
	again := ln.counted[m]
	ln.counted[m] = true
	s.mu.Unlock()
	if again {
		return
	}
	_, span := s.app.TracerProvider.Tracer("github.com/simopzz/dandori/internal/demo").Start(ctx, "demo milestone",
		trace.WithNewRoot(), trace.WithAttributes(telemetry.DemoMilestone.String(string(m))))
	span.End()
}

// signInto signs the browser in as the User of the kitchen `ln` lends it, and leads it to
// Today. When it can't, it answers with the error and is false.
func (s server) signInto(w http.ResponseWriter, r *http.Request, ln loan) bool {
	cookies, err := story.SignIn(r.Context(), s.app.Handler, s.Auth, s.kitchens[ln.kitchen].Email)
	if err != nil {
		s.free(ln)
		httpx.ServerError(w, r, s.log, "lend a Demo Kitchen", err)
		return false
	}
	secure := httpx.IsHTTPS(r)
	// The demo cookie lasts as the sign-in does: a browser that kept one but not the
	// other would be lent a second kitchen.
	maxAge := 0
	l := reserved(ln)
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
	resetGuide(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return true
}

func demoCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode}
}

func resetGuide(w http.ResponseWriter) {
	for _, name := range []string{guideFoldCookie, guideStepCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1})
	}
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
	s.lent[ln.token] = reserved(ln)
	s.mu.Unlock()
	// A Visitor who closes the tab mid-return would otherwise leave it half done.
	if err := s.putBack(context.WithoutCancel(r.Context()), ln); err != nil {
		httpx.ServerError(w, r, s.log, "put a Demo Kitchen back", err)
		return loan{}, false
	}
	return ln, true
}

// putBack stops the kitchen's Runs, then puts back its rows. One that fails to go back
// stays reserved, held by no address.
func (s server) putBack(ctx context.Context, ln loan) error {
	userID := s.kitchens[ln.kitchen].ID
	s.app.StopRunsOf(userID)
	err := s.restoreRows(ctx, userID)
	if err != nil {
		ln.address = netip.Prefix{}
		s.mu.Lock()
		s.lent[ln.token] = reserved(ln)
		s.mu.Unlock()
	}
	return err
}

// restoreRows puts back every row of the User as the copy has them, ids included, with
// foreign key checks off. A table with no column telling a User's rows fails it, rather
// than be left as the Visitor left it.
func (s server) restoreRows(ctx context.Context, userID string) error {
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
	if ln, ok := s.putBackLent(w, r); ok && !s.signInto(w, r, ln) {
		s.mu.Lock()
		s.goneReasons[ln.token] = startAgainFailed
		s.mu.Unlock()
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
	resetGuide(w)
	// htmx can't follow a redirect to another site.
	if httpx.IsHTMX(r) {
		w.Header().Set("HX-Redirect", web.LandingURL)
		return
	}
	http.Redirect(w, r, web.LandingURL, http.StatusSeeOther)
}

// addressOf is the address `r` came from, as Caddy forwards it: the whole of an IPv4 one,
// the /64 of an IPv6 one, which is a single customer's. Caddy drops what the browser
// itself put in the header.
func addressOf(r *http.Request) netip.Prefix {
	forwarded := r.Header.Get("X-Forwarded-For")
	ip, err := netip.ParseAddr(strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:]))
	if err != nil {
		direct, _ := netip.ParseAddrPort(r.RemoteAddr)
		ip = direct.Addr()
	}
	ip = ip.Unmap()
	bits := 64
	if ip.Is4() {
		bits = 32
	}
	address, _ := ip.Prefix(bits)
	return address
}

type refusal int

const (
	notRefused refusal = iota
	kitchensInUse
	addressAtLimit
)

// taking is how a kitchen was taken, or why none was.
type taking struct {
	refusal refusal
	// tookOver says another browser held the kitchen, so it must be put back first.
	tookOver bool
	// exchanged is the address's own kitchen in the other Language, reserved, to put back
	// and free in return; zero when there is none.
	exchanged loan
}

// take lends `token` a kitchen in Language `l`, asked for from `address`. An address that
// holds all it may gives up its own kitchen left longest: lent again if it is in `l`, or
// else exchanged for one that is.
func (d *Demo) take(token string, l domain.Language, address netip.Prefix) (loan, taking) {
	d.mu.Lock()
	defer d.mu.Unlock()
	held := 0
	for _, ln := range d.lent {
		if ln.address == address {
			held++
		}
	}
	own := ""
	if held >= d.kitchensPerAddress {
		own = d.leftLongest(func(ln lending) bool { return ln.address == address })
		if own == "" {
			return loan{}, taking{refusal: addressAtLimit}
		}
	}
	var i int
	var takenFrom string
	if own != "" && d.kitchens[d.lent[own].kitchen].Language == l {
		i, takenFrom = d.lent[own].kitchen, own
	} else {
		var ok bool
		if i, takenFrom, ok = d.nextKitchen(l); !ok {
			return loan{}, taking{refusal: kitchensInUse}
		}
	}
	t := taking{tookOver: takenFrom != ""}
	// A kitchen taken over from the address itself already makes room for this one.
	if own != "" && d.lent[takenFrom].address != address {
		// Of no address: it counts against this one no more.
		t.exchanged = loan{token: own, kitchen: d.lent[own].kitchen}
		d.lent[own] = reserved(t.exchanged)
		d.goneReasons[own] = takenByOwnAddress
	}
	if takenFrom != "" {
		d.goneReasons[takenFrom] = takenOver
		if d.lent[takenFrom].address == address {
			d.goneReasons[takenFrom] = takenByOwnAddress
		}
		delete(d.lent, takenFrom)
	}
	ln := loan{token: token, kitchen: i, address: address, counted: milestonesCounted{}}
	d.lent[token] = reserved(ln)
	return ln, t
}

// leftLongest is the token lent the kitchen whose Visitor has been away longest, if
// takeOverAfter, of the lendings `counts` accepts; "" when there is none. Hold mu.
func (d *Demo) leftLongest(counts func(lending) bool) string {
	now := d.RealClock.Now()
	longest := ""
	for token, ln := range d.lent {
		if counts(ln) && ln.awayFor(takeOverAfter, now) &&
			(longest == "" || ln.lastSeen.Before(d.lent[longest].lastSeen)) {
			longest = token
		}
	}
	return longest
}

// nextKitchen is the kitchen in Language `l` to lend next: the first not lent, or else
// the one left longest, lent to the token `takenFrom`. Hold mu.
func (d *Demo) nextKitchen(l domain.Language) (kitchen int, takenFrom string, ok bool) {
	taken := map[int]bool{}
	for _, ln := range d.lent {
		taken[ln.kitchen] = true
	}
	for i, k := range d.kitchens {
		if k.Language == l && !taken[i] {
			return i, "", true
		}
	}
	takenFrom = d.leftLongest(func(ln lending) bool { return d.kitchens[ln.kitchen].Language == l })
	return d.lent[takenFrom].kitchen, takenFrom, takenFrom != ""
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
	_ = startingPage(now, story.Now(now.Location()), lines).Render(r.Context(), w)
}

func (s server) entry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := entryPage(s.Clock.Now()).Render(r.Context(), w); err != nil {
		httpx.ServerError(w, r, s.log, "render the demo's entry", err)
	}
}
