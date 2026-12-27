package apptest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/peterldowns/pgtestdb"

	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/demo"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/internal/telemetry"
)

func newDemo(kitchens, maxDatabaseMB int, c, realClock *clock.Manual, auth *story.FakeAuth) *demo.Demo {
	return demo.New(demo.Config{Kitchens: kitchens, KitchensPerAddress: demo.DefaultKitchensPerAddress, MaxDatabaseMB: maxDatabaseMB}, c, realClock, auth, rulellm.LLM{})
}

// demoMigrator migrates a template database with Migrator, then plays the demo in it, for
// pgtestdb to copy for each test.
type demoMigrator struct {
	pgtestdb.Migrator
	kitchens int
	start    time.Time
}

// processToken keeps a template from outliving the code that played it: pgtestdb reuses
// one of the same hash, and the hash of the migrations says nothing of the story's.
var processToken = rand.Text()

func (p demoMigrator) Hash() (string, error) {
	migrations, err := p.Migrator.Hash()
	return fmt.Sprintf("%s demo %d %s", migrations, p.kitchens, processToken), err
}

func (p demoMigrator) Migrate(ctx context.Context, db *sql.DB, conf pgtestdb.Config) error {
	playedDemos.add(conf.Database)
	if err := p.Migrator.Migrate(ctx, db, conf); err != nil {
		return err
	}
	log := &logBuffer{}
	if err := p.play(ctx, conf.URL(), log); err != nil {
		return fmt.Errorf("play the demo: %w\nlogged:\n%s", err, log)
	}
	return nil
}

func (p demoMigrator) play(ctx context.Context, databaseURL string, log *logBuffer) error {
	c := clock.NewManual(p.start)
	auth, stopAuth, err := serveFakeAuth(c)
	if err != nil {
		return err
	}
	defer stopAuth()
	d := newDemo(p.kitchens, demo.DefaultMaxDatabaseMB, c, c, auth)
	a, err := app.New(ctx, app.Config{
		DatabaseURL: databaseURL, Clock: c, Auth: auth.AuthConfig(),
		Runs: runs.Config{LLM: d.Model, Backoff: time.Millisecond},
	}, telemetry.Logger(log, nil))
	if err != nil {
		return err
	}
	// No database is copied while a connection to it is open.
	defer a.Close()
	scheduled, stopBeats := context.WithCancel(ctx)
	defer stopBeats()
	a.Schedule(scheduled)
	return d.Play(ctx, demo.App{Handler: a.Handler(), Settle: a.Settle, DatabaseURL: databaseURL})
}

// playedDatabases are those this process played a demo in, for Main to drop. A process
// killed or timed out leaves its own until the test database restarts.
type playedDatabases struct {
	mu    sync.Mutex
	names []string
}

var playedDemos playedDatabases

func (p *playedDatabases) add(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.names = append(p.names, name)
}

func (p *playedDatabases) drop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.names) == 0 {
		return nil
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DANDORI_TEST_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	var errs []error
	for _, name := range p.names {
		// Postgres refuses to drop a template.
		_, unmarkErr := conn.Exec(ctx, `UPDATE pg_database SET datistemplate = false WHERE datname = $1`, name)
		_, dropErr := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize())
		errs = append(errs, unmarkErr, dropErr)
	}
	return errors.Join(errs...)
}
