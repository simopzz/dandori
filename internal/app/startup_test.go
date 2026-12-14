package app_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/clock"
)

// A deploy starts the new binary on the database as the last one left it: the migrations
// a PR added are applied before the app serves.
func TestStartupMigratesTheDatabaseBeforeServing(t *testing.T) {
	h := apptest.Start(t, apptest.WithUnmigratedDatabase())
	h.Invite("ada@example.com")

	// Signing up creates the User and their Profile, in the tables migrations add.
	h.SignUp(t, "ada@example.com")
	// 00001 enables pgvector: no page reads a vector yet.
	h.Exec(t, "SELECT '[1,2,3]'::vector")
}

// The first deploy of the baseline finds a database that ran the 52 migrations it
// replaced (#540): it records the baseline alone, or goose would take the next 00002 as
// applied. A database at any other version keeps its own.
func TestStartupRecordsTheBaselineAlone(t *testing.T) {
	for _, tt := range []struct {
		name          string
		lastVersion   int
		recordedCount int
	}{
		{"after the 52 migrations", 52, 1},
		{"after a migration since", 2, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := apptest.Start(t)
			h.Exec(t, "INSERT INTO goose_db_version (version_id, is_applied) SELECT v, true FROM generate_series(2, $1::int) v", tt.lastVersion)

			h.Restart(t)
			h.Restart(t)

			var recordedCount int
			h.Scan(t, &recordedCount, "SELECT count(*) FROM goose_db_version WHERE version_id > 0")
			if recordedCount != tt.recordedCount {
				t.Errorf("%d migrations recorded, want %d", recordedCount, tt.recordedCount)
			}
			h.Invite("ada@example.com")
			h.SignUp(t, "ada@example.com")
		})
	}
}

// The app does not start on a database it can't reach: Docker Compose restarts it, and a
// deploy that never comes up healthy fails.
func TestStartupFailsWhenTheDatabaseIsUnreachable(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := app.New(context.Background(), app.Config{
		DatabaseURL: "postgres://postgres:postgres@127.0.0.1:1/postgres?sslmode=disable",
		Clock:       clock.Real(time.UTC),
	}, log)
	if err == nil {
		a.Close()
		t.Fatal("app.New started on an unreachable database")
	}
}

func TestHealthReportsTheDatabase(t *testing.T) {
	h := apptest.Start(t)

	res := h.Get(t, "/healthz")
	if res.StatusCode != http.StatusOK || res.Body != `{"database":"ok"}`+"\n" {
		t.Errorf("GET /healthz = %d %q, want 200 and the database ok", res.StatusCode, res.Body)
	}
}
