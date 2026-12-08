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

// LogDeviation logs a Deviation of `kind` ahead on the signed-in User's Slot `slot`, in
// place of the one standing on it, if any: a Meal Out with its values as `typed`, by
// field. With a value refused, it logs nothing and is the problem with each. It is
// ErrSlotPassed or ErrOutsideOpenCycle when none can be logged on `slot`.
func (s *Service) LogDeviation(ctx context.Context, slot domain.Slot, kind domain.DeviationKind, typed map[string]string) (problems map[string]domain.Problem, err error) {
	e := domain.Deviation{Slot: slot, Kind: kind}
	if kind == domain.MealOut {
		e.Nutrition, problems = domain.ParseMealOut(typed)
	}
	return problems, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		// Read under the lock: the kitchen may have been brought past the Slot meanwhile.
		now := s.clock.Now()
		se, err := loadDeviationStatus(ctx, tx, slot, now)
		if err != nil {
			return err
		}
		if err := se.RefusalToLog(); err != nil || len(problems) > 0 {
			return err
		}
		if err := removeDeviation(ctx, tx, slot, now); err != nil {
			return err
		}
		return saveDeviation(ctx, tx, e, now)
	})
}

// RemoveDeviation removes the Deviation standing on the signed-in User's Slot `slot`, if
// any, giving the Slot back to the Plan. It is ErrSlotPassed once the Slot's time has.
func (s *Service) RemoveDeviation(ctx context.Context, slot domain.Slot) error {
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		now := s.clock.Now() // under the lock, as LogDeviation reads it
		se, err := loadDeviationStatus(ctx, tx, slot, now)
		if err != nil || se.Deviation == nil {
			return err
		}
		if !se.ToCome {
			return ErrSlotPassed
		}
		return removeDeviation(ctx, tx, slot, now)
	})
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
