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
	"github.com/simopzz/dandori/internal/ledger"
)

var (
	// ErrNoDiscard is a discard the signed-in User has none of, or a Portion Lot to
	// discard from they have no Portion of.
	ErrNoDiscard = errors.New("no such discard")
	// ErrDiscardTooOld is removing a discard logged more than domain.DeviationDays ago.
	ErrDiscardTooOld = errors.New("the discard is too old")
)

// Discard is a discard as its sheet shows it: the Deviation, the Movement that took its
// Portions, and when it was removed, zero while it stands.
type Discard struct {
	Deviation domain.Deviation
	Movement  domain.Movement
	// LotName is the name of the Portion Lot it took from.
	LotName   string
	RemovedAt time.Time
}

// PortionCount is how many Portions `d` took.
func (d Discard) PortionCount() int { return len(d.Movement.PortionIDs) }

// RefusalToRemove is why `d` can't be removed at `now`: ErrChangedSince once removed,
// ErrDiscardTooOld once logged more than domain.DeviationDays ago, or nil when it can.
func (d Discard) RefusalToRemove(now time.Time) error {
	switch {
	case !d.RemovedAt.IsZero():
		return ErrChangedSince
	case domain.Slot{On: d.Deviation.LoggedAt}.TooOldForDeviation(now):
		return ErrDiscardTooOld
	}
	return nil
}

// Discard is the signed-in User's discard `id`, removed or not, or ErrNoDiscard.
func (s *Service) Discard(ctx context.Context, id int64) (d Discard, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		d, err = loadDiscardView(ctx, tx, id, s.clock.Now().Location())
		return err
	})
	return d, err
}

// loadDiscardView is the signed-in User's discard `id` read in `q`, its time in `zone`,
// or ErrNoDiscard.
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

// LogDiscard discards from the signed-in User's Portion Lot `key` as many Portions as
// `typed` says, with their `note`, as the kitchen holds them once held: those without a
// Slot first, then the one with the latest Slot, as a Count down takes them, in one
// discarded Movement dated now. It is the discard, and what of planning it `ended`
// (discardChanged). With how many refused, or more than the Lot holds, it logs nothing
// and is the problem with it. It is ErrNoDiscard for a Lot of no Portion of theirs.
func (s *Service) LogDiscard(ctx context.Context, key domain.LotKey, typed, note string) (d Discard, ended EndedPlanning, problems map[string]domain.Problem, err error) {
	many, problem := domain.ParseQuantity(domain.PortionUnit, typed)
	if problem != "" {
		return d, NothingEnded, map[string]domain.Problem{"quantity": problem}, nil
	}
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		now := s.clock.Now()
		t, err := loadTimeline(ctx, tx, now)
		if err != nil {
			return err
		}
		err = ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			if err != nil {
				return nil, err
			}
			lot, ok := domain.LotOf(portions, l.PortionLocationsAt(l.WriteAt(now)), key)
			if !ok {
				return nil, ErrNoDiscard
			}
			m, problem := l.Discard(now, lot, many, t.slotTimes(now), 0, strings.TrimSpace(note))
			if problem != "" {
				problems = map[string]domain.Problem{"quantity": problem}
				return nil, nil
			}
			d.Deviation = domain.Deviation{Kind: domain.Discarded, LoggedAt: now, DiscardedPortionIDs: m.PortionIDs}
			if m.DeviationID, err = saveDeviation(ctx, tx, d.Deviation, now); err != nil {
				return nil, err
			}
			d.Deviation.ID, d.Movement, d.LotName = m.DeviationID, m, lot.Name
			return []domain.Movement{m}, nil
		})
		if err != nil || len(problems) > 0 {
			return err
		}
		ended, stop, err = s.discardChanged(ctx, tx, t, d, false, now)
		return err
	})
	if err != nil || len(problems) > 0 {
		return Discard{}, NothingEnded, problems, err
	}
	stop(ctx)
	return d, ended, nil, nil
}

// RemoveDiscard removes the signed-in User's discard `id`, giving its Portions back where
// a Count of their Portion Lot since doesn't stand, in Movements undoing its own, dated
// as it is, and is the discard and what of planning that ended (discardChanged). It is
// ErrNoDiscard for none of theirs, or Discard.RefusalToRemove's, removing nothing.
func (s *Service) RemoveDiscard(ctx context.Context, id int64) (d Discard, ended EndedPlanning, err error) {
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		now := s.clock.Now()
		if d, err = loadDiscardView(ctx, tx, id, now.Location()); err != nil {
			return err
		}
		if err := d.RefusalToRemove(now); err != nil {
			return err
		}
		t, err := loadTimeline(ctx, tx, now)
		if err != nil {
			return err
		}
		if _, err := removeDiscard(ctx, tx, id, now); err != nil {
			return err
		}
		err = ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			return l.Undo(portions, id), err
		})
		if err != nil {
			return err
		}
		ended, stop, err = s.discardChanged(ctx, tx, t, d, true, now)
		return err
	})
	if err != nil {
		return d, NothingEnded, err
	}
	stop(ctx)
	return d, ended, nil
}

// discardChanged is what the discard `d`, logged in `tx` at `now`, or `removed`, does to
// planning, `t` the timeline before it (nowChanged).
func (s *Service) discardChanged(ctx context.Context, tx pgx.Tx, t timeline, d Discard, removed bool, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	change := domain.DeviationChange{Removed: removed, PortionIDs: d.Movement.PortionIDs}
	why := deviationCause{Kind: domain.Discarded, Removed: removed, LotName: d.LotName}
	return s.nowChanged(ctx, tx, t, d.Deviation.ID, change, why, now)
}

// nowChanged is what the Deviation `deviationID` on no Slot, a discard or not prepared,
// logged in `tx` at `now`, or removed, as `change` says, does to planning, `t` the
// timeline before it and `why` how it is named. Logged, it awaits a Plan Proposal of the
// current Cycle when its Plan relies on it, as it does when it takes a Portion a Slot
// still to come needs. It is a change of now, as on the current Cycle (endPlanningAfter).
func (s *Service) nowChanged(ctx context.Context, tx pgx.Tx, t timeline, deviationID int64, change domain.DeviationChange, why deviationCause, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	after := t.kitchen
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	if err != nil {
		return ended, stop, err
	}
	after.Ledger = domain.NewLedger(movements)
	if after.Deviations, err = LoadDeviations(ctx, tx, now.Location()); err != nil {
		return ended, stop, err
	}
	if current != nil && t.reliesOn(change, current.ID, now) {
		if err := markAwaits(ctx, tx, deviationID, current.ID); err != nil {
			return ended, stop, err
		}
	}
	return s.endPlanningAfter(ctx, tx, t, after, current, upcoming, false, why, now)
}

// slotTimes is when the next Slot after `now` each Portion of `t`'s Kitchen fills is, by
// its id, as its Plans have them with their Deviations laid over: none without a Cycle.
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
