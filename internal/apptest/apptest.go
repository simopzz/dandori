// Package apptest starts Dandori in-process over HTTP against a real, freshly migrated
// Postgres + pgvector database of its own, for tests at the app seam. The app runs on a
// Manual clock the test sets and steps, directly or through POST /_test/clock: a switch
// the dev mode serves too, on the same paths, so the production binary, which never
// mounts it, has none.
//
// DANDORI_TEST_DATABASE_URL must point at a disposable Postgres server with pgvector, as
// a superuser (`mise run testdb`). pgtestdb migrates a template database once per set of
// migrations and clones it for every test; WithDemo's are played too, once per number of
// kitchens in each test process.
package apptest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver pgtestdb connects with
	"github.com/peterldowns/pgtestdb"
	"github.com/peterldowns/pgtestdb/migrators/goosemigrator"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/internal/telemetry"
)

type Harness struct {
	URL    string
	Client *http.Client
	// Clock stands at Monday 2 November 2026 in clock.DefaultZone, unless an option sets
	// it, until the test moves it. Moving it past a beat runs the scheduler before
	// Set returns.
	Clock *clock.Manual
	Auth  *FakeAuth
	// Model gives each request its next scripted answer, except in demo mode.
	Model *fakellm.LLM
	// Demo is set only in demo mode.
	Demo *demo.Demo
	// DemoRealClock stands in, in demo mode, for the real clock on which the demo counts
	// how long each Visitor has been away. Moving it past a minute puts back every
	// kitchen left an hour, and checks the database's size, before Set returns.
	DemoRealClock *clock.Manual

	app     *app.App
	restart func(t testing.TB)
	// playDemo plays and opens the Demo Kitchens of a demo not yet played.
	playDemo func(t testing.TB)

	databaseURL string
	log         *logBuffer
	handler     http.Handler
	contexts    openContexts
}

// Handler is without the dev routes, for a driver that asks it in-process, as the dev
// seed does.
func (h *Harness) Handler() http.Handler { return h.handler }

type Option func(*settings)

type settings struct {
	config     func(*app.Config)
	unmigrated bool
	startsAt   time.Time
	demo       *demoOptions
	// demoMaxDatabaseMB is of no effect outside demo mode.
	demoMaxDatabaseMB int
}

type demoOptions struct {
	kitchens int
	starting bool
}

// WithConfig's changes stack.
func WithConfig(configure func(*app.Config)) Option {
	return func(s *settings) {
		earlier := s.config
		s.config = func(c *app.Config) {
			if earlier != nil {
				earlier(c)
			}
			configure(c)
		}
	}
}

// WithUnmigratedDatabase is as on a first deploy: the app's own startup applies
// every migration.
func WithUnmigratedDatabase() Option {
	return func(s *settings) { s.unmigrated = true }
}

func WithClockAt(at time.Time) Option {
	return func(s *settings) { s.startsAt = at }
}

// WithDemo boots the app in demo mode, as DANDORI_DEMO_KITCHENS does, with `kitchens`
// Demo Kitchens, half in each Language, already played, the clock at the story's end: its
// database is a copy of one played once for the package's tests, without WithConfig's
// changes. The server is the demo's: it serves no /_test/ route.
func WithDemo(kitchens int) Option {
	return func(s *settings) { s.demo = &demoOptions{kitchens: kitchens} }
}

// WithDemoStarting is WithDemo leaving its kitchens unplayed until PlayDemo, which plays
// them on the test's own app: for a test about the play itself.
func WithDemoStarting(kitchens int) Option {
	return func(s *settings) { s.demo = &demoOptions{kitchens: kitchens, starting: true} }
}

// WithDemoMaxDatabaseMB, beside WithDemo, restarts the demo, as Compose does, at each
// minute of DemoRealClock its database is past `mb`: Set returns once it has
// played again.
func WithDemoMaxDatabaseMB(mb int) Option {
	return func(s *settings) { s.demoMaxDatabaseMB = mb }
}

// Start runs the test in parallel, tearing everything down when it ends. A failed test's
// database is kept for inspection, and the test prints the requests its app served, in
// order, then what the app logged.
func Start(t testing.TB, opts ...Option) *Harness {
	t.Helper()
	// Each test has its own app, database and clock, so every one runs in parallel.
	if p, ok := t.(interface{ Parallel() }); ok {
		p.Parallel()
	}
	s := settings{demoMaxDatabaseMB: demo.DefaultMaxDatabaseMB}
	for _, opt := range opts {
		opt(&s)
	}

	adminURL := os.Getenv("DANDORI_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("DANDORI_TEST_DATABASE_URL is not set; run tests through mise and start the test database with `mise run testdb`")
	}
	admin, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse DANDORI_TEST_DATABASE_URL: %v", err)
	}
	password, _ := admin.User.Password()
	port := admin.Port()
	if port == "" {
		port = "5432"
	}
	var migrator pgtestdb.Migrator = goosemigrator.New("migrations", goosemigrator.WithFS(db.Migrations()))
	if s.unmigrated {
		migrator = pgtestdb.NoopMigrator{}
	}
	if s.demo != nil && !s.demo.starting {
		migrator = demoMigrator{Migrator: migrator, kitchens: s.demo.kitchens, start: story.Start(zone(t))}
	}
	instance := pgtestdb.Custom(t, pgtestdb.Config{
		DriverName:                "pgx",
		Host:                      admin.Hostname(),
		Port:                      port,
		User:                      admin.User.Username(),
		Password:                  password,
		Database:                  strings.TrimPrefix(admin.Path, "/"),
		Options:                   admin.RawQuery, // keeps sslmode and friends from the URL
		ForceTerminateConnections: true,
		// Migrate and connect as the admin role, like the app's `postgres` role on
		// Supabase: enabling pgvector needs more than a plain role.
		TestRole: &pgtestdb.Role{Username: admin.User.Username(), Password: password},
	}, migrator)

	log := &logBuffer{}
	var logTo io.Writer = log
	if testing.Verbose() {
		logTo = io.MultiWriter(log, os.Stderr)
	}
	logger := telemetry.Logger(logTo, nil)
	startsAt := s.startsAt
	switch {
	case s.demo != nil && s.demo.starting:
		startsAt = story.Start(zone(t))
	case s.demo != nil:
		startsAt = story.Now(zone(t))
	case startsAt.IsZero():
		startsAt = time.Date(2026, time.November, 2, 0, 0, 0, 0, zone(t))
	}
	manual := clock.NewManual(startsAt)
	fake := startFakeAuth(t, manual)
	model := fakellm.New()
	cfg := app.Config{
		DatabaseURL: instance.URL(),
		Clock:       manual,
		Auth:        fake.AuthConfig(),
		// A retry waits next to nothing.
		Runs: runs.Config{LLM: model, Backoff: time.Millisecond},
	}
	var demoMode *demo.Demo
	var realClock *clock.Manual
	if s.demo != nil {
		realClock = clock.NewManual(time.Date(2026, time.December, 21, 9, 0, 0, 0, time.UTC))
		demoMode = newDemo(s.demo.kitchens, s.demoMaxDatabaseMB, manual, realClock, fake.FakeAuth)
		cfg.Runs.LLM = demoMode.Model
	}
	if s.config != nil {
		s.config(&cfg)
	}
	h := &Harness{Clock: manual, Auth: fake, Model: model, Demo: demoMode, DemoRealClock: realClock, databaseURL: instance.URL(), log: log}
	// Registered before the browsers' and the server's cleanups, so it runs after them:
	// after a page's error has failed the test, and once every request has answered.
	var served requests
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("requests:\n%s", served.String())
			if logged := h.Logged(); logged != "" {
				t.Logf("logged:\n%s", logged)
			} else {
				t.Log("logged: nothing")
			}
		}
	})
	var handler atomic.Pointer[http.Handler]
	stop := func() {}
	boot := func(t testing.TB) {
		t.Helper()
		a, err := app.New(context.Background(), cfg, logger)
		if err != nil {
			t.Fatal(err)
		}
		hd := a.Handler()
		handler.Store(&hd)
		scheduled, stopBeats := context.WithCancel(context.Background())
		a.Schedule(scheduled)
		h.app, stop = a, func() { stopBeats(); a.Close() }
	}
	boot(t)
	h.restart = func(t testing.TB) {
		stop()
		boot(t)
	}
	// Not a ServeMux: the pattern it matched would name every request's span "GET /".
	setClock := devmode.ClockSwitch(manual)
	appHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*handler.Load()).ServeHTTP(w, r) })
	seed := devmode.Seed(appHandler)
	var serving http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/_test/clock":
			setClock(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/_test/seed":
			seed(w, r)
		default:
			appHandler(w, r)
		}
	})
	demoApp := demo.App{
		Handler: appHandler, Settle: h.Settle, DatabaseURL: instance.URL(),
		// The app changes when the test restarts it.
		StopRunsOf:     func(userID string) { h.app.StopRunsOf(userID) },
		TracerProvider: cfg.TracerProvider,
	}
	if demoApp.TracerProvider == nil {
		demoApp.TracerProvider = noop.NewTracerProvider()
	}
	var serveDemo func()
	if demoMode != nil {
		// A restart serves another Demo at the same address.
		var demoHandler atomic.Pointer[http.Handler]
		serveDemo = func() {
			hd := demoMode.Handler(demoApp, logger)
			demoHandler.Store(&hd)
		}
		serving = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*demoHandler.Load()).ServeHTTP(w, r) })
	}
	srv := httptest.NewServer(served.record(serving))
	t.Cleanup(func() {
		srv.Close()
		stop()
	})
	fake.SiteURL = srv.URL
	client := srv.Client()
	client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	h.URL, h.Client, h.handler = srv.URL, client, appHandler
	if demoMode != nil {
		open := func(t testing.TB) {
			ctx, closeDemo := context.WithCancel(t.Context())
			demoApp.Stop = func() {
				closeDemo()
				stop()
				if err := demo.Wipe(t.Context(), instance.URL()); err != nil {
					t.Fatal(err)
				}
				manual.SkipTo(story.Start(zone(t)))
				demoMode = newDemo(s.demo.kitchens, s.demoMaxDatabaseMB, manual, realClock, fake.FakeAuth)
				h.Demo, cfg.Runs.LLM = demoMode, demoMode.Model
				boot(t)
				serveDemo()
				h.playDemo(t)
			}
			demoMode.Open(ctx, demoApp, logger)
		}
		serveDemo()
		h.playDemo = func(t testing.TB) {
			t.Helper()
			if err := demoMode.Play(t.Context(), demoApp); err != nil {
				t.Fatal(err)
			}
			open(t)
		}
		if !s.demo.starting {
			// The play signed every kitchen's User in, on an Auth of its own.
			for _, email := range fake.Invitees() {
				fake.Confirm(email)
			}
			open(t)
		}
	}
	return h
}

// PlayDemo plays the Demo Kitchens WithDemoStarting left unplayed.
func (h *Harness) PlayDemo(t testing.TB) {
	t.Helper()
	h.playDemo(t)
}

// Restart keeps the database and the address, as a deploy or a crash and restart does:
// Users stay signed in.
func (h *Harness) Restart(t testing.TB) {
	t.Helper()
	h.restart(t)
}

func (h *Harness) Settle() { h.app.Settle() }

func (h *Harness) Logged() string { return h.log.String() }

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func zone(t testing.TB) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func startFakeAuth(t testing.TB, c clock.Clock) *FakeAuth {
	t.Helper()
	auth, stop, err := serveFakeAuth(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return &FakeAuth{auth}
}

func serveFakeAuth(c clock.Clock) (auth *story.FakeAuth, stop func(), err error) {
	auth, err = story.NewFakeAuth(c)
	if err != nil {
		return nil, nil, err
	}
	srv := httptest.NewServer(auth.Handler())
	auth.URL = srv.URL
	return auth, srv.Close, nil
}

// Exec is for fixtures of what the app can't create through its pages yet.
func (h *Harness) Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, h.databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// Refuses checks the database refuses `sql` with the SQLSTATE `code`, for a test of what
// the database itself holds to: a typo in `sql` fails it.
func (h *Harness) Refuses(t testing.TB, code, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, h.databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql, args...)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != code {
		t.Errorf("the database answered %s with %v, want it refused with %s", sql, err, code)
	}
}

// Scan reads the one row `sql` gives as the admin role, for a test checking what no page
// shows yet.
func (h *Harness) Scan(t testing.TB, dest any, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, h.databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	defer conn.Close(ctx)
	if err := conn.QueryRow(ctx, sql, args...).Scan(dest); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       string
	// Method and Path are a GET of the new location when a POST was redirected.
	Method string
	Path   string
}

func (h *Harness) Get(t testing.TB, path string) Response {
	t.Helper()
	res, err := h.Client.Get(h.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("GET %s: read body: %v", path, err)
	}
	return Response{StatusCode: res.StatusCode, Header: res.Header, Body: string(body), Method: res.Request.Method, Path: res.Request.URL.Path}
}

func (h *Harness) GetWithHeader(t testing.TB, path string, header http.Header) Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	return h.do(t, req)
}

func (h *Harness) HTMXGet(t testing.TB, path string) Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("HX-Request", "true")
	return h.do(t, req)
}

func (h *Harness) GetIfNoneMatch(t testing.TB, path, etag string) Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("If-None-Match", etag)
	return h.do(t, req)
}

// PostForm follows any redirect.
func (h *Harness) PostForm(t testing.TB, path string, form url.Values) Response {
	t.Helper()
	return h.postForm(t, path, form, false)
}

func (h *Harness) HTMXPostForm(t testing.TB, path string, form url.Values) Response {
	t.Helper()
	return h.postForm(t, path, form, true)
}

func (h *Harness) postForm(t testing.TB, path string, form url.Values, htmx bool) Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	return h.do(t, req)
}

func (h *Harness) do(t testing.TB, req *http.Request) Response {
	t.Helper()
	res, err := h.Client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", req.Method, req.URL.Path, err)
	}
	return Response{StatusCode: res.StatusCode, Header: res.Header, Body: string(body), Method: res.Request.Method, Path: res.Request.URL.Path}
}
