package planning

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
)

var (
	// ErrNoDiscard is also a Portion Lot to discard from that the User has no Portion of.
	ErrNoDiscard = errors.New("no such discard")
	// ErrDiscardTooOld is a discard logged more than domain.DeviationDays ago.
	ErrDiscardTooOld = errors.New("the discard is too old")
)

// Discard's RemovedAt is zero while it stands.
type Discard struct {
	Deviation domain.Deviation
	Movement  domain.Movement
	LotName   string
	RemovedAt time.Time
}

func (d Discard) PortionCount() int { return len(d.Movement.PortionIDs) }

func (d Discard) RefusalToRemove(now time.Time) error {
	switch {
	case !d.RemovedAt.IsZero():
		return ErrChangedSince
	case domain.Slot{On: d.Deviation.LoggedAt}.TooOldForDeviation(now):
		return ErrDiscardTooOld
	}
	return nil
}

// Discard finds a removed discard too.
func (s *Service) Discard(ctx context.Context, id int64) (d Discard, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		d, err = loadDiscardView(ctx, tx, id, s.clock.Now().Location())
		return err
	})
	return d, err
}

func loadDiscardView(ctx context.Context, q db.Querier, id int64, zone *time.Location) (Discard, error) {
	dev, removedAt, ok, err := loadDiscard(ctx, q, id, zone)
	if err != nil || !ok {
		return Discard{}, cmp.Or(err, ErrNoDiscard)
	}
	d := Discard{Deviation: dev, RemovedAt: removedAt}
	movements, err := ledger.LoadMovements(ctx, q, zone)
	if err != nil {
		return d, err
	}
	if i := slices.IndexFunc(movements, func(m domain.Movement) bool {
		return m.DeviationID == id && m.Cause == domain.PortionDiscarded
	}); i >= 0 {
		d.Movement = movements[i]
	}
	portions, err := ledger.LoadPortions(ctx, q)
	if len(d.Movement.PortionIDs) > 0 {
		if i := slices.IndexFunc(portions, func(p domain.Portion) bool { return p.ID == d.Movement.PortionIDs[0] }); i >= 0 {
			d.LotName = portions[i].Name
		}
	}
	return d, err
}

// LogDiscard takes Portions as a Count down does: those without a Slot first, then the
// one with the latest Slot, in one discarded Movement dated now. With how many refused,
// or more than the Lot holds, it logs nothing and is the problem with it.
func (s *Service) LogDiscard(ctx context.Context, key domain.LotKey, typed, note string) (d Discard, ended EndedPlanning, problems map[string]domain.Problem, err error) {
	many, problem := domain.ParseQuantity(domain.PortionUnit, typed)
	if problem != "" {
		return d, NothingEnded, map[string]domain.Problem{"quantity": problem}, nil
	}
	ended, err = s.changeKitchen(ctx, func(k *kitchenChange) error {
		err := k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			lot, ok := domain.LotOf(w.Portions, w.Ledger.PortionLocationsAtWrite(w.Now), key)
			if !ok {
				return nil, ErrNoDiscard
			}
			m, problem := w.Ledger.Discard(w.Now, lot, many, w.SlotTimes, 0, strings.TrimSpace(note))
			if problem != "" {
				problems = map[string]domain.Problem{"quantity": problem}
				return nil, nil
			}
			d.Deviation = domain.Deviation{Kind: domain.Discarded, LoggedAt: w.Now, DiscardedPortionIDs: m.PortionIDs}
			var err error
			if m.DeviationID, err = saveDeviation(ctx, w.Tx, d.Deviation, w.Now); err != nil {
				return nil, err
			}
			d.Deviation.ID, d.Movement, d.LotName = m.DeviationID, m, lot.Name
			return []domain.Movement{m}, nil
		})
		if err != nil || len(problems) > 0 {
			return err
		}
		return k.discardChanged(ctx, d, false)
	})
	if err != nil || len(problems) > 0 {
		return Discard{}, NothingEnded, problems, err
	}
	return d, ended, nil, nil
}

// RemoveDiscard gives the Portions back, in Movements undoing its own, dated as it is,
// where no Count of their Portion Lot since stands. It is ErrNoDiscard, or
// Discard.RefusalToRemove's, removing nothing.
func (s *Service) RemoveDiscard(ctx context.Context, id int64) (d Discard, ended EndedPlanning, err error) {
	ended, err = s.changeKitchen(ctx, func(k *kitchenChange) (err error) {
		if d, err = loadDiscardView(ctx, k.tx, id, k.now.Location()); err != nil {
			return err
		}
		if err := d.RefusalToRemove(k.now); err != nil {
			return err
		}
		if _, err := removeDiscard(ctx, k.tx, id, k.now); err != nil {
			return err
		}
		err = k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			return w.Ledger.Undo(w.Portions, id), nil
		})
		if err != nil {
			return err
		}
		return k.discardChanged(ctx, d, true)
	})
	return d, ended, err
}

func (k *kitchenChange) discardChanged(ctx context.Context, d Discard, removed bool) error {
	change := domain.DeviationChange{Removed: removed, PortionIDs: d.Movement.PortionIDs}
	why := reportedChange{Kind: domain.Discarded, Removed: removed, PortionName: d.LotName}
	return k.noSlotDeviationChanged(ctx, d.Deviation.ID, change, why)
}

// slotTimes reads the Plans with their Deviations laid over. It is none without a Cycle.
func (t timeline) slotTimes(now time.Time) map[int64]time.Time {
	times := map[int64]time.Time{}
	if len(t.cycles) == 0 {
		return times
	}
	for id, next := range t.forecast().Plan().NextSlotByPortionID(t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now) {
		times[id] = next.At(t.kitchen.Times)
	}
	return times
}
