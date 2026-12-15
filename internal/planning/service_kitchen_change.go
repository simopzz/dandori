package planning

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
)

// kitchenChange's `before` is the timeline before the change.
type kitchenChange struct {
	s      *Service
	tx     pgx.Tx
	now    time.Time
	before timeline
	ended  EndedPlanning
	stop   func(context.Context)
	// slotTimes is before's slotTimes at now, read at the first write that needs it.
	slotTimes map[int64]time.Time
}

// changeKitchen takes the planning lock, then the kitchen lock, in one transaction. The
// Run it cancelled stops once the transaction has committed, and not at all when `step`
// fails, which writes nothing.
func (s *Service) changeKitchen(ctx context.Context, step func(*kitchenChange) error) (EndedPlanning, error) {
	k := &kitchenChange{s: s, stop: func(context.Context) {}}
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		if err := ledger.Hold(ctx, tx); err != nil {
			return err
		}
		k.tx, k.now = tx, s.clock.Now()
		if k.before, err = loadTimeline(ctx, tx, k.now); err != nil {
			return err
		}
		return step(k)
	})
	if err != nil {
		return NothingEnded, err
	}
	k.stop(ctx)
	return k.ended, nil
}

// write's `written` reads the kitchen after the writes before it.
func (k *kitchenChange) write(ctx context.Context, written func(kitchen.LedgerWrite) ([]domain.Movement, error)) error {
	return ledger.Write(ctx, k.tx, k.before.units(), k.now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
		portions, err := ledger.LoadPortions(ctx, k.tx)
		if err != nil {
			return nil, err
		}
		if k.slotTimes == nil {
			k.slotTimes = k.before.slotTimes(k.now)
		}
		return written(kitchen.LedgerWrite{Tx: k.tx, Now: k.now, Ledger: l, Portions: portions, SlotTimes: k.slotTimes})
	})
}

// changedKitchen has the Kitchen Ledger and the Deviations as written since `k.before`.
func (k *kitchenChange) changedKitchen(ctx context.Context) (domain.KitchenNow, error) {
	a := k.before.kitchen
	movements, err := ledger.LoadMovements(ctx, k.tx, k.now.Location())
	if err != nil {
		return a, err
	}
	a.Ledger = domain.NewLedger(movements)
	a.Deviations, err = LoadDeviations(ctx, k.tx, k.now.Location())
	return a, err
}

// portionsChanged judges a Count or move as a discard of `portionIDs`
// (noSlotDeviationChanged), on no Deviation. When only what the upcoming Plan counts on
// carrying over changes, that Cycle needs a Plan Proposal, and it ends only that
// Cycle's planning.
func (k *kitchenChange) portionsChanged(ctx context.Context, portionIDs []int64, why reportedChange) error {
	current, upcoming, err := loadOpenCycles(ctx, k.tx, k.now)
	if err != nil {
		return err
	}
	after, err := k.changedKitchen(ctx)
	if err != nil {
		return err
	}
	switch change := (domain.DeviationChange{PortionIDs: portionIDs}); {
	case current != nil && k.before.reliesOn(change, current.ID, k.now):
		if err := markNeedsProposal(ctx, k.tx, current.ID, k.now); err != nil {
			return err
		}
		return k.endPlanningAfter(ctx, after, current, upcoming, false, why)
	case upcoming != nil && domain.CarryOverChanges(k.before.kitchen, after, upcoming.ID):
		if err := markNeedsProposal(ctx, k.tx, upcoming.ID, k.now); err != nil {
			return err
		}
		return k.endPlanningAfter(ctx, after, current, upcoming, true, why)
	}
	return nil
}

// On the upcoming Cycle, `onUpcoming`, endPlanningAfter ends only that Cycle's planning;
// otherwise either Cycle's, and it leaves the upcoming Plan needing a new Plan Proposal
// when the change changes what carries over.
func (k *kitchenChange) endPlanningAfter(ctx context.Context, after domain.KitchenNow, current, upcoming *domain.Cycle, onUpcoming bool, why reportedChange) error {
	var ends []*domain.Cycle
	if !onUpcoming {
		ends = append(ends, current)
		if upcoming != nil && domain.CarryOverChanges(k.before.kitchen, after, upcoming.ID) {
			if err := markNeedsProposal(ctx, k.tx, upcoming.ID, k.now); err != nil {
				return err
			}
		}
	}
	for _, c := range append(ends, upcoming) {
		if c == nil {
			continue
		}
		if err := k.endPlanning(ctx, c.ID, endCause{Reported: &why}); err != nil {
			return err
		}
	}
	return nil
}

// At most one planning Run is going or Plan Proposal pending across all Cycles. The Run
// goes first: one succeeding meanwhile has then stored its Plan Proposal, to be replaced,
// or never will.
func (k *kitchenChange) endPlanning(ctx context.Context, cycleID int64, why endCause) error {
	runID, err := goingRunID(ctx, k.tx, cycleID)
	if err != nil {
		return err
	}
	stop, err := k.s.cancelGoingRun(ctx, k.tx, cycleID, why)
	if err != nil {
		return err
	}
	replaced, err := endPendingProposal(ctx, k.tx, cycleID, domain.Replaced, why, k.now)
	switch {
	case replaced:
		k.ended, k.stop = EndedProposal, stop
	case runID != 0:
		k.ended, k.stop = EndedRun, stop
	}
	return err
}

// CountPortions saves the Count at the moment it arrives. It is nil for no such Lot.
func (s *Service) CountPortions(ctx context.Context, key domain.LotKey, stated, note string) (rec *kitchen.PortionLotWrite, ended EndedPlanning, err error) {
	ended, err = s.changeKitchen(ctx, func(k *kitchenChange) error {
		err := k.write(ctx, func(w kitchen.LedgerWrite) (_ []domain.Movement, err error) {
			rec, err = kitchen.CountPortions(ctx, w, key, stated, note)
			return rec.Movements(), err
		})
		if err != nil || len(rec.Movements()) == 0 {
			return err
		}
		why := reportedChange{Cause: domain.Counted, On: k.now, PortionName: rec.Lot.Name, Location: key.Location}
		return k.portionsChanged(ctx, rec.Movement.PortionIDs, why)
	})
	return rec, ended, err
}

// MovePortions saves the move at the moment it arrives, as CountPortions saves a Count.
func (s *Service) MovePortions(ctx context.Context, key domain.LotKey, to domain.StorageLocation, moved, note string) (rec *kitchen.PortionLotWrite, ended EndedPlanning, err error) {
	ended, err = s.changeKitchen(ctx, func(k *kitchenChange) error {
		err := k.write(ctx, func(w kitchen.LedgerWrite) (_ []domain.Movement, err error) {
			rec, err = kitchen.MovePortions(w, key, to, moved, note)
			return rec.Movements(), err
		})
		if err != nil || len(rec.Movements()) == 0 {
			return err
		}
		why := reportedChange{Cause: domain.Moved, On: k.now, PortionName: rec.Lot.Name, Location: to}
		return k.portionsChanged(ctx, rec.Movement.PortionIDs, why)
	})
	return rec, ended, err
}
