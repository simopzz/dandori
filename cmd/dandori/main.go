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
// and logs go and the token they are sent with (unset, they go nowhere), DANDORI_LLM, who
// answers Runs: rules, the rule-based model (internal/agent/rulellm), or claude (unset,
// Claude if ANTHROPIC_API_KEY is set, else every Run fails for having no model),
// ANTHROPIC_API_KEY, which Runs ask Claude with, DANDORI_MODEL, the Claude model (default
// claude-opus-5-5), and DANDORI_FARO_URL, the Faro collector the pages send the browser's
// telemetry to (unset, they load no Faro).
//
// DANDORI_DEV_NOW runs the app on a manual clock at that time, with a fake Supabase Auth
// and the /_test/ routes a driver needs, instead of on the machine's time and the real
// Supabase Auth: DANDORI_DEV_USERS invites the emails it lists, each an email or an email
// and the User's id, as "ada@example.com" or "ada@example.com:<uuid>".
// DANDORI_DEV_SEED=story does so from the dev story's start instead, and plays it once
// serving (docs/agents/seed.md); with DANDORI_DEV_KEEP set, it resumes the story already
// played at DANDORI_DEV_NOW.
//
// DANDORI_DEMO_KITCHENS runs the public demo instead: it plays the story's regular User
// once per Demo Kitchen, half in each Language, then lends each to one Visitor at a time
// (internal/demo), DANDORI_DEMO_KITCHENS_PER_ADDRESS of them (default 2) at most to one
// address. It wipes its database whenever it starts, and stops, to be started again, once
// that passes DANDORI_DEMO_MAX_DATABASE_MB (default 1024). The rule-based model answers
// its Runs. It is refused beside the dev mode's settings, DANDORI_LLM=claude, Claude's
// key and Supabase's.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/simopzz/dandori/internal/agent/anthropic"
	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/auth"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/ledger"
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
		demoConfig, err := demo.ConfigFromEnv(os.Getenv)
		if err != nil {
			return err
		}
		if cfg.Runs, err = runsConfig(os.Getenv); err != nil {
			return err
		}
		dev, err := devmode.FromEnv(os.Getenv, loc, ledger.BeatEvery)
		if err != nil {
			return err
		}
		if cfg.DatabaseURL == "" {
			return errors.New("DANDORI_DATABASE_URL is not set")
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
		appLog := telemetry.Logger(os.Stderr, tel.LoggerProvider)
		switch {
		case dev != nil:
			return serveDev(ctx, appLog, cfg, addr, dev)
		case demoConfig.Kitchens > 0:
			return serveDemo(ctx, appLog, cfg, addr, demoConfig, loc)
		}
		return serveProduction(ctx, appLog, cfg, addr)
	case "healthcheck":
		return healthcheck(ctx, addr)
	default:
		return fmt.Errorf("unknown command %q (want serve or healthcheck)", cmd)
	}
}

// runsConfig is who answers Runs, as DANDORI_LLM says: no LLM when it is unset and there
// is no key for Claude.
func runsConfig(getenv func(string) string) (runs.Config, error) {
	if getenv("DANDORI_DEMO_LLM") != "" {
		return runs.Config{}, errors.New("DANDORI_DEMO_LLM is now DANDORI_LLM: unset it, and set DANDORI_LLM to rules for true, or to claude for false")
	}
	llm, key := getenv("DANDORI_LLM"), getenv("ANTHROPIC_API_KEY")
	switch {
	case llm == "rules":
		return rulesConfig(), nil
	case llm == "claude" && key == "":
		return runs.Config{}, errors.New("DANDORI_LLM=claude asks Claude with ANTHROPIC_API_KEY: set it")
	case llm == "claude", llm == "" && key != "":
		return runs.Config{LLM: anthropic.New(), Model: getenv("DANDORI_MODEL")}, nil
	case llm == "":
		return runs.Config{}, nil
	}
	return runs.Config{}, fmt.Errorf("DANDORI_LLM: %q answers no Runs; set it to rules or claude", llm)
}

func rulesConfig() runs.Config {
	return runs.Config{LLM: rulellm.LLM{Pause: rulellm.PlanningPause}, Model: "the rule-based model"}
}

func serveProduction(ctx context.Context, log *slog.Logger, cfg app.Config, addr string) error {
	for name, value := range map[string]string{
		"DANDORI_SUPABASE_URL":             cfg.Auth.SupabaseURL,
		"DANDORI_SUPABASE_PUBLISHABLE_KEY": cfg.Auth.PublishableKey,
	} {
		if value == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	a, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()
	a.Schedule(ctx)
	return serveUntilDone(ctx, log, ln, a.Handler(), nil)
}

// serveUntilDone serves `h` on `ln` until `ctx` ends. Once serving it calls `ready`, if
// given, beside the server: an error from it ends serving.
func serveUntilDone(ctx context.Context, log *slog.Logger, ln net.Listener, h http.Handler, ready func() error) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 2)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("serving", "addr", ln.Addr().String())
	if ready != nil {
		go func() {
			if err := ready(); err != nil {
				errc <- err
			}
		}()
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

// reachable turns a wildcard `host`, which a server listens on but no one dials, into the
// loopback address.
func reachable(host string) string {
	switch host {
	case "", "0.0.0.0", "::":
		return "127.0.0.1"
	}
	return host
}
