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

func newDemo(kitchens int, c, realClock *clock.Manual, auth *story.FakeAuth) *demo.Demo {
	return demo.New(demo.Config{Kitchens: kitchens, KitchensPerAddress: demo.DefaultKitchensPerAddress}, c, realClock, auth, rulellm.LLM{})
}

// playedDemo migrates a template database with Migrator, then plays the demo in it, for
// pgtestdb to copy for each test.
type playedDemo struct {
	pgtestdb.Migrator
	kitchens int
	start    time.Time
}

// thisProcess keeps a template from outliving the code that played it: pgtestdb reuses
// one of the same hash, and the hash of the migrations says nothing of the story's.
var thisProcess = rand.Text()

func (p playedDemo) Hash() (string, error) {
	migrations, err := p.Migrator.Hash()
	return fmt.Sprintf("%s demo %d %s", migrations, p.kitchens, thisProcess), err
}

func (p playedDemo) Migrate(ctx context.Context, db *sql.DB, conf pgtestdb.Config) error {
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

func (p playedDemo) play(ctx context.Context, databaseURL string, log *logBuffer) error {
	c := clock.NewManual(p.start)
	auth, stopAuth, err := serveFakeAuth(c)
	if err != nil {
		return err
	}
	defer stopAuth()
	d := newDemo(p.kitchens, c, c, auth)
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

// templates are the databases this process played a demo in, by name.
type templates struct {
	mu    sync.Mutex
	names []string
}

var playedDemos templates

func (ts *templates) add(name string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.names = append(ts.names, name)
}

func (ts *templates) drop() error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(ts.names) == 0 {
		return nil
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DANDORI_TEST_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	var errs []error
	for _, name := range ts.names {
		// Postgres refuses to drop a template.
		_, unmark := conn.Exec(ctx, `UPDATE pg_database SET datistemplate = false WHERE datname = $1`, name)
		_, drop := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize())
		errs = append(errs, unmark, drop)
	}
	return errors.Join(errs...)
}
