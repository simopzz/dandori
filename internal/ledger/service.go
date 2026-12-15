// Package ledger is the Kitchen Ledger (ADR-0013, ADR-0019): each User's Movements, the
// kitchen lock every write of them takes, and the `kitchen` row, with how far the kitchen
// is brought up to now and the beat (ADR-0021).
package ledger

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

const BeatEvery = 5 * time.Minute

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Write holds the signed-in User's kitchen until `q`'s transaction ends, hands `write`
// the Kitchen Ledger, its Slots' days in `zone`, and saves the Movements it makes, none
// if it fails. `units`, by Ingredient id, are read once `write` returns. Every write of
// Movements goes through it or WriteIngredient, so none is checked against a Ledger
// another has since changed.
func Write(ctx context.Context, q db.Querier, units map[int64]domain.Unit, zone *time.Location, write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
	return writeWith(ctx, q, units, func() (domain.KitchenLedger, error) {
		movements, err := LoadMovements(ctx, q, zone)
		return domain.NewLedger(movements), err
	}, write)
}

// Hold holds the kitchen as Write does, for a write that reads before its first Write.
func Hold(ctx context.Context, q db.Querier) error { return lock(ctx, q) }

// WriteIngredient is Write for `write`s that read and write only the Ingredient `id`'s
// Stock Items: its Ledger has that Ingredient's Movements alone.
func WriteIngredient(ctx context.Context, q db.Querier, id int64, units map[int64]domain.Unit, zone *time.Location, write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
	return writeWith(ctx, q, units, func() (domain.KitchenLedger, error) { return LoadIngredientLedger(ctx, q, id, zone) }, write)
}

func writeWith(ctx context.Context, q db.Querier, units map[int64]domain.Unit, load func() (domain.KitchenLedger, error), write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
	if err := lock(ctx, q); err != nil {
		return err
	}
	l, err := load()
	if err != nil {
		return err
	}
	written, err := write(l)
	if err != nil {
		return err
	}
	for _, m := range written {
		if err := saveMovement(ctx, q, m, units); err != nil {
			return err
		}
	}
	return nil
}

// CountToNothing is the Movements it wrote. It holds the kitchen, as a Count does, so no
// Count or move slips in before `q`'s transaction ends.
func CountToNothing(ctx context.Context, q db.Querier, now time.Time, ingredientID int64, unit domain.Unit) (counted []domain.Movement, err error) {
	err = WriteIngredient(ctx, q, ingredientID, map[int64]domain.Unit{ingredientID: unit}, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
		counted = l.CountToNothing(now, ingredientID)
		return counted, nil
	})
	return counted, err
}

// SavePortions is the ids of those it saves, for the Movement that adds them, inside
// Write. It holds the kitchen first, so the Portion Lots a Count or move read don't
// change under it.
func SavePortions(ctx context.Context, q db.Querier, p domain.AddedPortions) ([]int64, error) {
	if err := lock(ctx, q); err != nil {
		return nil, err
	}
	return savePortions(ctx, q, p)
}

// SaveBroughtUpTo records the kitchen as brought up to `now`, and the scheduler's `beat`
// (ADR-0021), and is how far it had been: `now` when it never was, or was further, so
// nothing before is recorded. It holds the kitchen until `q`'s transaction ends.
func SaveBroughtUpTo(ctx context.Context, q db.Querier, now time.Time, beat bool) (from time.Time, err error) {
	from, err = LoadBroughtUpTo(ctx, q, now)
	if err != nil {
		return from, err
	}
	if err := saveBroughtUpTo(ctx, q, now); err != nil {
		return from, err
	}
	// lock needs the `kitchen` row saveBroughtUpTo makes.
	if err := lock(ctx, q); err != nil || !beat {
		return from, err
	}
	return from, saveBeat(ctx, q, now)
}

// SavePreparedPortions saves `prepared`, named by PlannedID, inside Write, and puts their
// saved ids in place of those in `written`, which is about to be written.
func SavePreparedPortions(ctx context.Context, q db.Querier, prepared []domain.Portion, written []domain.Movement) error {
	ids, err := savePreparedPortions(ctx, q, prepared)
	if err != nil {
		return err
	}
	for _, m := range written {
		for i, id := range m.PortionIDs {
			if id < 0 {
				m.PortionIDs[i] = ids[id]
			}
		}
	}
	return nil
}

// LastBeat is when the scheduler last brought the signed-in User's kitchen up to now;
// `ok` is false until it first has.
func (s *Service) LastBeat(ctx context.Context) (at time.Time, ok bool, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		at, ok, err = loadBeat(ctx, tx)
		return err
	})
	return at, ok, err
}
