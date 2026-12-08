package planning

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

var (
	// ErrSlotTooOld is logging, changing or removing a Deviation on a Slot of more than
	// domain.DeviationDays ago.
	ErrSlotTooOld = errors.New("the Slot is too old")
	// ErrLoggedAhead is removing a Deviation logged ahead once its Slot has passed: it
	// stands as what happened, and can only be changed.
	ErrLoggedAhead = errors.New("the Deviation was logged ahead, and its Slot has passed")
	// ErrOutsideOpenCycle is logging a Deviation ahead on a Slot of no open Cycle.
	ErrOutsideOpenCycle = errors.New("the Slot is in no open Cycle")
)

// DeviationStatus is how a Slot stands for logging a Deviation on it: ahead on one of an
// open Cycle, and after the fact on any of the last domain.DeviationDays.
type DeviationStatus struct {
	// Deviation is the one standing on the Slot, nil when none is.
	Deviation *domain.Deviation
	// Passed is whether the Slot's time has passed, and TooOld whether that was more than
	// domain.DeviationDays ago.
	Passed, TooOld bool
	// OpenCycleID is the id of the current or upcoming Cycle the Slot is one of, 0
	// for none.
	OpenCycleID int64
}

// RefusalToLog is why no Deviation can be logged on the Slot, or the one standing
// changed: ErrSlotTooOld or ErrOutsideOpenCycle, or nil when one can.
func (s DeviationStatus) RefusalToLog() error {
	switch {
	case s.TooOld:
		return ErrSlotTooOld
	case !s.Passed && s.OpenCycleID == 0:
		return ErrOutsideOpenCycle
	}
	return nil
}

// RefusalToRemove is why the Deviation standing on the Slot can't be removed:
// ErrSlotTooOld or ErrLoggedAhead, or nil when it can, or none stands.
func (s DeviationStatus) RefusalToRemove() error {
	switch {
	case s.Deviation == nil:
		return nil
	case s.TooOld:
		return ErrSlotTooOld
	case s.Passed && s.Deviation.LoggedAhead:
		return ErrLoggedAhead
	}
	return nil
}

// Opens is whether the Slot's row opens its sheet: a Deviation can be logged on it, or
// the one standing removed.
func (s DeviationStatus) Opens() bool {
	return s.RefusalToLog() == nil || s.Deviation != nil && s.RefusalToRemove() == nil
}

// deviationStatusOf is how `slot` stands at `now` with the User's `cycles`, by `times`,
// and their `deviations` standing.
func deviationStatusOf(slot domain.Slot, deviations []domain.Deviation, cycles []domain.Cycle, times domain.SlotTimesByDay, now time.Time) DeviationStatus {
	s := DeviationStatus{Deviation: domain.DeviationAt(deviations, slot), Passed: !slot.At(times).After(now), TooOld: slot.TooOldForDeviation(now)}
	for i, status := range domain.CycleStatuses(cycles, now) {
		if status != domain.Closed && slices.ContainsFunc(cycles[i].Slots(times), slot.Equal) {
			s.OpenCycleID = cycles[i].ID
		}
	}
	return s
}

// DeviationStatusAt is how `slot` stands at `now` for the signed-in User.
func (s *Service) DeviationStatusAt(ctx context.Context, slot domain.Slot, now time.Time) (se DeviationStatus, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		se, err = loadDeviationStatus(ctx, tx, slot, now)
		return err
	})
	return se, err
}

// loadDeviationStatus is how `slot` stands at `now` for the signed-in User, read in `q`.
// One without a Cycle or a Deviation may have no Profile: their Slot is in no Cycle.
func loadDeviationStatus(ctx context.Context, q db.Querier, slot domain.Slot, now time.Time) (DeviationStatus, error) {
	cycles, err := loadCycles(ctx, q, now.Location())
	if err != nil {
		return DeviationStatus{}, err
	}
	deviations, err := LoadDeviations(ctx, q, now.Location())
	if err != nil || len(cycles)+len(deviations) == 0 {
		return DeviationStatus{}, err
	}
	times, err := profile.LoadSlotTimesChange(ctx, q)
	if err != nil {
		return DeviationStatus{}, err
	}
	return deviationStatusOf(slot, deviations, cycles, times, now), nil
}

// EndedPlanning is what of planning a Deviation logged, changed or removed ended.
type EndedPlanning string

const (
	// NothingEnded is a Deviation that ended nothing.
	NothingEnded EndedPlanning = ""
	// EndedProposal is the pending Plan Proposal replaced.
	EndedProposal EndedPlanning = "proposal replaced"
	// EndedRun is the planning Run going cancelled.
	EndedRun EndedPlanning = "run cancelled"
)

// LogDeviation logs a Deviation of `kind` on the signed-in User's Slot `slot`, ahead or
// after the fact, in place of the one standing on it, if any: a Meal Out with its values
// as `typed`, by field. It is what that `ended` (saveDeviationChange); one the same as
// the one standing changes nothing. With a value refused, it logs nothing and is the
// problem with each. It is ErrSlotTooOld or ErrOutsideOpenCycle when none can be logged
// on `slot`.
func (s *Service) LogDeviation(ctx context.Context, slot domain.Slot, kind domain.DeviationKind, typed map[string]string) (ended EndedPlanning, problems map[string]domain.Problem, err error) {
	e := domain.Deviation{Slot: slot, Kind: kind}
	if kind == domain.MealOut {
		e.Nutrition, problems = domain.ParseMealOut(typed)
	}
	ended, err = s.changeDeviation(ctx, slot, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if err := se.RefusalToLog(); err != nil || len(problems) > 0 {
			return nil, false, err
		}
		return &e, se.Deviation == nil || !se.Deviation.ReportsSame(e), nil
	})
	return ended, problems, err
}

// RemoveDeviation removes the Deviation standing on the signed-in User's Slot `slot`, if
// any, giving the Slot back to the Plan, and is what that ended (saveDeviationChange). It
// is ErrSlotTooOld or ErrLoggedAhead when it can't be.
func (s *Service) RemoveDeviation(ctx context.Context, slot domain.Slot) (EndedPlanning, error) {
	return s.changeDeviation(ctx, slot, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		return nil, se.Deviation != nil, se.RefusalToRemove()
	})
}

// changeDeviation changes the Deviation of the signed-in User's Slot `slot` as `change`
// says of how the Slot stands: to the one `logged`, or none when nil, unless it `changes`
// nothing. It is what that `ended`, whose Run it stops.
func (s *Service) changeDeviation(ctx context.Context, slot domain.Slot, change func(DeviationStatus) (logged *domain.Deviation, changes bool, err error)) (ended EndedPlanning, err error) {
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		// Read under the lock: the kitchen may have been brought past the Slot meanwhile.
		now := s.clock.Now()
		se, err := loadDeviationStatus(ctx, tx, slot, now)
		if err != nil {
			return err
		}
		logged, changes, err := change(se)
		if err != nil || !changes {
			return err
		}
		ended, stop, err = s.saveDeviationChange(ctx, tx, slot, se, logged, now)
		return err
	})
	if err != nil {
		return NothingEnded, err
	}
	stop(ctx)
	return ended, nil
}

// saveDeviationChange puts `logged`, or nothing when nil, in place of the Deviation
// standing on `slot`, if any, in `tx` at `now`, with `se` how `slot` stood, and corrects
// the Kitchen Ledger (correctLedger). The change awaits a Plan Proposal of the Slot's
// Cycle, the current one for a past Slot of no open Cycle, when its Plan relied on it;
// one Deviation changed for another awaits one if that did, as both empty the Slot. On
// the current Cycle it ends what is pending or going for either Cycle, and leaves the
// upcoming Plan needing a new Plan Proposal when it changes what carries over; on the
// upcoming one it ends only that Cycle's. On a past Slot of no open Cycle it does as on
// the current one, but only when it changes which Portions the kitchen holds. It is what
// it `ended`, and what stops the Run it cancelled: call `stop` only once `tx`
// has committed.
func (s *Service) saveDeviationChange(ctx context.Context, tx pgx.Tx, slot domain.Slot, se DeviationStatus, logged *domain.Deviation, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	t, err := loadTimeline(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	cycleID := se.OpenCycleID
	if cycleID == 0 && se.Passed && current != nil {
		cycleID = current.ID
	}
	if err := removeDeviation(ctx, tx, slot, now); err != nil {
		return ended, stop, err
	}
	why := deviationCause{Slot: slot, Removed: logged == nil}
	if logged != nil {
		why.Kind = logged.Kind
		// Even just after its time, a Slot the kitchen hasn't been brought up to
		// is ahead.
		logged.LoggedAhead = !se.Passed || len(t.cycles) > 0 && slot.At(t.kitchen.Times).After(t.kitchen.BroughtUpTo)
		if se.Deviation != nil {
			logged.LoggedAhead, logged.AwaitsCycleID = se.Deviation.LoggedAhead, se.Deviation.AwaitsCycleID
		}
		if logged.ID, err = saveDeviation(ctx, tx, *logged, now); err != nil {
			return ended, stop, err
		}
	} else {
		why.Kind = se.Deviation.Kind
	}
	after := t.kitchen
	if se.Passed {
		if after.Ledger, err = correctLedger(ctx, tx, slot, se.Deviation, logged, now); err != nil {
			return ended, stop, err
		}
	}
	if after.Deviations, err = LoadDeviations(ctx, tx, now.Location()); err != nil {
		return ended, stop, err
	}
	before, held := t.kitchen.Ledger.PortionLocationsAt(now), after.Ledger.PortionLocationsAt(now)
	if logged == nil || se.Deviation == nil {
		change := domain.DeviationChange{Slot: slot, Removed: logged == nil}
		if se.Passed {
			change.PortionIDs = changedPortionIDs(before, held)
		} else {
			change.PortionIDs = t.fillingPortionIDs(slot, cycleID)
		}
		if t.reliesOn(change, cycleID, now) {
			changed := cmp.Or(logged, se.Deviation)
			if err := markAwaits(ctx, tx, changed.ID, cycleID); err != nil {
				return ended, stop, err
			}
		}
	}
	if se.OpenCycleID == 0 && maps.Equal(before, held) {
		return ended, stop, nil
	}

	var ends []*domain.Cycle
	if upcoming == nil || se.OpenCycleID != upcoming.ID {
		ends = append(ends, current)
		if upcoming != nil && domain.CarryOverChanges(t.kitchen, after, upcoming.ID) {
			if err := markNeedsProposal(ctx, tx, upcoming.ID, now); err != nil {
				return ended, stop, err
			}
		}
	}
	for _, c := range append(ends, upcoming) {
		if c == nil {
			continue
		}
		endedHere, stopRun, err := s.endPlanning(ctx, tx, c.ID, endCause{Deviation: &why}, now)
		if err != nil {
			return ended, stop, err
		}
		if endedHere != NothingEnded { // at most one is pending or going across all Cycles
			ended, stop = endedHere, stopRun
		}
	}
	return ended, stop, nil
}

// correctLedger writes to the Kitchen Ledger, in `tx`, what `logged` in place of
// `standing`, each nil for none, corrects of the past Slot `slot`: the Movements undoing
// `standing`'s, then `logged`'s. It is the Kitchen Ledger after them.
func correctLedger(ctx context.Context, tx pgx.Tx, slot domain.Slot, standing, logged *domain.Deviation, now time.Time) (domain.KitchenLedger, error) {
	// The Portions are read with the kitchen held: a Count may have just added some.
	write := func(written func(domain.KitchenLedger, []domain.Portion) []domain.Movement) error {
		return ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			if err != nil {
				return nil, err
			}
			return written(l, portions), nil
		})
	}
	if standing != nil {
		err := write(func(l domain.KitchenLedger, portions []domain.Portion) []domain.Movement {
			return l.Undo(portions, standing.ID)
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	if logged != nil {
		err := write(func(l domain.KitchenLedger, portions []domain.Portion) []domain.Movement {
			return l.PutBackEaten(portions, slot, logged.ID)
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	return domain.NewLedger(movements), err
}

// changedPortionIDs are the ids of the Portions held in `before` or `after` alone, or not
// in the same Storage Location.
func changedPortionIDs(before, after map[int64]domain.StorageLocation) []int64 {
	var ids []int64
	for id, location := range before {
		if after[id] != location {
			ids = append(ids, id)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// planOf is the Plan of the open Cycle `cycleID` on `t`, `ok` false when it has none.
func (t timeline) planOf(cycleID int64) (p domain.Plan, ok bool) {
	i := slices.IndexFunc(t.kitchen.Cycles, func(c domain.PlannedCycle) bool { return c.Cycle.ID == cycleID })
	if i < 0 || !t.kitchen.Cycles[i].HasPlan {
		return p, false
	}
	return t.kitchen.Cycles[i].Plan, true
}

// fillingPortionIDs is the id of the Portion the Plan of the open Cycle `cycleID` on `t`
// puts in `slot`, none when it puts none there or it isn't prepared yet.
func (t timeline) fillingPortionIDs(slot domain.Slot, cycleID int64) []int64 {
	plan, _ := t.planOf(cycleID)
	if id, ok := plan.FillingPortionID(slot, t.kitchen.PortionIDByPlannedID); ok {
		return []int64{id}
	}
	return nil
}

// reliesOn reports whether the Plan of the open Cycle `cycleID` on `t`, if it has one,
// relies on `change` at `now`.
func (t timeline) reliesOn(change domain.DeviationChange, cycleID int64, now time.Time) bool {
	plan, ok := t.planOf(cycleID)
	return ok && plan.ReliesOn(change, t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now)
}

// endPlanning cancels the planning Run going for the Cycle `cycleID` and replaces its
// pending Plan Proposal, in `tx` at `now`, as `why` says, and is which it `ended`. Call
// `stop` only once `tx` has committed. The Run goes first: one succeeding meanwhile has
// then stored its Plan Proposal, to be replaced, or never will.
func (s *Service) endPlanning(ctx context.Context, tx pgx.Tx, cycleID int64, why endCause, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	runID, err := goingRunID(ctx, tx, cycleID)
	if err != nil {
		return ended, nil, err
	}
	if stop, err = s.cancelGoingRun(ctx, tx, cycleID, why); err != nil {
		return ended, nil, err
	}
	replaced, err := endPendingProposal(ctx, tx, cycleID, domain.Replaced, why, now)
	switch {
	case replaced:
		ended = EndedProposal
	case runID != 0:
		ended = EndedRun
	}
	return ended, stop, err
}

// mealOutStart is the values logging a Meal Out starts from, with `standing` the
// Deviation on its Slot, nil for none: that one's when it is a Meal Out, else the
// Profile's estimate.
func (s *Service) mealOutStart(ctx context.Context, standing *domain.Deviation) (domain.Nutrition, error) {
	if standing != nil && standing.Kind == domain.MealOut {
		return standing.Nutrition, nil
	}
	p, err := s.profile.Profile(ctx)
	return p.MealOutEstimate, err
}
