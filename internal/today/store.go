package today

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
)

// recordVisit is when the User visited before, zero if they never did. Run in db.AsUser,
// row-level security leaves only their row.
func recordVisit(ctx context.Context, q db.Querier, now time.Time) (previousVisit time.Time, err error) {
	err = q.QueryRow(ctx, `SELECT visited_at FROM today_visit`).Scan(&previousVisit)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return previousVisit, err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO today_visit (visited_at) VALUES ($1)
		ON CONFLICT (user_id) DO UPDATE SET visited_at = excluded.visited_at`, now)
	return previousVisit, err
}
