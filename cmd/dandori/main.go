// Command dandori runs the Dandori app as a single binary.
//
//	dandori [serve]     migrate the database, then serve the app
//	dandori healthcheck ask the app serving on DANDORI_ADDR whether it is
//	                    healthy, for the container's health check
//
// Configuration comes from the environment: DANDORI_DATABASE_URL, DANDORI_SUPABASE_URL
// and DANDORI_SUPABASE_PUBLISHABLE_KEY (required to serve), DANDORI_ADDR (default
// 127.0.0.1:8080), DANDORI_TIMEZONE, the zone a day starts and ends in (default
// Europe/Rome), OTEL_EXPORTER_OTLP_ENDPOINT and OTEL_EXPORTER_OTLP_HEADERS, where spans
// and logs go and the token they are sent with (unset, they go nowhere),
// ANTHROPIC_API_KEY, which Runs ask Claude with (unset, every Run fails for having no
// model), DANDORI_MODEL, the Claude model (default claude-opus-5-5), and
// DANDORI_DEMO_LLM, which set to true answers every Run with recipes.DemoLLM instead,
// asking no real model and costing nothing, and DANDORI_FARO_URL, the Faro collector the
// pages send the browser's telemetry to (unset, they load no Faro).
//
// DANDORI_DEV_NOW runs the app on a manual clock at that time, with a fake Supabase Auth
// and the /_test/ routes a driver needs, instead of on the machine's time and the real
// Supabase Auth: DANDORI_DEV_USERS invites the emails it lists, each an email or an email
// and the User's id, as "ada@example.com" or "ada@example.com:<uuid>".
// DANDORI_DEV_SEED=story does so from the dev story's start instead, and plays it once
// serving (docs/agents/seed.md); with DANDORI_DEV_KEEP set, it resumes the story already
// played at DANDORI_DEV_NOW.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/auth"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/telemetry"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log, os.Args[1:]); err != nil {
		log.Error("dandori", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	addr := envOr("DANDORI_ADDR", "127.0.0.1:8080")
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		loc, err := time.LoadLocation(envOr("DANDORI_TIMEZONE", clock.DefaultZone))
		if err != nil {
			return fmt.Errorf("DANDORI_TIMEZONE: %w", err)
		}
		cfg := app.Config{
			DatabaseURL: os.Getenv("DANDORI_DATABASE_URL"),
			Clock:       clock.Real(loc),
			FaroURL:     os.Getenv("DANDORI_FARO_URL"),
			Auth: auth.Config{
				SupabaseURL:    os.Getenv("DANDORI_SUPABASE_URL"),
				PublishableKey: os.Getenv("DANDORI_SUPABASE_PUBLISHABLE_KEY"),
			},
		}
		cfg.Runs = runs.Config{LLM: scriptedLLM{}, Model: "a scripted model"}
		dev, err := devmode.FromEnv(os.Getenv, loc, ledger.BeatEvery)
		if err != nil {
			return err
		}
		required := map[string]string{"DANDORI_DATABASE_URL": cfg.DatabaseURL}
		if dev == nil {
			required["DANDORI_SUPABASE_URL"] = cfg.Auth.SupabaseURL
			required["DANDORI_SUPABASE_PUBLISHABLE_KEY"] = cfg.Auth.PublishableKey
		}
		for name, value := range required {
			if value == "" {
				return fmt.Errorf("%s is not set", name)
			}
		}
		tel, err := telemetry.Setup(ctx)
		if err != nil {
			return fmt.Errorf("telemetry: %w", err)
		}
		defer func() {
			// ctx has ended by now: what is still buffered gets a moment of its own.
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := tel.Shutdown(flushCtx); err != nil {
				log.Warn("flush telemetry", "err", err)
			}
		}()
		cfg.TracerProvider = tel.TracerProvider
		return serve(ctx, telemetry.Logger(os.Stderr, tel.LoggerProvider), cfg, addr, dev)
	case "healthcheck":
		return healthcheck(ctx, addr)
	default:
		return fmt.Errorf("unknown command %q (want serve or healthcheck)", cmd)
	}
}

func serve(ctx context.Context, log *slog.Logger, cfg app.Config, addr string, devMode *devmode.Dev) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	if devMode != nil {
		// The fake Supabase Auth is the app's own, under /_test/supabase.
		devMode.Start(baseURL(ln.Addr()))
		cfg.Clock = devMode.Clock
		cfg.Auth = devMode.Auth.AuthConfig()
		cfg.Runs.LLM = devMode.Route(cfg.Runs.LLM)
	}
	a, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()
	a.Schedule(ctx)
	if devMode != nil {
		// The app wakes up at the dev time: what it assumed up to then is recorded before
		// the first request.
		devMode.Wake()
	}
	appHandler := a.Handler()
	srv := &http.Server{
		Handler:           handler(appHandler, devMode),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("serving", "addr", ln.Addr().String())
	if devMode != nil {
		devMode.SeedStory(ctx, appHandler, a.Settle, recipes.DemoLLM{}, log)
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// healthcheck fails unless the app answers 200: serving, with its database reachable.
func healthcheck(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(reachable(host), port)+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health check answered %s", res.Status)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// handler mounts the dev routes only in dev mode: production has none.
func handler(next http.Handler, devMode *devmode.Dev) http.Handler {
	if devMode == nil {
		return next
	}
	return devMode.Handler(next)
}

func baseURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	return "http://" + net.JoinHostPort(reachable(host), port)
}

// reachable turns a wildcard `host`, which a server listens on but no one dials, into the
// loopback address.
func reachable(host string) string {
	switch host {
	case "", "0.0.0.0", "::":
		return "127.0.0.1"
	}
	return host
}

// PROTOTYPE: scriptedLLM answers a planning Run with the Plan its prompt gives, Friday's
// dinner, now a Meal Out, moved to Saturday, and a lasagne from the freezer at Thursday's
// empty lunch, so the landing page's screenshots can show it and no Run costs money.
type scriptedLLM struct{}

var (
	recipeLine  = regexp.MustCompile(`(?m)^- Recipe (\d+): (.+?), \d+ Portions`)
	portionLine = regexp.MustCompile(`(?m)^- Portion (-?\d+): (.+?), (fridge|freezer)`)
	planLine    = regexp.MustCompile(`(?m)^- (\w+) on \w{3} (\d+) Nov: (.+?) at 1×, prepared at (\w+) on \w{3} (\d+) Nov`)
)

func (scriptedLLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	// About 15 s a Run, as agreed for the demo.
	time.Sleep(5 * time.Second)
	var prompt string
	for _, b := range req.Messages[0].Content {
		prompt += b.Text + "\n"
	}
	recipe, held := map[string]int64{}, map[string]int64{}
	for _, m := range recipeLine.FindAllStringSubmatch(prompt, -1) {
		recipe[m[2]], _ = strconv.ParseInt(m[1], 10, 64)
	}
	for _, m := range portionLine.FindAllStringSubmatch(prompt, -1) {
		if _, ok := held[m[2]]; !ok {
			held[m[2]], _ = strconv.ParseInt(m[1], 10, 64)
		}
	}
	if !planLine.MatchString(prompt) {
		turns := devmode.PlanningTurns("A week around Sunday's groceries.", 1, "")
		return fakellm.New(turns[min(len(req.Messages)/2, len(turns)-1)]).Send(ctx, req)
	}
	moved, summary := "Turkey chilli", "You're out on Friday, so the chilli moves to Saturday and a lasagne from the freezer covers Thursday's lunch."
	if _, ok := recipe[moved]; !ok {
		moved, summary = "Zuppa di lenticchie rosse", "Venerdì ceni fuori: la zuppa passa a sabato e una lasagna dal freezer copre il pranzo di giovedì."
	}
	kept := []map[string]any{{"portion_id": held["Lasagne"], "on": "2026-11-26", "kind": "lunch"}}
	var sessions []map[string]any
	bySlot := map[string]map[string]any{}
	for _, m := range planLine.FindAllStringSubmatch(prompt, -1) {
		kind, day, name, preparedKind, preparedDay := m[1], m[2], m[3], m[4], m[5]
		if preparedDay < "25" {
			kept = append(kept, map[string]any{"portion_id": held[name], "on": "2026-11-" + day, "kind": kind})
			continue
		}
		if kind == "dinner" && day == "28" {
			name = moved
		}
		eaten := map[string]any{"location": "fridge", "eat_on": "2026-11-" + day, "eat_kind": kind}
		if s, ok := bySlot[preparedKind+preparedDay]; ok {
			s["portions"] = append(s["portions"].([]map[string]any), eaten)
			continue
		}
		s := map[string]any{"on": "2026-11-" + preparedDay, "kind": preparedKind, "size": 1, "recipe_id": recipe[name], "portions": []map[string]any{eaten}}
		bySlot[preparedKind+preparedDay] = s
		sessions = append(sessions, s)
	}
	for _, s := range sessions {
		if portions := s["portions"].([]map[string]any); s["kind"] == "dinner" && len(portions) == 1 {
			s["portions"] = append(portions, map[string]any{"location": "freezer"})
		}
	}
	steps := []fakellm.Step{
		fakellm.CallTool("check_plan", map[string]any{"prep_sessions": sessions, "unslotted_portions": kept}),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply(summary),
	}
	return fakellm.New(steps[min(len(req.Messages)/2, 2)]).Send(ctx, req)
}
