package planning

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// loadExceptions reads the signed-in User's Exceptions standing, in the order of their
// days, each a day in `zone`. It names no User on purpose: run in db.AsUser, row-level
// security leaves only their rows.
func loadExceptions(ctx context.Context, q db.Querier, zone *time.Location) ([]domain.Exception, error) {
	rows, _ := q.Query(ctx, `
		SELECT id, slot_on, slot_kind, kind, kcal, protein, carbs, fat, fibre, sugar
		FROM exception WHERE removed_at IS NULL ORDER BY slot_on, id`)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (e domain.Exception, err error) {
		var kcal, protein, carbs, fat, fibre, sugar pgtype.Int4
		err = row.Scan(&e.ID, &e.Slot.On, &e.Slot.Kind, &e.Kind, &kcal, &protein, &carbs, &fat, &fibre, &sugar)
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

// saveException saves `e`, logged at `now`, on a Slot with none standing; an Unknown
// value is saved as null.
func saveException(ctx context.Context, q db.Querier, e domain.Exception, now time.Time) error {
	value := func(a domain.Amount) pgtype.Int4 { return pgtype.Int4{Int32: int32(a.Value), Valid: a.Known} }
	n := e.Nutrition
	_, err := q.Exec(ctx, `
		INSERT INTO exception (slot_on, slot_kind, kind, kcal, protein, carbs, fat, fibre, sugar, logged_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.Slot.On.Format(time.DateOnly), e.Slot.Kind, e.Kind,
		value(n.Kcal), value(n.Protein), value(n.Carbs), value(n.Fat), value(n.Fibre), value(n.Sugar), now)
	return err
}

// removeException marks the signed-in User's Exception standing on the Slot `s`, if any,
// removed at `now`.
func removeException(ctx context.Context, q db.Querier, s domain.Slot, now time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE exception SET removed_at = $1 WHERE slot_on = $2 AND slot_kind = $3 AND removed_at IS NULL`,
		now, s.On.Format(time.DateOnly), s.Kind)
	return err
}
