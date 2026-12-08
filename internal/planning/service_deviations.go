package planning

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/profile"
)

var (
	// ErrSlotPassed is logging, changing or removing a Deviation ahead on a Slot whose
	// time has passed.
	ErrSlotPassed = errors.New("the Slot's time has passed")
	// ErrOutsideOpenCycle is logging a Deviation on a Slot of no open Cycle.
	ErrOutsideOpenCycle = errors.New("the Slot is in no open Cycle")
)

// DeviationStatus is how a Slot stands for logging a Deviation on it ahead.
type DeviationStatus struct {
	// Deviation is the one standing on the Slot, nil when none is.
	Deviation *domain.Deviation
	// ToCome is whether the Slot's time hasn't passed.
	ToCome bool
	// OpenCycleID is the id of the current or upcoming Cycle the Slot is one of, 0
	// for none.
	OpenCycleID int64
}

// RefusalToLog is why no Deviation can be logged on the Slot, or the one standing
// changed: ErrOutsideOpenCycle or ErrSlotPassed, or nil when one can.
func (s DeviationStatus) RefusalToLog() error {
	switch {
	case s.OpenCycleID == 0:
		return ErrOutsideOpenCycle
	case !s.ToCome:
		return ErrSlotPassed
	}
	return nil
}

// Opens is whether the Slot's row opens its sheet: a Deviation can be logged on it, or
// the one standing removed.
func (s DeviationStatus) Opens() bool {
	return s.RefusalToLog() == nil || s.Deviation != nil && s.ToCome
}

// deviationStatusOf is how `slot` stands at `now` with the User's `cycles`, by `times`,
// and their `deviations` standing.
func deviationStatusOf(slot domain.Slot, deviations []domain.Deviation, cycles []domain.Cycle, times domain.SlotTimesByDay, now time.Time) DeviationStatus {
	s := DeviationStatus{Deviation: domain.DeviationAt(deviations, slot), ToCome: slot.At(times).After(now)}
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
	deviations, err := loadDeviations(ctx, q, now.Location())
	if err != nil || len(cycles)+len(deviations) == 0 {
		return DeviationStatus{}, err
	}
	times, err := profile.LoadSlotTimesChange(ctx, q)
	if err != nil {
		return DeviationStatus{}, err
	}
	return deviationStatusOf(slot, deviations, cycles, times, now), nil
}

// PlanningInterrupted is what of planning a Deviation logged, changed or removed ended.
type PlanningInterrupted string

const (
	// NoneInterrupted is a Deviation that ended nothing.
	NoneInterrupted PlanningInterrupted = ""
	// ProposalReplaced is the pending Plan Proposal replaced.
	ProposalReplaced PlanningInterrupted = "proposal replaced"
	// RunCancelled is the planning Run going cancelled.
	RunCancelled PlanningInterrupted = "run cancelled"
)

// LogDeviation logs a Deviation of `kind` ahead on the signed-in User's Slot `slot`, in
// place of the one standing on it, if any: a Meal Out with its values as `typed`, by
// field. It is what that `interrupted` (changeDeviation); one the same as the one
// standing changes nothing. With a value refused, it logs nothing and is the problem with
// each. It is ErrSlotPassed or ErrOutsideOpenCycle when none can be logged on `slot`.
func (s *Service) LogDeviation(ctx context.Context, slot domain.Slot, kind domain.DeviationKind, typed map[string]string) (interrupted PlanningInterrupted, problems map[string]domain.Problem, err error) {
	e := domain.Deviation{Slot: slot, Kind: kind}
	if kind == domain.MealOut {
		e.Nutrition, problems = domain.ParseMealOut(typed)
	}
	interrupted, err = s.changingDeviation(ctx, slot, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if err := se.RefusalToLog(); err != nil || len(problems) > 0 {
			return nil, false, err
		}
		return &e, se.Deviation == nil || !se.Deviation.Same(e), nil
	})
	return interrupted, problems, err
}

// RemoveDeviation removes the Deviation standing on the signed-in User's Slot `slot`, if
// any, giving the Slot back to the Plan, and is what that interrupted (changeDeviation).
// It is ErrSlotPassed once the Slot's time has.
func (s *Service) RemoveDeviation(ctx context.Context, slot domain.Slot) (PlanningInterrupted, error) {
	return s.changingDeviation(ctx, slot, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if se.Deviation != nil && !se.ToCome {
			return nil, false, ErrSlotPassed
		}
		return nil, se.Deviation != nil, nil
	})
}

// changingDeviation changes the Deviation of the signed-in User's Slot `slot` as `change`
// says of how the Slot stands: to the one `logged`, or none when nil, unless it `changes`
// nothing. It is what that `interrupted`, whose Run it stops.
func (s *Service) changingDeviation(ctx context.Context, slot domain.Slot, change func(DeviationStatus) (logged *domain.Deviation, changes bool, err error)) (interrupted PlanningInterrupted, err error) {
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
		interrupted, stop, err = s.changeDeviation(ctx, tx, slot, se, logged, now)
		return err
	})
	if err != nil {
		return NoneInterrupted, err
	}
	stop(ctx)
	return interrupted, nil
}

// changeDeviation puts `logged`, or nothing when nil, in place of the Deviation standing
// on `slot`, if any, in `tx` at `now`, with `se` how `slot` stood. The change awaits a
// Plan Proposal of the Slot's Cycle when its Plan relied on it; one Deviation changed for
// another awaits one if that did, as both empty the Slot. On the current Cycle it ends
// what is pending or going for either Cycle, and leaves the upcoming Plan needing a new
// Plan Proposal when it changes what carries over; on the upcoming one it ends only that
// Cycle's, and between Cycles none. It is what it `interrupted`, and what stops the Run
// it cancelled: call `stop` only once `tx` has committed.
func (s *Service) changeDeviation(ctx context.Context, tx pgx.Tx, slot domain.Slot, se DeviationStatus, logged *domain.Deviation, now time.Time) (interrupted PlanningInterrupted, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	t, err := loadTimeline(ctx, tx, now)
	if err != nil {
		return interrupted, stop, err
	}
	var awaitsCycleID int64
	if logged != nil && se.Deviation != nil {
		awaitsCycleID = se.Deviation.AwaitsCycleID
	} else if t.reliesOn(slot, logged == nil, se.OpenCycleID, now) {
		awaitsCycleID = se.OpenCycleID
	}
	if err := removeDeviation(ctx, tx, slot, now); err != nil {
		return interrupted, stop, err
	}
	why := deviationCause{Slot: slot, Removed: logged == nil}
	if logged != nil {
		why.Kind, logged.AwaitsCycleID = logged.Kind, awaitsCycleID
		err = saveDeviation(ctx, tx, *logged, now)
	} else if why.Kind = se.Deviation.Kind; awaitsCycleID != 0 {
		err = markRemovalAwaits(ctx, tx, se.Deviation.ID, awaitsCycleID)
	}
	if err != nil || se.OpenCycleID == 0 {
		return interrupted, stop, err
	}

	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return interrupted, stop, err
	}
	cycleIDs := []int64{se.OpenCycleID}
	if onCurrent := current != nil && current.ID == se.OpenCycleID; onCurrent && upcoming != nil {
		cycleIDs = append(cycleIDs, upcoming.ID)
		after := t.kitchen
		if after.Deviations, err = loadDeviations(ctx, tx, now.Location()); err != nil {
			return interrupted, stop, err
		}
		if domain.CarryOverChanges(t.kitchen, after, upcoming.ID) {
			if err := markNeedsProposal(ctx, tx, upcoming.ID, now); err != nil {
				return interrupted, stop, err
			}
		}
	}
	for _, cycleID := range cycleIDs {
		ended, stopRun, err := s.interruptPlanning(ctx, tx, cycleID, endCause{Deviation: &why}, now)
		if err != nil {
			return interrupted, stop, err
		}
		if ended != NoneInterrupted { // at most one is pending or going across all Cycles
			interrupted, stop = ended, stopRun
		}
	}
	return interrupted, stop, nil
}

// reliesOn reports whether the Plan of the open Cycle `cycleID` on `t`, if it has one,
// relies at `now` on a Deviation logged on its Slot `slot`, or on the one
// there `removed`.
func (t timeline) reliesOn(slot domain.Slot, removed bool, cycleID int64, now time.Time) bool {
	i := slices.IndexFunc(t.kitchen.Cycles, func(c domain.PlannedCycle) bool { return c.Cycle.ID == cycleID })
	if i < 0 || !t.kitchen.Cycles[i].HasPlan {
		return false
	}
	plan, change := t.kitchen.Cycles[i].Plan, domain.DeviationChange{Slot: slot, Removed: removed}
	if id, ok := plan.FillingPortionID(slot, t.kitchen.PortionIDByPlannedID); ok {
		change.PortionIDs = []int64{id}
	}
	return plan.ReliesOn(change, t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now)
}

// interruptPlanning cancels the planning Run going for the Cycle `cycleID` and replaces
// its pending Plan Proposal, in `tx` at `now`, as `why` says, and is which it
// `interrupted`. Call `stop` only once `tx` has committed. The Run goes first: one
// succeeding meanwhile has then stored its Plan Proposal, to be replaced, or never will.
func (s *Service) interruptPlanning(ctx context.Context, tx pgx.Tx, cycleID int64, why endCause, now time.Time) (interrupted PlanningInterrupted, stop func(context.Context), err error) {
	runID, err := goingRunID(ctx, tx, cycleID)
	if err != nil {
		return interrupted, nil, err
	}
	if stop, err = s.cancelGoingRun(ctx, tx, cycleID, why); err != nil {
		return interrupted, nil, err
	}
	replaced, err := endPendingProposal(ctx, tx, cycleID, domain.Replaced, why, now)
	switch {
	case replaced:
		interrupted = ProposalReplaced
	case runID != 0:
		interrupted = RunCancelled
	}
	return interrupted, stop, err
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
