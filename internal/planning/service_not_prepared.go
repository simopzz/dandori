package planning

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
)

var (
	// ErrNotPreparedYet is a Prep Session the kitchen records no Portion prepared by:
	// none of the User's, or one still to come.
	ErrNotPreparedYet = errors.New("the Prep Session isn't prepared")
	// ErrSwapAtePortion is logging not prepared a Prep Session one of whose Portions a
	// swap standing ate: that swap must change first.
	ErrSwapAtePortion = errors.New("a swap ate one of the Prep Session's Portions")
)

type PrepSessionStatus struct {
	PrepSessionID int64
	// Name is its Portions', and Slot the one it was prepared at.
	Name string
	Slot domain.Slot
	// Deviation is its not prepared standing, nil for none.
	Deviation *domain.Deviation
	// Slots are those the kitchen assumes ate one of its Portions, in the order they did,
	// each needing a Deviation of its own when it is logged not prepared.
	Slots []domain.Slot
	// SwapSlot is the Slot whose swap ate one of its Portions, zero for none.
	SwapSlot domain.Slot
	TooOld   bool
}

// RefusalToLog is ErrSlotTooOld or ErrSwapAtePortion, and nil for one logged not
// prepared already.
func (s PrepSessionStatus) RefusalToLog() error {
	switch {
	case s.Deviation != nil:
		return nil
	case s.TooOld:
		return ErrSlotTooOld
	case !s.SwapSlot.On.IsZero():
		return ErrSwapAtePortion
	}
	return nil
}

// RefusalToRemove is ErrSlotTooOld, and nil when none stands.
func (s PrepSessionStatus) RefusalToRemove() error {
	if s.Deviation != nil && s.TooOld {
		return ErrSlotTooOld
	}
	return nil
}

// kindField is the field, after its Slot's prefix, saying which Deviation a not-prepared
// sheet logs on that Slot, and the key of its problem when it says none.
const kindField = "kind"

// SlotDeviation's Kind is a Meal Out or skipped.
type SlotDeviation struct {
	Kind  domain.DeviationKind
	Typed map[string]string
}

func (s *Service) PrepSessionStatus(ctx context.Context, prepSessionID int64) (sh PrepSessionStatus, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		sh, err = loadPrepSessionStatus(ctx, tx, prepSessionID, s.clock.Now())
		return err
	})
	return sh, err
}

func loadPrepSessionStatus(ctx context.Context, q db.Querier, prepSessionID int64, now time.Time) (PrepSessionStatus, error) {
	sh := PrepSessionStatus{PrepSessionID: prepSessionID}
	movements, err := ledger.LoadMovements(ctx, q, now.Location())
	if err != nil {
		return sh, err
	}
	l := domain.NewLedger(movements)
	on, ids, ok := l.PreparedBy(prepSessionID)
	if !ok {
		return sh, ErrNotPreparedYet
	}
	sh.Slot, sh.TooOld, sh.Slots = on, on.TooOldForDeviation(now), l.SlotsEating(ids)
	portions, err := ledger.LoadPortions(ctx, q)
	if err != nil {
		return sh, err
	}
	if i := slices.IndexFunc(portions, func(p domain.Portion) bool { return p.ID == ids[0] }); i >= 0 {
		sh.Name = portions[i].Name
	}
	deviations, err := LoadDeviations(ctx, q, now.Location())
	if err != nil {
		return sh, err
	}
	sh.Deviation = domain.NotPreparedOf(deviations, prepSessionID)
	for _, d := range deviations {
		if d.SwapPortion != nil && slices.Contains(ids, d.SwapPortion.ID) {
			sh.SwapSlot = d.Slot
		}
	}
	return sh, nil
}

func canLogNotPrepared(kitchen domain.KitchenLedger, ps domain.PrepSession, now time.Time) bool {
	_, _, prepared := kitchen.PreparedBy(ps.ID)
	return prepared && !ps.Slot.TooOldForDeviation(now)
}

// LogNotPrepared logs, as one change, `posted`'s Deviation on each past Slot that ate one
// of the Prep Session's Portions, then not prepared. Planning is decided once, on the
// kitchen before the Slots' Deviations and after not prepared, which alone awaits a Plan
// Proposal. One standing already changes nothing. With a Slot's Deviation missing or
// refused, it logs nothing and is the problem with each; it is ErrNotPreparedYet,
// ErrSlotTooOld or ErrSwapAtePortion when the Prep Session can't be logged not prepared.
func (s *Service) LogNotPrepared(ctx context.Context, prepSessionID int64, posted map[domain.Slot]SlotDeviation) (ended EndedPlanning, problems map[domain.Slot]map[string]domain.Problem, err error) {
	ended, err = s.changeKitchen(ctx, func(k *kitchenChange) error {
		sh, err := loadPrepSessionStatus(ctx, k.tx, prepSessionID, k.now)
		if err != nil || sh.Deviation != nil {
			return err
		}
		if err := sh.RefusalToLog(); err != nil {
			return err
		}
		var logged []domain.Deviation
		if logged, problems = slotDeviationsOf(sh.Slots, posted); len(problems) > 0 {
			return nil
		}
		for i, slot := range sh.Slots {
			se, err := loadDeviationStatus(ctx, k.tx, slot, k.now)
			if err != nil {
				return err
			}
			if _, err := k.kitchenWithDeviationChange(ctx, deviationOnSlot{slot, se, &logged[i], nil}); err != nil {
				return err
			}
		}
		d := domain.Deviation{Kind: domain.NotPrepared, PrepSessionID: prepSessionID}
		if d.ID, err = saveDeviation(ctx, k.tx, d, k.now); err != nil {
			return err
		}
		err = k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			return w.Ledger.NotPreparedMovements(w.Portions, prepSessionID, d.ID), nil
		})
		if err != nil {
			return err
		}
		return k.notPreparedChanged(ctx, sh, d.ID, false)
	})
	if err != nil || len(problems) > 0 {
		return NothingEnded, problems, err
	}
	return ended, nil, nil
}

// slotDeviationsOf's problem for no Deviation posted, or one neither a Meal Out nor
// skipped, is on kindField.
func slotDeviationsOf(slots []domain.Slot, posted map[domain.Slot]SlotDeviation) ([]domain.Deviation, map[domain.Slot]map[string]domain.Problem) {
	problems := map[domain.Slot]map[string]domain.Problem{}
	logged := make([]domain.Deviation, len(slots))
	for i, slot := range slots {
		p := posted[slot]
		logged[i] = domain.Deviation{Slot: slot, Kind: p.Kind}
		switch p.Kind {
		case domain.Skipped:
		case domain.MealOut:
			var refused map[string]domain.Problem
			if logged[i].Nutrition.Nutrition, refused = domain.ParseMealOut(p.Typed); len(refused) > 0 {
				problems[slot] = refused
			}
		default:
			problems[slot] = map[string]domain.Problem{kindField: domain.Required}
		}
	}
	return logged, problems
}

// RemoveNotPrepared removes only the Deviation `onlyID`, unless 0. The Prep Session is
// prepared again, in Movements undoing its own, dated as they are, and the Deviations on
// its Slots stay. It is ErrNotPreparedYet, ErrChangedSince or ErrSlotTooOld,
// removing nothing.
func (s *Service) RemoveNotPrepared(ctx context.Context, prepSessionID, onlyID int64) (EndedPlanning, error) {
	return s.changeKitchen(ctx, func(k *kitchenChange) error {
		sh, err := loadPrepSessionStatus(ctx, k.tx, prepSessionID, k.now)
		switch {
		case err != nil:
			return err
		case sh.Deviation == nil, onlyID != 0 && sh.Deviation.ID != onlyID:
			return ErrChangedSince
		}
		if err := sh.RefusalToRemove(); err != nil {
			return err
		}
		if err := removeNotPrepared(ctx, k.tx, sh.Deviation.ID, k.now); err != nil {
			return err
		}
		err = k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			return w.Ledger.Undo(w.Portions, sh.Deviation.ID), nil
		})
		if err != nil {
			return err
		}
		return k.notPreparedChanged(ctx, sh, sh.Deviation.ID, true)
	})
}

func (k *kitchenChange) notPreparedChanged(ctx context.Context, sh PrepSessionStatus, deviationID int64, removed bool) error {
	movements, err := ledger.LoadMovements(ctx, k.tx, k.now.Location())
	if err != nil {
		return err
	}
	before, held := k.before.kitchen.Ledger.PortionLocationsAt(k.now), domain.NewLedger(movements).PortionLocationsAt(k.now)
	change := domain.DeviationChange{Removed: removed, PortionIDs: changedPortionIDs(before, held)}
	why := reportedChange{Kind: domain.NotPrepared, Slot: sh.Slot, Removed: removed, PortionName: sh.Name}
	return k.noSlotDeviationChanged(ctx, deviationID, change, why)
}
