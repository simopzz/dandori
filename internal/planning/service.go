// Package planning is planning the User's meals: opening a Cycle with its Delivery,
// dropping the upcoming one, and planning it into a pending Plan Proposal after the
// Kitchen Check.
package planning

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/runs"
)

var (
	ErrUpcoming  = errors.New("a Cycle is already upcoming")
	ErrNoTargets = errors.New("the Targets aren't set")
	ErrNoCycle   = errors.New("no such upcoming Cycle")
	ErrOrdered   = errors.New("the Delivery is marked ordered")
)

type Service struct {
	pool        *pgxpool.Pool
	runs        *runs.Engine
	profile     *profile.Service
	ingredients *ingredients.Service
	clock       clock.Clock
	// checks is how many times a planning Run may call check_plan.
	checks int
}

func New(pool *pgxpool.Pool, c clock.Clock, engine *runs.Engine, prof *profile.Service, ings *ingredients.Service, checks int) *Service {
	return &Service{pool: pool, clock: c, runs: engine, profile: prof, ingredients: ings, checks: cmp.Or(checks, DefaultChecks)}
}

// OpenCycles' `current` and `upcoming` are nil when the User has none.
func (s *Service) OpenCycles(ctx context.Context, now time.Time) (current, upcoming *domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		current, upcoming, err = loadOpenCycles(ctx, tx, now)
		return err
	})
	return current, upcoming, err
}

type PlanningStatus string

const (
	Unplanned         PlanningStatus = "unplanned"
	BeingPlanned      PlanningStatus = "being planned"
	ProposalWaiting   PlanningStatus = "proposal waiting"
	PlanningFailed    PlanningStatus = "failed"
	PlanNeedsProposal PlanningStatus = "needs proposal"
	ChangesAwaiting   PlanningStatus = "changes awaiting"
	Planned           PlanningStatus = "planned"
)

func planningStatus(pending, going, planned, failed, needsProposal, changesAwait bool) PlanningStatus {
	switch {
	case pending:
		return ProposalWaiting
	case going:
		return BeingPlanned
	case planned && changesAwait:
		return ChangesAwaiting
	case planned && needsProposal:
		return PlanNeedsProposal
	case planned:
		return Planned
	case failed:
		return PlanningFailed
	}
	return Unplanned
}

func (p CyclePlanning) PlanningStatus() PlanningStatus {
	return planningStatus(p.PendingProposal != nil, p.GoingRunID != 0, p.Plan != nil, p.FailedRun != nil, p.NeedsProposal, p.AwaitingChanges > 0)
}

// RefusalToOpen is ErrNoTargets or ErrUpcoming, or nil when the User can open a Cycle.
func (s *Service) RefusalToOpen(ctx context.Context, now time.Time) error {
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return refusalToOpen(ctx, tx, now) })
}

func refusalToOpen(ctx context.Context, tx pgx.Tx, now time.Time) error {
	targets, err := profile.LoadTargets(ctx, tx)
	if err != nil {
		return err
	}
	if !targets.Saved() {
		return ErrNoTargets
	}
	_, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return err
	}
	if upcoming != nil {
		return ErrUpcoming
	}
	return nil
}

// Open opens nothing while a field is refused: `problems` has each then, unless the Cycle
// can't be opened at all, which is ErrNoTargets or ErrUpcoming.
func (s *Service) Open(ctx context.Context, l domain.Language, typed map[string]string, now time.Time) (cycleID int64, problems map[string]domain.Problem, err error) {
	c, problems := domain.ParseCycle(l, typed, now)
	return cycleID, problems, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		// Locked, so two Cycles opened at once can't both find none upcoming.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		if err := refusalToOpen(ctx, tx, now); err != nil || len(problems) > 0 {
			return err
		}
		cycleID, err = saveCycle(ctx, tx, c)
		return err
	})
}

// Drop deletes the Cycle's Plan Proposals too, and cancels its planning Run going. It is
// ErrNoCycle unless `cycleID` is upcoming, and ErrOrdered once its Delivery is
// marked ordered.
func (s *Service) Drop(ctx context.Context, cycleID int64, now time.Time) error {
	var stop func(context.Context)
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		// The planning lock, taken first, makes a planning Run still starting seen,
		// and ended.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		c, err := findUpcoming(ctx, tx, cycleID, now)
		if err != nil {
			return err
		}
		if c.Delivery.State == domain.Ordered {
			return ErrOrdered
		}
		if stop, err = s.cancelGoingRun(ctx, tx, cycleID, endCause{Dropped: true}); err != nil {
			return err
		}
		return deleteCycle(ctx, tx, cycleID)
	})
	if err != nil {
		return err
	}
	stop(ctx)
	return nil
}

// FindOpen is ErrNoCycle unless `id` is upcoming or current at `now`.
func (s *Service) FindOpen(ctx context.Context, id int64, now time.Time) (c domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		c, err = findOpen(ctx, tx, id, now)
		return err
	})
	return c, err
}

func findOpen(ctx context.Context, tx pgx.Tx, id int64, now time.Time) (domain.Cycle, error) {
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	for _, open := range []*domain.Cycle{current, upcoming} {
		if open != nil && open.ID == id {
			return *open, err
		}
	}
	return domain.Cycle{}, cmp.Or(err, ErrNoCycle)
}

// FindUpcoming is ErrNoCycle unless `id` is upcoming at `now`.
func (s *Service) FindUpcoming(ctx context.Context, id int64, now time.Time) (c domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		c, err = findUpcoming(ctx, tx, id, now)
		return err
	})
	return c, err
}

func findUpcoming(ctx context.Context, tx pgx.Tx, id int64, now time.Time) (domain.Cycle, error) {
	_, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return domain.Cycle{}, err
	}
	if upcoming == nil || upcoming.ID != id {
		return domain.Cycle{}, ErrNoCycle
	}
	return *upcoming, nil
}
