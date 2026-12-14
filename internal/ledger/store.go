package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// saveBroughtUpTo never moves back, and doesn't write a moment reached again.
func saveBroughtUpTo(ctx context.Context, q db.Querier, now time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO kitchen (up_to) VALUES ($1)
		ON CONFLICT (user_id) DO UPDATE SET up_to = excluded.up_to
		WHERE kitchen.up_to < excluded.up_to`,
		now)
	return err
}

// LoadBroughtUpTo is `now` when the kitchen was never brought up to now, or has been
// brought further. It has no WHERE on purpose, as loadBeat.
func LoadBroughtUpTo(ctx context.Context, q db.Querier, now time.Time) (time.Time, error) {
	var upTo time.Time
	err := q.QueryRow(ctx, `SELECT up_to FROM kitchen`).Scan(&upTo)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && upTo.After(now)) {
		return now, nil
	}
	return upTo, err
}

// saveBeat needs the row saveBroughtUpTo makes, and never moves back.
func saveBeat(ctx context.Context, q db.Querier, now time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE kitchen SET beaten_at = $1
		WHERE beaten_at IS NULL OR beaten_at < $1`,
		now)
	return err
}

// loadBeat has no WHERE on purpose: run in db.AsUser, row-level security leaves only
// their row.
func loadBeat(ctx context.Context, q db.Querier) (time.Time, bool, error) {
	var at *time.Time
	err := q.QueryRow(ctx, `SELECT beaten_at FROM kitchen`).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil || at == nil {
		return time.Time{}, false, err
	}
	return *at, true, nil
}

// lock holds the signed-in User's kitchen until `q`'s transaction ends, so what one Count
// or move read isn't changed by another before it writes. SaveBroughtUpTo made their row.
func lock(ctx context.Context, q db.Querier) error {
	_, err := q.Exec(ctx, `SELECT 1 FROM kitchen FOR UPDATE`)
	return err
}

// LoadMovements are in the order they happened, those of one moment in the order they
// were written, each Slot's day in `zone`. It has no WHERE on purpose: run in db.AsUser,
// row-level security leaves only their rows.
func LoadMovements(ctx context.Context, q db.Querier, zone *time.Location) ([]domain.Movement, error) {
	return loadMovements(ctx, q, zone, `TRUE`)
}

// LoadIngredientLedger has the time of the latest Movement of any Ingredient, and each
// Slot's day in `zone`. Its max has no WHERE on purpose, as LoadMovements.
func LoadIngredientLedger(ctx context.Context, q db.Querier, id int64, zone *time.Location) (domain.KitchenLedger, error) {
	movements, err := loadMovements(ctx, q, zone, `ingredient_id = $1`, id)
	if err != nil {
		return domain.KitchenLedger{}, err
	}
	var latest *time.Time
	if err := q.QueryRow(ctx, `SELECT max(happened_at) FROM movement`).Scan(&latest); err != nil {
		return domain.KitchenLedger{}, err
	}
	if latest == nil {
		return domain.IngredientLedger(movements, time.Time{}), nil
	}
	return domain.IngredientLedger(movements, *latest), nil
}

func loadMovements(ctx context.Context, q db.Querier, zone *time.Location, where string, args ...any) ([]domain.Movement, error) {
	rows, err := q.Query(ctx, `
		SELECT happened_at, coalesce(ingredient_id, 0), storage_location, coalesce(moved_to, ''), change,
			cause_kind, coalesce(believed, 0), coalesce(stated, 0), coalesce(note, ''),
			CASE WHEN assumed THEN coalesce(cause_ref, 0) ELSE 0 END, CASE WHEN assumed THEN 0 ELSE coalesce(cause_ref, 0) END,
			slot_on, coalesce(slot_kind, ''),
			ARRAY(SELECT portion_id FROM movement_portion WHERE movement_id = movement.id ORDER BY portion_id)
		FROM movement WHERE `+where+` ORDER BY happened_at, id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Movement, error) {
		var (
			m                         domain.Movement
			location, to, cause, kind string
			change, believed          float64
			stated                    float64
			on                        *time.Time
		)
		err := row.Scan(&m.At, &m.StockKey.IngredientID, &location, &to, &change, &cause, &believed, &stated, &m.Note, &m.PrepSessionID, &m.DeviationID, &on, &kind, &m.PortionIDs)
		m.StockKey.Location, m.To = domain.StorageLocation(location), domain.StorageLocation(to)
		m.Change, m.Cause = domain.QuantityOf(change), domain.Cause(cause)
		m.Believed, m.Stated = domain.QuantityOf(believed), domain.QuantityOf(stated)
		if on != nil {
			m.Slot = domain.Slot{On: time.Date(on.Year(), on.Month(), on.Day(), 0, 0, 0, 0, zone), Kind: domain.SlotKind(kind)}
		}
		return m, err
	})
}

func saveMovement(ctx context.Context, q db.Querier, m domain.Movement, units map[int64]domain.Unit) error {
	var unit *string
	if id := m.StockKey.IngredientID; id != 0 {
		u, ok := units[id]
		if !ok {
			return fmt.Errorf("no unit for the Movement of Ingredient %d", id)
		}
		unit = (*string)(&u)
	}
	var believed, stated *float64
	if m.Cause.StatesHeld() {
		b, s := m.Believed.Number(), m.Stated.Number()
		believed, stated = &b, &s
	}
	var slotOn, slotKind *string
	if !m.Slot.On.IsZero() {
		on, kind := m.Slot.On.Format(time.DateOnly), string(m.Slot.Kind)
		slotOn, slotKind = &on, &kind
	}
	var id int64
	err := q.QueryRow(ctx, `
		INSERT INTO movement (happened_at, ingredient_id, storage_location, moved_to, change, cause_kind, believed, stated, note,
			cause_ref, slot_on, slot_kind, assumed, unit)
		VALUES ($1, NULLIF($2::bigint, 0), $3, NULLIF($4, ''), $5, $6, $7, $8, NULLIF($9, ''), NULLIF($10::bigint, 0), $11, $12, $13, $14)
		RETURNING id`,
		m.At, m.StockKey.IngredientID, string(m.StockKey.Location), string(m.To), m.Change.Number(), string(m.Cause),
		believed, stated, m.Note, max(m.PrepSessionID, m.DeviationID), slotOn, slotKind, m.Assumed(), unit).Scan(&id)
	if err != nil || len(m.PortionIDs) == 0 {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO movement_portion (movement_id, portion_id) SELECT $1, unnest($2::bigint[])`, id, m.PortionIDs)
	return err
}

func savePortions(ctx context.Context, q db.Querier, p domain.AddedPortions) ([]int64, error) {
	n := p.Nutrition
	rows, err := q.Query(ctx, `
		INSERT INTO portion (name, kcal, protein, carbs, fat, fibre, sugar)
		SELECT $1, $2, $3, $4, $5, $6, $7 FROM generate_series(1, $8::int)
		RETURNING id`,
		p.Name, n.Kcal.Value, n.Protein.Value, n.Carbs.Value, n.Fat.Value, amountOrNull(n.Fibre), amountOrNull(n.Sugar), p.HowMany)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// savePreparedPortions is the saved ids by PlannedID.
func savePreparedPortions(ctx context.Context, q db.Querier, prepared []domain.Portion) (map[int64]int64, error) {
	ids := map[int64]int64{}
	for _, p := range prepared {
		n := p.Nutrition
		var id int64
		err := q.QueryRow(ctx, `
			INSERT INTO portion (name, kcal, protein, carbs, fat, fibre, sugar, planned_portion_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			p.Name, n.Kcal.Value, n.Protein.Value, n.Carbs.Value, n.Fat.Value, amountOrNull(n.Fibre), amountOrNull(n.Sugar), domain.PlannedID(p.ID)).Scan(&id)
		if err != nil {
			return nil, err
		}
		ids[p.ID] = id
	}
	return ids, nil
}

// LoadPortionIDByPlannedID is by the Planned Portion's own id, not its PlannedID. It has
// no WHERE on purpose, as LoadMovements.
func LoadPortionIDByPlannedID(ctx context.Context, q db.Querier) (map[int64]int64, error) {
	rows, err := q.Query(ctx, `SELECT planned_portion_id, id FROM portion WHERE planned_portion_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	made := map[int64]int64{}
	var planned, id int64
	_, err = pgx.ForEachRow(rows, []any{&planned, &id}, func() error {
		made[planned] = id
		return nil
	})
	return made, err
}

func amountOrNull(a domain.Amount) *float64 {
	if !a.Known {
		return nil
	}
	return &a.Value
}

func amount(v *float64) domain.Amount {
	if v == nil {
		return domain.Unknown
	}
	return domain.Known(*v)
}

// LoadPortions are oldest first. It has no WHERE on purpose, as LoadMovements.
func LoadPortions(ctx context.Context, q db.Querier) ([]domain.Portion, error) {
	rows, err := q.Query(ctx, `SELECT id, name, kcal, protein, carbs, fat, fibre, sugar FROM portion ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Portion, error) {
		var (
			p                    domain.Portion
			kcal, protein, carbs float64
			fat                  float64
			fibre, sugar         *float64
		)
		err := row.Scan(&p.ID, &p.Name, &kcal, &protein, &carbs, &fat, &fibre, &sugar)
		p.Nutrition = domain.Nutrition{
			Kcal: domain.Known(kcal), Protein: domain.Known(protein), Carbs: domain.Known(carbs), Fat: domain.Known(fat),
			Fibre: amount(fibre), Sugar: amount(sugar),
		}
		return p, err
	})
}

// CountPortions counts every Portion the User ever had: each one's name is a Food Term.
func CountPortions(ctx context.Context, q db.Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM portion`).Scan(&n)
	return n, err
}

// ReadHasMovements holds nothing: it is for showing, not for guarding a write.
func ReadHasMovements(ctx context.Context, q db.Querier, ingredientID int64) (bool, error) {
	var has bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM movement WHERE ingredient_id = $1)`, ingredientID).Scan(&has)
	return has, err
}

// LoadAssumedMovements are those with a Slot that happened after `since` and up to `now`,
// in the order they happened.
func LoadAssumedMovements(ctx context.Context, q db.Querier, since, now time.Time) ([]domain.Movement, error) {
	return loadAssumedMovements(ctx, q, now.Location(), `assumed AND slot_on IS NOT NULL AND happened_at > $1 AND happened_at <= $2`, since, now)
}

func loadAssumedMovements(ctx context.Context, q db.Querier, loc *time.Location, where string, args ...any) ([]domain.Movement, error) {
	rows, err := q.Query(ctx, `
		SELECT happened_at, coalesce(ingredient_id, 0), storage_location, coalesce(moved_to, ''), change, cause_kind,
			coalesce(cause_ref, 0), slot_on, slot_kind,
			ARRAY(SELECT portion_id FROM movement_portion WHERE movement_id = movement.id ORDER BY portion_id)
		FROM movement WHERE `+where+` ORDER BY happened_at, id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Movement, error) {
		var (
			m                         domain.Movement
			location, to, cause, kind string
			change                    float64
			on                        time.Time
		)
		err := row.Scan(&m.At, &m.StockKey.IngredientID, &location, &to, &change, &cause, &m.PrepSessionID, &on, &kind, &m.PortionIDs)
		m.StockKey.Location, m.To = domain.StorageLocation(location), domain.StorageLocation(to)
		m.Change, m.Cause = domain.QuantityOf(change), domain.Cause(cause)
		m.Slot = domain.Slot{On: time.Date(on.Year(), on.Month(), on.Day(), 0, 0, 0, 0, loc), Kind: domain.SlotKind(kind)}
		return m, err
	})
}

// LoadDiscardedPortionIDs is by discard, each one's in order of id.
func LoadDiscardedPortionIDs(ctx context.Context, q db.Querier, deviationIDs []int64) (map[int64][]int64, error) {
	rows, err := q.Query(ctx, `
		SELECT m.cause_ref, mp.portion_id FROM movement m JOIN movement_portion mp ON mp.movement_id = m.id
		WHERE m.cause_kind = $1 AND m.cause_ref = ANY($2) ORDER BY mp.portion_id`, domain.PortionDiscarded, deviationIDs)
	if err != nil {
		return nil, err
	}
	took := map[int64][]int64{}
	var discard, portion int64
	_, err = pgx.ForEachRow(rows, []any{&discard, &portion}, func() error {
		took[discard] = append(took[discard], portion)
		return nil
	})
	return took, err
}

func LoadPortionNames(ctx context.Context, q db.Querier, ids []int64) (map[int64]string, error) {
	rows, err := q.Query(ctx, `SELECT id, name FROM portion WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	var id int64
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		names[id] = name
		return nil
	})
	return names, err
}
