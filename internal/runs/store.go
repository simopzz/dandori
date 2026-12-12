package runs

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/db"
)

func insertRun(ctx context.Context, q db.Querier, kind Kind, asked string, startedAt time.Time) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO run (kind, asked, started_at) VALUES ($1, $2, $3) RETURNING id`,
		kind, asked, startedAt).Scan(&id)
	return id, err
}

// setStatus stores how the Run `id` ended, `stored` false when it had already.
func setStatus(ctx context.Context, q db.Querier, id int64, status Status, endedAt time.Time) (stored bool, err error) {
	tag, err := q.Exec(ctx, `UPDATE run SET status = $2, ended_at = $3 WHERE id = $1 AND status = $4`,
		id, status, endedAt, Going)
	return tag.RowsAffected() == 1, err
}

// lockRunIfGoing locks the Run `id` while it is going, `going` false once it has ended.
func lockRunIfGoing(ctx context.Context, q db.Querier, id int64) (going bool, err error) {
	err = q.QueryRow(ctx, `SELECT true FROM run WHERE id = $1 AND status = $2 FOR UPDATE`, id, Going).Scan(&going)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return going, err
}

// setCancelledBy stores `cancelledBy` as what cancelled the Run `id`.
func setCancelledBy(ctx context.Context, q db.Querier, id int64, cancelledBy json.RawMessage) error {
	_, err := q.Exec(ctx, `UPDATE run SET cause = $2 WHERE id = $1`, id, cancelledBy)
	return err
}

// failGoing fails every Run still going, whatever User's it is, at `endedAt`, ending each
// Trace with the Trace Events `failedTraceEvent` and `endedTraceEvent`.
func failGoing(ctx context.Context, q db.Querier, endedAt time.Time, failedTraceEvent, endedTraceEvent []byte) error {
	_, err := q.Exec(ctx, `
		WITH going AS (
			UPDATE run SET status = $2, ended_at = $1 WHERE status = $3 RETURNING id, user_id),
		last AS (
			SELECT g.id, g.user_id, coalesce(max(t.seq), 0) AS seq
			FROM going g LEFT JOIN trace_event t ON t.run_id = g.id GROUP BY g.id, g.user_id)
		INSERT INTO trace_event (run_id, seq, user_id, at, kind, data)
		SELECT id, seq + 1, user_id, $1, $4, $5::jsonb FROM last
		UNION ALL SELECT id, seq + 2, user_id, $1, $6, $7::jsonb FROM last`,
		endedAt, Failed, Going, agent.RunFailed, failedTraceEvent, agent.RunEnded, endedTraceEvent)
	return err
}

func insertTraceEvent(ctx context.Context, q db.Querier, runID int64, ev StoredTraceEvent) error {
	data, err := json.Marshal(ev.TraceEvent)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO trace_event (run_id, seq, at, kind, data) VALUES ($1, $2, $3, $4, $5)`,
		runID, ev.Seq, ev.At, ev.Kind, data)
	return err
}

// listRuns is the signed-in User's Runs, newest first, without their Traces, each with
// the first line of what it was asked.
func listRuns(ctx context.Context, q db.Querier) ([]Run, error) {
	rows, _ := q.Query(ctx, `
		SELECT id, kind, status, split_part(ltrim(asked, E' \t\r\n'), E'\n', 1), started_at FROM run
		ORDER BY started_at DESC, id DESC`)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r Run, err error) {
		return r, row.Scan(&r.ID, &r.Kind, &r.Status, &r.AskedText, &r.StartedAt)
	})
}

// loadStatus is the `kind` and `status` of the signed-in User's Run `id`, `found` false
// when they have no such Run.
func loadStatus(ctx context.Context, q db.Querier, id int64) (kind Kind, status Status, found bool, err error) {
	err = q.QueryRow(ctx, `SELECT kind, status FROM run WHERE id = $1`, id).Scan(&kind, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	return kind, status, err == nil, err
}

// loadRun is the signed-in User's Run `id` with its Trace.
func loadRun(ctx context.Context, q db.Querier, id int64) (run Run, found bool, err error) {
	run.ID = id
	err = q.QueryRow(ctx, `SELECT kind, status, asked, started_at, cause FROM run WHERE id = $1`, id).
		Scan(&run.Kind, &run.Status, &run.AskedText, &run.StartedAt, &run.CancelledBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return run, false, nil
	}
	if err != nil {
		return run, false, err
	}
	run.Trace, err = loadTrace(ctx, q, id, 0)
	return run, err == nil, err
}

// loadTrace is the Trace Events of the signed-in User's Run `id` with a Seq
// above `afterSeq`.
func loadTrace(ctx context.Context, q db.Querier, id int64, afterSeq int) ([]StoredTraceEvent, error) {
	rows, _ := q.Query(ctx, `SELECT seq, at, kind, data FROM trace_event WHERE run_id = $1 AND seq > $2 ORDER BY seq`, id, afterSeq)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (StoredTraceEvent, error) {
		var s StoredTraceEvent
		var data []byte
		if err := row.Scan(&s.Seq, &s.At, &s.Kind, &data); err != nil {
			return s, err
		}
		return s, json.Unmarshal(data, &s.TraceEvent)
	})
}
