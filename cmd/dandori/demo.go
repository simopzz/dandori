package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

func serveDemo(ctx context.Context, log *slog.Logger, cfg app.Config, addr string, demoConfig demo.Config, loc *time.Location) error {
	c := clock.NewManual(devmode.StoryStart(loc))
	auth, closeAuth, err := loopbackAuth(c)
	if err != nil {
		return err
	}
	defer closeAuth()
	d := demo.New(demoConfig, c, clock.Real(loc), auth, devmode.Script{Reader: recipes.DemoLLM{}, Pause: devmode.ScriptPause})
	cfg.Clock = d.Clock
	cfg.Auth = auth.AuthConfig()
	cfg.Runs = runs.Config{LLM: d.Model, Model: "a demo model"}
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
	da := demo.App{Handler: a.Handler(), Settle: a.Settle, StopRunsOf: a.StopRunsOf, DatabaseURL: cfg.DatabaseURL}
	return serveUntilDone(ctx, log, ln, d.Handler(da, log), func() error {
		if err := d.Play(ctx, da, recipes.DemoLLM{}, log); err != nil {
			return fmt.Errorf("the demo failed to start: %w", err)
		}
		log.Info("the demo is ready")
		return nil
	})
}

// loopbackAuth serves a fake Supabase Auth on the clock `c` where only this machine
// reaches it: the demo's Visitors never do.
func loopbackAuth(c *clock.Manual) (*devmode.FakeAuth, func(), error) {
	f, err := devmode.NewFakeAuth(c)
	if err != nil {
		return nil, nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{Handler: f.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	f.URL = "http://" + ln.Addr().String()
	return f, func() { srv.Close() }, nil
}
