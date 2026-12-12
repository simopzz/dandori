package planning

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
)

// LoadDeviations reads the signed-in User's Deviations standing, in the order of their
// days, each a day in `zone`, a swap with what it ate, and those on no Slot last: each
// discard with the Portions it took, and each not prepared with its Prep Session. It
// names no User on purpose: run in db.AsUser, row-level security leaves only their rows.
func LoadDeviations(ctx context.Context, q db.Querier, zone *time.Location) ([]domain.Deviation, error) {
	return loadDeviations(ctx, q, zone, `d.removed_at IS NULL`)
}

// loadDeviations reads the signed-in User's Deviations `where` picks, with its `args`,
// as LoadDeviations.
func loadDeviations(ctx context.Context, q db.Querier, zone *time.Location, where string, args ...any) ([]domain.Deviation, error) {
	rows, _ := q.Query(ctx, `
		SELECT d.id, d.slot_on, coalesce(d.slot_kind, ''), d.kind, d.kcal, d.protein, d.carbs, d.fat, d.fibre, d.sugar, d.fibre_floor, d.sugar_floor, d.logged_ahead,
			d.logged_at, coalesce(d.awaits_cycle_id, 0), coalesce(d.swap_portion_id, 0), coalesce(d.prep_session_id, 0)
		FROM deviation d
		WHERE `+where+` ORDER BY d.slot_on, d.id`, args...)
	deviations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e domain.Deviation, err error) {
		var kcal, protein, carbs, fat, fibre, sugar pgtype.Int4
		var swapID int64
		var on *time.Time
		err = row.Scan(&e.ID, &on, &e.Slot.Kind, &e.Kind, &kcal, &protein, &carbs, &fat, &fibre, &sugar, &e.Nutrition.FibreFloor, &e.Nutrition.SugarFloor, &e.LoggedAhead,
			&e.LoggedAt, &e.AwaitsCycleID, &swapID, &e.PrepSessionID)
		amount := func(v pgtype.Int4) domain.Amount {
			if !v.Valid {
				return domain.Unknown
			}
			return domain.Known(float64(v.Int32))
		}
		if on != nil {
			e.Slot.On = inZone(*on, zone)
		}
		e.LoggedAt = e.LoggedAt.In(zone)
		e.Nutrition.Nutrition = domain.Nutrition{
			Kcal: amount(kcal), Protein: amount(protein), Carbs: amount(carbs),
			Fat: amount(fat), Fibre: amount(fibre), Sugar: amount(sugar),
		}
		if swapID != 0 {
			e.SwapPortion = &domain.Portion{ID: swapID, Nutrition: e.Nutrition.Nutrition}
		}
		return e, err
	})
	if err != nil {
		return nil, err
	}
	var discards, swapPortions []int64
	for _, d := range deviations {
		if d.Kind == domain.Discarded {
			discards = append(discards, d.ID)
		}
		if d.SwapPortion != nil {
			swapPortions = append(swapPortions, d.SwapPortion.ID)
		}
	}
	if len(discards) > 0 {
		took, err := ledger.LoadDiscardedPortionIDs(ctx, q, discards)
		if err != nil {
			return nil, err
		}
		for i, d := range deviations {
			deviations[i].DiscardedPortionIDs = took[d.ID]
		}
	}
	if len(swapPortions) > 0 {
		names, err := ledger.LoadPortionNames(ctx, q, swapPortions)
		if err != nil {
			return nil, err
		}
		for i, d := range deviations {
			if d.SwapPortion != nil {
				deviations[i].SwapPortion.Name = names[d.SwapPortion.ID]
			}
		}
	}
	if !slices.ContainsFunc(deviations, func(d domain.Deviation) bool { return d.Kind == domain.Swapped }) {
		return deviations, nil
	}
	rows, _ = q.Query(ctx, `
		SELECT i.deviation_id, coalesce(i.ingredient_id, 0), i.name, i.unit, i.quantity
		FROM deviation_stock_item i JOIN deviation d ON d.id = i.deviation_id
		WHERE `+where+` ORDER BY i.deviation_id, i.position`, args...)
	type item struct {
		deviationID int64
		domain.RecipeIngredient
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (it item, err error) {
		var quantity float64
		err = row.Scan(&it.deviationID, &it.Ingredient.ID, &it.Ingredient.Name, &it.Ingredient.Unit, &quantity)
		it.Quantity = domain.QuantityOf(quantity)
		return it, err
	})
	for _, it := range items {
		i := slices.IndexFunc(deviations, func(d domain.Deviation) bool { return d.ID == it.deviationID })
		deviations[i].SwapItems = append(deviations[i].SwapItems, it.RecipeIngredient)
	}
	return deviations, err
}

// saveDeviation saves `e`, logged at `now`, on a Slot with none standing, or a discard or
// not prepared on none, with the Stock Items a swap ate; an Unknown value is saved as
// null. It is its id. The Portion a swap ate is saved once picked (saveSwapPortion), and
// those a discard took are its Movement's.
func saveDeviation(ctx context.Context, q db.Querier, e domain.Deviation, now time.Time) (id int64, err error) {
	value := func(a domain.Amount) pgtype.Int4 { return pgtype.Int4{Int32: int32(a.Value), Valid: a.Known} }
	n := e.Nutrition
	var on, kind *string
	if e.OnSlot() {
		day, k := e.Slot.On.Format(time.DateOnly), string(e.Slot.Kind)
		on, kind = &day, &k
	}
	err = q.QueryRow(ctx, `
		INSERT INTO deviation (slot_on, slot_kind, kind, kcal, protein, carbs, fat, fibre, sugar, fibre_floor, sugar_floor, logged_at, awaits_cycle_id, logged_ahead, prep_session_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, nullif($13::bigint, 0), $14, nullif($15::bigint, 0))
		RETURNING id`,
		on, kind, e.Kind,
		value(n.Kcal), value(n.Protein), value(n.Carbs), value(n.Fat), value(n.Fibre), value(n.Sugar), n.FibreFloor, n.SugarFloor, now, e.AwaitsCycleID, e.LoggedAhead, e.PrepSessionID).Scan(&id)
	if err != nil {
		return id, err
	}
	for i, ri := range e.SwapItems {
		_, err := q.Exec(ctx, `
			INSERT INTO deviation_stock_item (deviation_id, position, ingredient_id, name, unit, quantity)
			VALUES ($1, $2, nullif($3::bigint, 0), $4, $5, $6)`,
			id, i, ri.Ingredient.ID, ri.Ingredient.Name, ri.Ingredient.Unit, ri.Quantity.Number())
		if err != nil {
			return id, err
		}
	}
	return id, nil
}

// saveSwapPortion records that the signed-in User's Deviation `deviationID`, a swap, ate
// the Portion `portionID`.
func saveSwapPortion(ctx context.Context, q db.Querier, deviationID, portionID int64) error {
	_, err := q.Exec(ctx, `UPDATE deviation SET swap_portion_id = $2 WHERE id = $1`, deviationID, portionID)
	return err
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

// loadDiscard reads the signed-in User's discard `id`, removed or not, with the Portions
// it took, and when it was removed, zero while it stands; `ok` is false when they
// have none.
func loadDiscard(ctx context.Context, q db.Querier, id int64, zone *time.Location) (d domain.Deviation, removedAt time.Time, ok bool, err error) {
	found, err := loadDeviations(ctx, q, zone, `d.id = $1 AND d.kind = $2`, id, domain.Discarded)
	if err != nil || len(found) == 0 {
		return d, removedAt, false, err
	}
	var removed *time.Time
	if err := q.QueryRow(ctx, `SELECT removed_at FROM deviation WHERE id = $1`, id).Scan(&removed); err != nil {
		return d, removedAt, false, err
	}
	if removed != nil {
		removedAt = removed.In(zone)
	}
	return found[0], removedAt, true, nil
}

// removeDiscard marks the signed-in User's discard `id` removed at `now`, if it stands,
// awaiting no Plan Proposal then, and reports whether it did.
func removeDiscard(ctx context.Context, q db.Querier, id int64, now time.Time) (bool, error) {
	tag, err := q.Exec(ctx, `
		UPDATE deviation SET removed_at = $2, awaits_cycle_id = NULL
		WHERE id = $1 AND kind = $3 AND removed_at IS NULL`, id, now, domain.Discarded)
	return tag.RowsAffected() == 1, err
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

// removeNotPrepared marks the signed-in User's Deviation `id`, not prepared, removed at
// `now`, if it stands, awaiting no Plan Proposal then.
func removeNotPrepared(ctx context.Context, q db.Querier, id int64, now time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE deviation SET removed_at = $2, awaits_cycle_id = NULL
		WHERE id = $1 AND kind = $3 AND removed_at IS NULL`, id, now, domain.NotPrepared)
	return err
}
