package planning

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
)

var (
	// ErrNotPreparedYet is a Prep Session the signed-in User's kitchen records no Portion
	// prepared by: none of theirs, or one still to come.
	ErrNotPreparedYet = errors.New("the Prep Session isn't prepared")
	// ErrSwapAtePortion is logging not prepared a Prep Session one of whose Portions a
	// swap standing ate: that swap must change first.
	ErrSwapAtePortion = errors.New("a swap ate one of the Prep Session's Portions")
)

// PrepSessionStatus is how a Prep Session stands for logging it not prepared: the Prep
// Session, its Deviation standing, and the past Slots logging it needs a Deviation on.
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
	// MealOut is the values each of Slots' Meal Out starts from: the Profile's estimate.
	MealOut domain.Nutrition
	// TooOld is whether its Slot was more than domain.DeviationDays ago.
	TooOld bool
}

// RefusalToLog is why `s` can't be logged not prepared: ErrSlotTooOld or
// ErrSwapAtePortion, or nil when it can, or stands already.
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

// RefusalToRemove is why `s`'s not prepared can't be removed: ErrSlotTooOld, or nil when
// it can, or none stands.
func (s PrepSessionStatus) RefusalToRemove() error {
	if s.Deviation != nil && s.TooOld {
		return ErrSlotTooOld
	}
	return nil
}

// kindField is the field, after its Slot's prefix, saying which Deviation a not-prepared
// sheet logs on that Slot, and the key of its problem when it says none.
const kindField = "kind"

// SlotDeviation is the Deviation posted for one of a not-prepared sheet's Slots: its
// kind, a Meal Out or skipped, and a Meal Out's values as typed, by field.
type SlotDeviation struct {
	Kind  domain.DeviationKind
	Typed map[string]string
}

// PrepSessionStatus is how stands, for logging it not prepared, the signed-in User's Prep
// Session `prepSessionID`, or ErrNotPreparedYet.
func (s *Service) PrepSessionStatus(ctx context.Context, prepSessionID int64) (sh PrepSessionStatus, err error) {
	if sh.MealOut, err = s.mealOutStart(ctx, nil); err != nil {
		return sh, err
	}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		estimate := sh.MealOut
		sh, err = loadPrepSessionStatus(ctx, tx, prepSessionID, s.clock.Now())
		sh.MealOut = estimate
		return err
	})
	return sh, err
}

// loadPrepSessionStatus is how stands the signed-in User's Prep Session `prepSessionID`
// at `now`, read in `q`, without its Meal Out's values, or ErrNotPreparedYet.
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

// canLogNotPrepared is whether `ps` can be logged not prepared at `now`: `kitchen`
// records it prepared, no more than domain.DeviationDays ago.
func canLogNotPrepared(kitchen domain.KitchenLedger, ps domain.PrepSession, now time.Time) bool {
	_, _, prepared := kitchen.PreparedBy(ps.ID)
	return prepared && !ps.Slot.TooOldForDeviation(now)
}

// LogNotPrepared logs the signed-in User's Prep Session `prepSessionID` not prepared,
// with a Deviation of its own on each past Slot that ate one of its Portions, as `posted`
// gives it by Slot, all in one: those first, each written as LogDeviation writes it
// (writeDeviationChange), then not prepared, which gives back the Stock Items it used up
// and takes away its Portions (domain.KitchenLedger.NotPreparedMovements). They are one
// change: planning is decided once, on the kitchen before the Slots' Deviations and after
// not prepared, which alone awaits a Plan Proposal, when a Slot still to come needs one
// of the Portions that takes away (noSlotDeviationChanged). It is what that `ended`; one
// standing already changes nothing. With a Slot's Deviation missing or its values
// refused, it logs nothing and is the problem with each, by Slot and field. It is
// ErrNotPreparedYet, ErrSlotTooOld or ErrSwapAtePortion when the Prep Session can't be
// logged not prepared.
func (s *Service) LogNotPrepared(ctx context.Context, prepSessionID int64, posted map[domain.Slot]SlotDeviation) (ended EndedPlanning, problems map[domain.Slot]map[string]domain.Problem, err error) {
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		now := s.clock.Now()
		sh, err := loadPrepSessionStatus(ctx, tx, prepSessionID, now)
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
		// Planning is decided once, on the timeline before the Slots' Deviations: they
		// are one change with not prepared.
		t, err := loadTimeline(ctx, tx, now)
		if err != nil {
			return err
		}
		before := t.kitchen.Ledger.PortionLocationsAt(now)
		for i, slot := range sh.Slots {
			se, err := loadDeviationStatus(ctx, tx, slot, now)
			if err != nil {
				return err
			}
			if _, err := writeDeviationChange(ctx, tx, t, slot, se, &logged[i], nil, now); err != nil {
				return err
			}
		}
		d := domain.Deviation{Kind: domain.NotPrepared, PrepSessionID: prepSessionID}
		if d.ID, err = saveDeviation(ctx, tx, d, now); err != nil {
			return err
		}
		err = ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			return l.NotPreparedMovements(portions, prepSessionID, d.ID), err
		})
		if err != nil {
			return err
		}
		ended, stop, err = s.notPreparedChanged(ctx, tx, t, sh, d.ID, before, false, now)
		return err
	})
	if err != nil || len(problems) > 0 {
		return NothingEnded, problems, err
	}
	stop(ctx)
	return ended, nil, nil
}

// slotDeviationsOf is the Deviation `posted` gives each of `slots`, in the same order, a
// Meal Out with its values, and why each is refused, by Slot and field: kindField for
// none posted, or one neither a Meal Out nor skipped.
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

// RemoveNotPrepared removes the not prepared standing on the signed-in User's Prep
// Session `prepSessionID`, only the Deviation `onlyID` unless 0, as Undo on the Notice
// that confirmed it does: the Prep Session is prepared again, with the same Stock Items
// and Portions, in Movements undoing its own, dated as they are, and the Deviations on
// its Slots stay. It is what that `ended` (noSlotDeviationChanged). It is
// ErrNotPreparedYet, ErrChangedSince once none stands, or `onlyID` no longer does, or
// ErrSlotTooOld, removing nothing.
func (s *Service) RemoveNotPrepared(ctx context.Context, prepSessionID, onlyID int64) (ended EndedPlanning, err error) {
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		now := s.clock.Now()
		sh, err := loadPrepSessionStatus(ctx, tx, prepSessionID, now)
		switch {
		case err != nil:
			return err
		case sh.Deviation == nil, onlyID != 0 && sh.Deviation.ID != onlyID:
			return ErrChangedSince
		}
		if err := sh.RefusalToRemove(); err != nil {
			return err
		}
		t, err := loadTimeline(ctx, tx, now)
		if err != nil {
			return err
		}
		before := t.kitchen.Ledger.PortionLocationsAt(now)
		if err := removeNotPrepared(ctx, tx, sh.Deviation.ID, now); err != nil {
			return err
		}
		err = ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			return l.Undo(portions, sh.Deviation.ID), err
		})
		if err != nil {
			return err
		}
		ended, stop, err = s.notPreparedChanged(ctx, tx, t, sh, sh.Deviation.ID, before, true, now)
		return err
	})
	if err != nil {
		return NothingEnded, err
	}
	stop(ctx)
	return ended, nil
}

// notPreparedChanged is what `sh`'s not prepared, the Deviation `deviationID`, logged in
// `tx` at `now`, or `removed`, does to planning, `t` the timeline before it and `before`
// where the kitchen held each Portion then (noSlotDeviationChanged).
func (s *Service) notPreparedChanged(ctx context.Context, tx pgx.Tx, t timeline, sh PrepSessionStatus, deviationID int64, before map[int64]domain.StorageLocation, removed bool, now time.Time) (EndedPlanning, func(context.Context), error) {
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	if err != nil {
		return NothingEnded, func(context.Context) {}, err
	}
	held := domain.NewLedger(movements).PortionLocationsAt(now)
	change := domain.DeviationChange{Removed: removed, PortionIDs: changedPortionIDs(before, held)}
	why := deviationCause{Kind: domain.NotPrepared, Slot: sh.Slot, Removed: removed, LotName: sh.Name}
	return s.noSlotDeviationChanged(ctx, tx, t, deviationID, change, why, now)
}
