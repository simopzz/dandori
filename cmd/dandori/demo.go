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
	"github.com/simopzz/dandori/internal/story"
)

func serveDemo(ctx context.Context, log *slog.Logger, cfg app.Config, addr string, demoConfig demo.Config, loc *time.Location) error {
	// Ends serving as a deploy's SIGTERM does, for Compose to start the container again.
	ctx, restart := context.WithCancel(ctx)
	defer restart()
	c := clock.NewManual(story.Start(loc))
	auth, closeAuth, err := loopbackAuth(c)
	if err != nil {
		return err
	}
	defer closeAuth()
	cfg.Runs = rulesConfig()
	d := demo.New(demoConfig, c, clock.Real(loc), auth, cfg.Runs.LLM)
	cfg.Clock = d.Clock
	cfg.Auth = auth.AuthConfig()
	cfg.Runs.LLM = d.Model
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := demo.Wipe(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("wipe the demo's database: %w", err)
	}
	a, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()
	a.Schedule(ctx)
	da := demo.App{Handler: a.Handler(), Settle: a.Settle, StopRunsOf: a.StopRunsOf, Restart: restart, DatabaseURL: cfg.DatabaseURL, TracerProvider: cfg.TracerProvider}
	return serveUntilDone(ctx, log, ln, d.Handler(da, log), func() error {
		if err := d.Play(ctx, da); err != nil {
			return fmt.Errorf("the demo failed to start: %w", err)
		}
		d.Open(ctx, da, log)
		log.Info("the demo is ready")
		return nil
	})
}

// loopbackAuth serves a fake Supabase Auth on the clock `c` where only this machine
// reaches it: the demo's Visitors never do.
func loopbackAuth(c *clock.Manual) (*story.FakeAuth, func(), error) {
	f, err := story.NewFakeAuth(c)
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
