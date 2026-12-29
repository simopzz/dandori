// Package app wires Dandori together: the database and the HTTP handlers. Tests start it
// in-process through internal/apptest.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/simopzz/dandori/internal/auth"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/landing"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/planning"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/telemetry"
	"github.com/simopzz/dandori/internal/today"
	"github.com/simopzz/dandori/internal/web"
)

type Config struct {
	DatabaseURL string
	// Clock is the only time the app reads: the real one in production, one a test sets
	// and steps in apptest.
	Clock clock.Clock
	Auth  auth.Config
	// Runs' unset fields runs.New fills in.
	Runs runs.Config
	// TracerProvider makes the spans of every request, query, beat, Run, call to the
	// model and call to Supabase Auth; without it, none are made.
	TracerProvider trace.TracerProvider
	// PlanChecks is planning.DefaultChecks when 0.
	PlanChecks int
	// FaroURL is where the pages send the browser's telemetry; without it, they load
	// no Faro.
	FaroURL string
}

type App struct {
	pool        *pgxpool.Pool
	clock       clock.Clock
	spans       trace.TracerProvider
	faroURL     string
	log         *slog.Logger
	auth        *auth.Service
	profile     *profile.Service
	ingredients *ingredients.Service
	recipes     *recipes.Service
	kitchen     *kitchen.Service
	ledger      *ledger.Service
	planning    *planning.Service
	today       *today.Service
	runs        *runs.Engine
}

// New fails rather than serve on a database it can't use: Docker Compose restarts it, and
// a deploy that never comes up healthy fails.
func New(ctx context.Context, cfg Config, log *slog.Logger) (*App, error) {
	if cfg.Clock == nil {
		return nil, errors.New("app.Config has no Clock")
	}
	spans := cfg.TracerProvider
	if spans == nil {
		spans = noop.NewTracerProvider()
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL, spans)
	if err != nil {
		return nil, err
	}
	a := &App{pool: pool, clock: cfg.Clock, spans: spans, faroURL: cfg.FaroURL, log: log, auth: auth.New(pool, cfg.Auth, cfg.Clock, spans), profile: profile.New(pool, cfg.Clock, planning.HasCycle), ingredients: ingredients.New(pool), ledger: ledger.New(pool)}
	a.runs = runs.New(pool, cfg.Clock, cfg.Runs, spans, log)
	a.recipes = recipes.New(pool, a.ingredients, a.runs)
	a.kitchen = kitchen.New(pool, a.ingredients, planning.NextSlotByPortionID)
	a.planning = planning.New(pool, a.clock, a.runs, a.profile, a.ingredients, cfg.PlanChecks)
	a.today = today.New(pool, a.profile, a.ledger, a.planning, a.kitchen)
	if err := a.ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	migrateCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := db.Migrate(migrateCtx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	if err := a.runs.FailLeftGoing(migrateCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("fail the Runs left going: %w", err)
	}
	return a, nil
}

// Close ends every Run going before it releases the database.
func (a *App) Close() {
	a.runs.Stop()
	a.pool.Close()
}

func (a *App) Settle() { a.runs.Wait() }

func (a *App) StopRunsOf(userID string) { a.runs.StopRunsOf(userID) }

// Schedule beats on the app's clock every ledger.BeatEvery until `ctx` ends, each beat
// a span.
func (a *App) Schedule(ctx context.Context) {
	tracer := a.spans.Tracer("github.com/simopzz/dandori/internal/app")
	a.clock.Every(ctx, ledger.BeatEvery, func(at time.Time) {
		ctx, span := tracer.Start(ctx, "kitchen beat")
		defer span.End()
		a.planning.Beat(ctx, at, a.log)
	})
}

// Handler returns the app's HTTP routes. Every page speaks the signed-in User's Language,
// and asks them for it before anything else; pages before signing in speak the one they
// were switched to, or the browser's. A page shows the floating Notice the plain post
// before its redirect left. Every signed-in page first brings the User's kitchen up to
// now, Deliveries arrived included (ADR-0021). Every request but the health check and the
// assets is a span with no parent: one a traceparent header names, sent from the
// internet, is ignored. The span says who asked, in what Language, and why a request was
// refused, never with their email or address (docs/agents/grafana.md).
func (a *App) Handler() http.Handler {
	signIn := auth.Handlers{Service: a.auth, Clock: a.clock, Log: a.log}
	prof := profile.Handlers{Service: a.profile, Clock: a.clock, Log: a.log, Email: a.auth.Email}
	kit := kitchen.Handlers{Service: a.kitchen, Clock: a.clock, Log: a.log}
	ings := ingredients.Handlers{Service: a.ingredients, Clock: a.clock, Log: a.log}
	recs := recipes.Handlers{Service: a.recipes, Clock: a.clock, Log: a.log}
	plan := planning.Handlers{Service: a.planning, Kitchen: a.kitchen, Clock: a.clock, Log: a.log}
	run := runs.Handlers{
		Engine: a.runs,
		Kinds:  []runs.KindPage{recs.RunPage(), plan.RunPage()},
		Clock:  a.clock,
		Log:    a.log,
	}
	day := today.Handlers{Service: a.today, Clock: a.clock, Log: a.log}
	choosing := func(h http.HandlerFunc) http.Handler {
		return through(h, forSignedIn, signIn.SignedIn, userNoted, plan.UpToNow)
	}
	signedIn := func(h http.HandlerFunc) http.Handler {
		return through(h, forSignedIn, signIn.SignedIn, userNoted, plan.UpToNow, prof.LanguageChosen, languageNoted)
	}
	whoAsks := func(h http.Handler) http.Handler {
		return through(h, signIn.SignedIn, userNoted, prof.LanguageChosen, languageNoted)
	}
	mux := http.NewServeMux()
	web.Assets(mux)
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /sign-in", signIn.ShowSignIn)
	mux.HandleFunc("POST /sign-in", signIn.SendLink)
	mux.HandleFunc("GET /sign-in/sent", signIn.ShowLinkSent)
	mux.HandleFunc("GET /auth/confirm", signIn.ShowConfirm)
	mux.HandleFunc("POST /auth/confirm", signIn.Confirm)
	mux.HandleFunc("POST /sign-out", signIn.SignOut)
	mux.Handle("GET /language", choosing(prof.ShowLanguageChoice))
	mux.Handle("POST /language", choosing(prof.ChooseLanguage))
	mux.HandleFunc("GET /privacy", a.privacy)
	mux.Handle("GET /{$}", withReferringHost(a.landingWithNoSession(signedIn(day.Show))))
	mux.Handle("GET /today/put-away", signedIn(day.ShowDeliveryPutAway))
	mux.Handle("GET /plan", signedIn(plan.Show))
	mux.Handle("POST /plan", signedIn(plan.Open))
	mux.Handle("GET /plan/open", signedIn(plan.ShowOpen))
	mux.Handle("GET /plan/cycles/{id}", signedIn(plan.ShowCycle))
	mux.Handle("GET /plan/cycles/{id}/drop", signedIn(plan.ShowDrop))
	mux.Handle("GET /plan/cycles/{id}/drop/sheet", signedIn(plan.ShowDropSheet))
	mux.Handle("POST /plan/cycles/{id}/drop", signedIn(plan.Drop))
	mux.Handle("GET /plan/cycles/{id}/check", signedIn(plan.ShowKitchenCheck))
	mux.Handle("GET /plan/cycles/{id}/grocery-list", signedIn(plan.ShowGroceryList))
	mux.Handle("POST /plan/cycles/{id}/ordered", signedIn(plan.MarkOrdered))
	mux.Handle("POST /plan/cycles/{id}/tentative", signedIn(plan.UndoOrdered))
	mux.Handle("POST /plan/cycles/{id}/plan", signedIn(plan.ConfirmKitchenCheck))
	mux.Handle("POST /plan/cycles/{id}/again", signedIn(plan.PlanAgain))
	mux.Handle("POST /plan/cycles/{id}/changes", signedIn(plan.AskForChanges))
	mux.Handle("POST /plan/proposals/{id}/approve", signedIn(plan.Approve))
	mux.Handle("POST /plan/proposals/{id}/reject", signedIn(plan.Reject))
	mux.Handle("GET /plan/drafts/{id}", signedIn(plan.ShowRecipeDraft))
	mux.Handle("GET /plan/drafts/{id}/sheet", signedIn(plan.ShowRecipeDraftSheet))
	mux.Handle("GET /plan/slots/{on}/{kind}/deviation", signedIn(plan.ShowDeviation))
	mux.Handle("GET /plan/slots/{on}/{kind}/deviation/sheet", signedIn(plan.ShowDeviationSheet))
	mux.Handle("POST /plan/slots/{on}/{kind}/deviation", signedIn(plan.LogDeviation))
	mux.Handle("POST /plan/slots/{on}/{kind}/deviation/remove", signedIn(plan.RemoveDeviation))
	mux.Handle("GET /plan/prep-sessions/{id}", signedIn(plan.ShowPrepSession))
	mux.Handle("GET /plan/prep-sessions/{id}/sheet", signedIn(plan.ShowPrepSessionSheet))
	mux.Handle("GET /plan/prep-sessions/{id}/not-prepared", signedIn(plan.ShowNotPrepared))
	mux.Handle("GET /plan/prep-sessions/{id}/not-prepared/sheet", signedIn(plan.ShowNotPreparedSheet))
	mux.Handle("POST /plan/prep-sessions/{id}/not-prepared", signedIn(plan.LogNotPrepared))
	mux.Handle("POST /plan/prep-sessions/{id}/not-prepared/remove", signedIn(plan.RemoveNotPrepared))
	mux.Handle("GET /plan/deviations/{id}", signedIn(plan.ShowDeviationOf))
	mux.Handle("GET /profile", signedIn(prof.Show))
	mux.Handle("POST /profile/language", signedIn(prof.ChangeLanguage))
	mux.Handle("POST /profile/targets", signedIn(prof.SaveTargets))
	mux.Handle("POST /profile/times", signedIn(prof.SaveSlotTimes))
	mux.Handle("POST /profile/meal-out", signedIn(prof.SaveMealOutEstimate))
	mux.Handle("POST /profile/foods", signedIn(prof.SaveDietaryRestrictions))
	mux.Handle("POST /profile/appliances", signedIn(prof.SaveAppliances))
	mux.Handle("POST /profile/brief", signedIn(prof.SavePlanningBrief))
	mux.Handle("GET /recipes", signedIn(recs.Library))
	mux.Handle("POST /recipes", signedIn(recs.Add))
	mux.Handle("GET /recipes/paste", signedIn(recs.ShowPaste))
	mux.Handle("GET /recipes/paste/sheet", signedIn(recs.ShowPasteSheet))
	mux.Handle("POST /recipes/paste", signedIn(recs.Paste))
	mux.Handle("GET /recipe-drafts/{id}", signedIn(recs.ShowRecipeDraft))
	mux.Handle("POST /recipe-drafts/{id}", signedIn(recs.AcceptRecipeDraft))
	mux.Handle("GET /recipe-drafts/{id}/discard", signedIn(recs.ShowDiscardRecipeDraft))
	mux.Handle("GET /recipe-drafts/{id}/discard/sheet", signedIn(recs.ShowDiscardRecipeDraftSheet))
	mux.Handle("POST /recipe-drafts/{id}/discard", signedIn(recs.DiscardRecipeDraft))
	mux.Handle("GET /runs", signedIn(run.List))
	mux.Handle("GET /runs/list", signedIn(run.ShowList))
	mux.Handle("GET /runs/{id}", signedIn(run.Show))
	mux.Handle("GET /runs/{id}/events", signedIn(run.Stream))
	mux.Handle("POST /runs/{id}/cancel", signedIn(run.Cancel))
	mux.Handle("GET /recipes/new", signedIn(recs.ShowNew))
	mux.Handle("GET /recipes/list", signedIn(recs.ShowList))
	mux.Handle("GET /recipes/ingredient-row", signedIn(recs.ShowRow))
	mux.Handle("GET /recipes/ingredient-row/blank", signedIn(recs.ShowBlankRow))
	mux.Handle("GET /recipes/step-row/blank", signedIn(recs.ShowBlankStep))
	mux.Handle("GET /recipes/{id}", signedIn(recs.Show))
	mux.Handle("POST /recipes/{id}", signedIn(recs.Edit))
	mux.Handle("GET /recipes/{id}/edit", signedIn(recs.ShowEdit))
	mux.Handle("GET /recipes/{id}/delete", signedIn(recs.ShowDelete))
	mux.Handle("GET /recipes/{id}/delete/sheet", signedIn(recs.ShowDeleteSheet))
	mux.Handle("POST /recipes/{id}/delete", signedIn(recs.Delete))
	mux.Handle("GET /kitchen", signedIn(kit.Show))
	mux.Handle("GET /kitchen/stock", signedIn(kit.ShowContents))
	mux.Handle("GET /kitchen/movements", signedIn(kit.ShowMovements))
	mux.Handle("GET /kitchen/movements/sheet", signedIn(kit.ShowMovementsSheet))
	mux.Handle("GET /kitchen/count", signedIn(kit.ShowCount))
	mux.Handle("GET /kitchen/count/sheet", signedIn(kit.ShowCountSheet))
	mux.Handle("GET /kitchen/count/list", signedIn(kit.ShowCountList))
	mux.Handle("POST /kitchen/count", signedIn(kit.Count))
	mux.Handle("GET /kitchen/portions", signedIn(kit.ShowPortions))
	mux.Handle("GET /kitchen/portions/sheet", signedIn(kit.ShowPortionsSheet))
	mux.Handle("POST /kitchen/portions", signedIn(kit.AddPortions))
	mux.Handle("GET /kitchen/portions/movements", signedIn(kit.ShowLotMovements))
	mux.Handle("GET /kitchen/portions/movements/sheet", signedIn(kit.ShowLotMovementsSheet))
	mux.Handle("GET /kitchen/portions/count", signedIn(kit.ShowPortionCount))
	mux.Handle("GET /kitchen/portions/count/sheet", signedIn(kit.ShowPortionCountSheet))
	mux.Handle("POST /kitchen/portions/count", signedIn(plan.CountPortions))
	mux.Handle("GET /kitchen/portions/move", signedIn(kit.ShowPortionMove))
	mux.Handle("GET /kitchen/portions/move/sheet", signedIn(kit.ShowPortionMoveSheet))
	mux.Handle("POST /kitchen/portions/move", signedIn(plan.MovePortions))
	mux.Handle("GET /kitchen/portions/discard", signedIn(plan.ShowDiscardForm))
	mux.Handle("GET /kitchen/portions/discard/sheet", signedIn(plan.ShowDiscardFormSheet))
	mux.Handle("POST /kitchen/portions/discard", signedIn(plan.LogDiscard))
	mux.Handle("GET /kitchen/discards/{id}", signedIn(plan.ShowDiscard))
	mux.Handle("GET /kitchen/discards/{id}/sheet", signedIn(plan.ShowDiscardSheet))
	mux.Handle("POST /kitchen/discards/{id}/remove", signedIn(plan.RemoveDiscard))
	mux.Handle("GET /kitchen/move", signedIn(kit.ShowMove))
	mux.Handle("GET /kitchen/move/sheet", signedIn(kit.ShowMoveSheet))
	mux.Handle("POST /kitchen/move", signedIn(kit.Move))
	mux.Handle("GET /ingredients", signedIn(ings.Show))
	mux.Handle("GET /ingredients/new", signedIn(ings.ShowNew))
	mux.Handle("GET /ingredients/sheet", signedIn(ings.ShowSheet))
	mux.Handle("GET /ingredients/list", signedIn(ings.ShowList))
	mux.Handle("GET /ingredients/suggestion", signedIn(ings.ShowSuggestion))
	mux.Handle("POST /ingredients", signedIn(ings.Add))
	mux.Handle("GET /ingredients/{id}", signedIn(ings.ShowIngredient))
	mux.Handle("GET /ingredients/{id}/sheet", signedIn(ings.ShowIngredientSheet))
	mux.Handle("POST /ingredients/{id}", signedIn(ings.Edit))
	mux.Handle("GET /ingredients/{id}/delete", signedIn(ings.ShowDelete))
	mux.Handle("GET /ingredients/{id}/delete/sheet", signedIn(ings.ShowDeleteSheet))
	mux.Handle("POST /ingredients/{id}/delete", signedIn(ings.Delete))
	return through(mux,
		unindexed,
		withoutClientAddress,
		inSpan(a.spans),
		spanDescribed,
		web.Faro(a.faroURL),
		web.InBrowserLanguage,
		web.NoticeShownOnce,
		errorPages(a.clock, a.log, whoAsks),
		spanNamed,
		recovered(a.log),
	)
}

type middleware = func(http.Handler) http.Handler

// through serves `h` behind `layers`, in the order a request meets them.
func through(h http.Handler, layers ...middleware) http.Handler {
	for _, layer := range slices.Backward(layers) {
		h = layer(h)
	}
	return h
}

func inSpan(spans trace.TracerProvider) middleware {
	return otelhttp.NewMiddleware("request",
		otelhttp.WithTracerProvider(spans),
		otelhttp.WithPropagators(propagation.NewCompositeTextMapPropagator()),
		otelhttp.WithFilter(traced))
}

// unindexed keeps search engines off every response but the static files, which
// previewers of a shared link fetch its picture from.
func unindexed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		next.ServeHTTP(w, r)
	})
}

// withoutClientAddress takes the client's address off the request, as otelhttp would
// record it.
func withoutClientAddress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.RemoteAddr = ""
		r.Header.Del("X-Forwarded-For")
		next.ServeHTTP(w, r)
	})
}

// withReferringHost puts the referring site's host on the span of a visit to the landing
// page: a request with no session, not from htmx, as Today's refresh is, and not from a
// page of this site, as a Language switch is.
func withReferringHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(auth.AccessCookie); err != nil && !httpx.IsHTMX(r) {
			if from := referringHost(r); from != "" {
				trace.SpanFromContext(r.Context()).SetAttributes(telemetry.ReferringHost.String(from))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// landingWithNoSession leaves an expired session, its cookie still there, and Today's
// refreshes to `next`, which sends them to sign-in. An htmx visit is told to load the
// page whole: a swap would keep the Faro of the page before.
func (a *App) landingWithNoSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(auth.AccessCookie); err == nil || !httpx.OpensPage(r) {
			next.ServeHTTP(w, r)
			return
		}
		if httpx.IsHTMX(r) {
			w.Header().Set("HX-Redirect", "/")
			return
		}
		// The one page search engines may index.
		w.Header().Del("X-Robots-Tag")
		httpx.Render(w, r.WithContext(web.WithoutFaro(r.Context())), a.log, http.StatusOK, landing.Page())
	})
}

// referringHost is "direct" when the browser names no site, or another of Dandori's own,
// and empty from a page of this one, which makes no new visit.
func referringHost(r *http.Request) string {
	from, err := url.Parse(r.Referer())
	if err != nil || from.Host == "" || strings.HasSuffix(from.Host, "."+r.Host) {
		return "direct"
	}
	if from.Host == r.Host {
		return ""
	}
	return from.Hostname()
}

// traced leaves out the health check, which asks every ten seconds, and the assets every
// page loads.
func traced(r *http.Request) bool {
	switch p := r.URL.Path; {
	case p == "/healthz", p == "/sw.js", p == "/manifest.webmanifest", strings.HasPrefix(p, "/static/"):
		return false
	}
	return true
}

// spanDescribed answers with the span's trace id in X-Trace-Id, for a report to quote.
// Until auth.SignedIn finds the User, the span says no one is signed in.
func spanDescribed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := trace.SpanFromContext(r.Context())
		if sc := span.SpanContext(); sc.IsValid() {
			w.Header().Set("X-Trace-Id", sc.TraceID().String())
		}
		span.SetAttributes(
			telemetry.HTMX.Bool(httpx.IsHTMX(r)),
			telemetry.HTMXBoosted.Bool(r.Header.Get("HX-Boosted") == "true"),
			telemetry.SignedIn.Bool(false),
		)
		if accepted := r.Header.Values("Accept-Language"); len(accepted) > 0 {
			span.SetAttributes(telemetry.AcceptLanguage.StringSlice(accepted))
		}
		next.ServeHTTP(w, r)
	})
}

// recovered answers a handler's panic as a server error: one logged line with the stack,
// the span marked, a 500 quoting the trace id. Otherwise the panic goes to the std `log`
// package and Grafana holds no trace of it. shortcut: a panic after the response began
// writing garbles it; no handler streams yet.
func recovered(log *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					trace.SpanFromContext(r.Context()).SetStatus(codes.Error, "panic")
					httpx.ServerError(w, r, log, "a handler panicked", fmt.Errorf("%v\n%s", v, debug.Stack()))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// spanNamed names the request's span after the route `mux` matched. otelhttp would, but
// it sees only the request web.InBrowserLanguage copies before `mux` routes it.
func spanNamed(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		if r.Pattern != "" {
			span := trace.SpanFromContext(r.Context())
			span.SetName(r.Pattern)
			if _, route, ok := strings.Cut(r.Pattern, " "); ok {
				span.SetAttributes(attribute.String("http.route", route))
			}
		}
	})
}

func (a *App) ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := a.pool.Ping(ctx); err != nil {
		return fmt.Errorf("database unreachable: %w", err)
	}
	return nil
}

func (a *App) privacy(w http.ResponseWriter, r *http.Request) {
	httpx.Render(w, r.WithContext(web.WithoutFaro(r.Context())), a.log, http.StatusOK, web.PrivacyPage(a.clock.Now()))
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	status, code := "ok", http.StatusOK
	if err := a.ping(r.Context()); err != nil {
		a.log.WarnContext(r.Context(), "health check", "err", err)
		status, code = "unavailable", http.StatusServiceUnavailable
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"database": status})
}
