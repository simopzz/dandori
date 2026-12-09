package planning

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// LoadDeviations reads the signed-in User's Deviations standing, in the order of their
// days, each a day in `zone`. It names no User on purpose: run in db.AsUser, row-level
// security leaves only their rows.
func LoadDeviations(ctx context.Context, q db.Querier, zone *time.Location) ([]domain.Deviation, error) {
	rows, _ := q.Query(ctx, `
		SELECT id, slot_on, slot_kind, kind, kcal, protein, carbs, fat, fibre, sugar, logged_ahead, coalesce(awaits_cycle_id, 0)
		FROM deviation WHERE removed_at IS NULL ORDER BY slot_on, id`)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e domain.Deviation, err error) {
		var kcal, protein, carbs, fat, fibre, sugar pgtype.Int4
		err = row.Scan(&e.ID, &e.Slot.On, &e.Slot.Kind, &e.Kind, &kcal, &protein, &carbs, &fat, &fibre, &sugar, &e.LoggedAhead, &e.AwaitsCycleID)
		amount := func(v pgtype.Int4) domain.Amount {
			if !v.Valid {
				return domain.Unknown
			}
			return domain.Known(float64(v.Int32))
		}
		e.Slot.On = inZone(e.Slot.On, zone)
		e.Nutrition = domain.Nutrition{
			Kcal: amount(kcal), Protein: amount(protein), Carbs: amount(carbs),
			Fat: amount(fat), Fibre: amount(fibre), Sugar: amount(sugar),
		}
		return e, err
	})
}

// saveDeviation saves `e`, logged at `now`, on a Slot with none standing; an Unknown
// value is saved as null. It is its id.
func saveDeviation(ctx context.Context, q db.Querier, e domain.Deviation, now time.Time) (id int64, err error) {
	value := func(a domain.Amount) pgtype.Int4 { return pgtype.Int4{Int32: int32(a.Value), Valid: a.Known} }
	n := e.Nutrition
	err = q.QueryRow(ctx, `
		INSERT INTO deviation (slot_on, slot_kind, kind, kcal, protein, carbs, fat, fibre, sugar, logged_at, awaits_cycle_id, logged_ahead)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, nullif($11::bigint, 0), $12)
		RETURNING id`,
		e.Slot.On.Format(time.DateOnly), e.Slot.Kind, e.Kind,
		value(n.Kcal), value(n.Protein), value(n.Carbs), value(n.Fat), value(n.Fibre), value(n.Sugar), now, e.AwaitsCycleID, e.LoggedAhead).Scan(&id)
	return id, err
}

// removeDeviation marks the signed-in User's Deviation standing on the Slot `s`, if any,
// removed at `now`. Neither it nor one removed from `s` before awaits a Plan
// Proposal then.
func removeDeviation(ctx context.Context, q db.Querier, s domain.Slot, now time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE deviation SET removed_at = coalesce(removed_at, $1), awaits_cycle_id = NULL
		WHERE slot_on = $2 AND slot_kind = $3 AND (removed_at IS NULL OR awaits_cycle_id IS NOT NULL)`,
		now, s.On.Format(time.DateOnly), s.Kind)
	return err
}

// markAwaits records that the signed-in User's Deviation `deviationID`, or its removal
// once removed, awaits a Plan Proposal of the Cycle `cycleID`.
func markAwaits(ctx context.Context, q db.Querier, deviationID, cycleID int64) error {
	_, err := q.Exec(ctx, `UPDATE deviation SET awaits_cycle_id = $2 WHERE id = $1`, deviationID, cycleID)
	return err
}

// clearAwaiting records that the Deviations, and the removals of one, awaiting a Plan
// Proposal of the Cycle the signed-in User's Plan Proposal `proposalID` plans no longer
// do, but for those since its Run started. At the same time is before it: logging one
// cancels the Run going, and start refuses a Run told of the Deviations before.
func clearAwaiting(ctx context.Context, q db.Querier, proposalID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE deviation d SET awaits_cycle_id = NULL
		FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id JOIN run r ON r.id = cr.run_id
		WHERE pp.id = $1 AND d.awaits_cycle_id = cr.cycle_id AND coalesce(d.removed_at, d.logged_at) <= r.started_at`, proposalID)
	return err
}
