// Package ledger is the Kitchen Ledger (ADR-0013, ADR-0019): the Movements of each User's
// kitchen, the kitchen lock every write of them takes, and the `kitchen` row with how far
// the kitchen is brought up to now and the beat, which `planning`'s step writes
// (ADR-0021). It sits below every feature that writes Movements, so it imports none
// of them.
package ledger

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// BeatEvery is how often the scheduler beats, on the clock.
const BeatEvery = 5 * time.Minute

// Service tells when the scheduler last beat.
type Service struct {
	pool *pgxpool.Pool
}

// New creates the Service.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Write holds the signed-in User's kitchen until `q`'s transaction ends, hands `write`
// the Kitchen Ledger as it then stands, its Slots' days in `zone`, and saves the
// Movements `write` makes of it, unless it fails. Every write of Movements goes through
// it or WriteIngredient, so none is checked against a Ledger another write has
// since changed.
func Write(ctx context.Context, q db.Querier, zone *time.Location, write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
	return writeWith(ctx, q, func() (domain.KitchenLedger, error) {
		movements, err := LoadMovements(ctx, q, zone)
		return domain.NewLedger(movements), err
	}, write)
}

// Hold holds the signed-in User's kitchen until `q`'s transaction ends, as Write does,
// for a write that reads before its first Write.
func Hold(ctx context.Context, q db.Querier) error { return lock(ctx, q) }

// WriteIngredient is Write for `write`s that read and write only the Ingredient `id`'s
// Stock Items: it hands `write` the Ledger of that Ingredient's Movements alone, with the
// latest Movement's time, and holds the kitchen the same way.
func WriteIngredient(ctx context.Context, q db.Querier, id int64, zone *time.Location, write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
	return writeWith(ctx, q, func() (domain.KitchenLedger, error) { return LoadIngredientLedger(ctx, q, id, zone) }, write)
}

// writeWith holds the kitchen, hands `write` the Ledger `load` reads, and saves what
// `write` makes of it.
func writeWith(ctx context.Context, q db.Querier, load func() (domain.KitchenLedger, error), write func(domain.KitchenLedger) ([]domain.Movement, error)) error {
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
		if err := saveMovement(ctx, q, m); err != nil {
			return err
		}
	}
	return nil
}

// CountToNothing counts each Stock Item of the signed-in User's Ingredient `ingredientID`
// holding some of it to nothing at `now`, as marking it a Staple does, in `q`'s
// transaction, and is the Movements written, in Storage Location order, each with what
// its Stock Item held. It holds the kitchen, as a Count does, so no Count or move of it
// slips in before `q`'s transaction ends.
func CountToNothing(ctx context.Context, q db.Querier, now time.Time, ingredientID int64) (counted []domain.Movement, err error) {
	err = WriteIngredient(ctx, q, ingredientID, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
		counted = l.CountToNothing(now, ingredientID)
		return counted, nil
	})
	return counted, err
}

// SavePortions saves how many Portions `p` says for the signed-in User, in `q`'s
// transaction, and is their ids, for the Movement that adds them, inside Write. It holds
// the kitchen first, as Write does, so the Portion Lots a Count or move read don't change
// under it.
func SavePortions(ctx context.Context, q db.Querier, p domain.AddedPortions) ([]int64, error) {
	if err := lock(ctx, q); err != nil {
		return nil, err
	}
	return savePortions(ctx, q, p)
}

// SaveBroughtUpTo records, in `q`'s transaction, the signed-in User's kitchen as brought
// up to `now`, and the scheduler's beat at `now` too when `beat`, for `planning`'s step
// (ADR-0021), and is how far it had been brought: `now` when it never was, so nothing
// before is recorded, or when it had been brought further. It makes their `kitchen` row
// and holds it, as Write does, until `q`'s transaction ends. Neither moves back, and a
// moment reached is not written again.
func SaveBroughtUpTo(ctx context.Context, q db.Querier, now time.Time, beat bool) (from time.Time, err error) {
	from, err = LoadBroughtUpTo(ctx, q, now)
	if err != nil {
		return from, err
	}
	if err := saveBroughtUpTo(ctx, q, now); err != nil {
		return from, err
	}
	if err := lock(ctx, q); err != nil || !beat {
		return from, err
	}
	return from, saveBeat(ctx, q, now)
}

// SavePreparedPortions saves, in `q`'s transaction, inside Write, the Portions
// `prepared`, each with its Planned Portion's PlannedID as id, that `written`, about to
// be written, lists, and lists them by their saved ids in place of those.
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

// HasMovements says whether any Movement of the signed-in User's refers to the Ingredient
// `ingredientID`, for the Ingredients, whose unit is then fixed. It holds the kitchen
// first, as a Count or move does, so none of them writes a Movement of it until `q`'s
// transaction ends.
func HasMovements(ctx context.Context, q db.Querier, ingredientID int64) (bool, error) {
	if err := lock(ctx, q); err != nil {
		return false, err
	}
	return ReadHasMovements(ctx, q, ingredientID)
}
