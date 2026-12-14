// Package db connects to the Dandori Postgres database and applies its
// versioned migrations.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.opentelemetry.io/otel/trace"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations exposes the embedded migration files, e.g. to fingerprint them.
func Migrations() embed.FS { return migrations }

// Querier runs queries on the pool or within a transaction, so stores can take part in a
// transaction their caller started.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Open creates a connection pool without connecting; the first query connects. Every
// query is a span from `tp`, with its SQL but not its arguments: they hold Users' data.
func Open(ctx context.Context, url string, tp trace.TracerProvider) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithTracerProvider(tp), otelpgx.WithDisableAcquireTracer())
	return pgxpool.NewWithConfig(ctx, cfg)
}

// squash records the baseline alone on a database that ran the 52 migrations it replaced
// (#540), which would otherwise skip a new migration numbered as one of them. One at any
// other version it leaves as it is.
//
// shortcut: it can't tell the old 52 from a new one; delete it, with its test, once
// production and the dev databases have run it.
const squash = `DO $$ BEGIN
    IF to_regclass('goose_db_version') IS NOT NULL THEN
        DELETE FROM goose_db_version
        WHERE version_id > 1 AND (SELECT max(version_id) FROM goose_db_version) = 52;
    END IF;
END $$`

// Migrate applies every pending migration.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	if _, err := sqlDB.ExecContext(ctx, squash); err != nil {
		return fmt.Errorf("record the baseline: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, mustSub(migrations, "migrations"))
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// ForeignKeyViolation is Postgres's code for a row deleted while another refers to it.
const ForeignKeyViolation = "23503"

// RefusalOf is the refusal in `refusals`, by the name of the foreign key violated, that
// `err`, a commit's foreign-key violation, stands for, or nil if it stands for none.
func RefusalOf(err error, refusals map[string]error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == ForeignKeyViolation {
		return refusals[pgErr.ConstraintName]
	}
	return nil
}
