package main

import (
	"context"
	"log/slog"
	"net"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/recipes"
)

func serveDev(ctx context.Context, log *slog.Logger, cfg app.Config, addr string, dev *devmode.Dev) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	// The fake Supabase Auth is the app's own, under /_test/supabase.
	dev.Start(baseURL(ln.Addr()))
	cfg.Clock = dev.Clock
	cfg.Auth = dev.Auth.AuthConfig()
	cfg.Runs.LLM = dev.Route(cfg.Runs.LLM)
	a, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()
	a.Schedule(ctx)
	// The app wakes up at the manual clock's time: what it assumed up to then is recorded
	// before the first request.
	dev.Wake()
	return serveUntilDone(ctx, log, ln, dev.Handler(a.Handler()), func() error {
		dev.SeedStory(ctx, a.Handler(), a.Settle, recipes.DemoLLM{}, log)
		return nil
	})
}

func baseURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	return "http://" + net.JoinHostPort(reachable(host), port)
}
