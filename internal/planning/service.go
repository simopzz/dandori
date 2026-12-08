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
	// ErrUpcoming is opening a Cycle while another is upcoming.
	ErrUpcoming = errors.New("a Cycle is already upcoming")
	// ErrNoTargets is opening a Cycle before the User has set their Targets.
	ErrNoTargets = errors.New("the Targets aren't set")
	// ErrNoCycle is dropping a Cycle the User has none upcoming of.
	ErrNoCycle = errors.New("no such upcoming Cycle")
	// ErrOrdered is dropping a Cycle whose Delivery is marked ordered.
	ErrOrdered = errors.New("the Delivery is marked ordered")
)

// Service is the signed-in User's Cycles and planning them. It reads the Profile and the
// Ingredients through their Services, and starts planning Runs.
type Service struct {
	pool        *pgxpool.Pool
	runs        *runs.Engine
	profile     *profile.Service
	ingredients *ingredients.Service
	clock       clock.Clock
	// checks is how many times a planning Run may call check_plan.
	checks int
}

// New creates the Service, its planning Runs allowed `checks` calls to check_plan each,
// DefaultChecks when 0.
func New(pool *pgxpool.Pool, c clock.Clock, engine *runs.Engine, prof *profile.Service, ings *ingredients.Service, checks int) *Service {
	return &Service{pool: pool, clock: c, runs: engine, profile: prof, ingredients: ings, checks: cmp.Or(checks, DefaultChecks)}
}

// OpenCycles is the signed-in User's `current` and `upcoming` Cycles at `now`, each nil
// when they have none.
func (s *Service) OpenCycles(ctx context.Context, now time.Time) (current, upcoming *domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		current, upcoming, err = loadOpenCycles(ctx, tx, now)
		return err
	})
	return current, upcoming, err
}

// PlanningStatus is how planning a Cycle stands, as Today names it.
type PlanningStatus string

const (
	// Unplanned is a Cycle without a Plan, nothing pending or going for it, and its
	// latest planning Run, if any, not failed: waiting to be planned.
	Unplanned PlanningStatus = "unplanned"
	// BeingPlanned is a Cycle with a planning Run going.
	BeingPlanned PlanningStatus = "being planned"
	// ProposalWaiting is a Cycle with a Plan Proposal pending.
	ProposalWaiting PlanningStatus = "proposal waiting"
	// PlanningFailed is a Cycle without a Plan whose latest planning Run failed.
	PlanningFailed PlanningStatus = "failed"
	// PlanNeedsProposal is a Cycle whose Plan needs a new Plan Proposal, with a Slot
	// still to come and nothing pending or going for it.
	PlanNeedsProposal PlanningStatus = "needs proposal"
	// ChangesAwaiting is a Cycle with reported changes awaiting a Plan Proposal, whether
	// or not its Plan needs one otherwise, with a Slot still to come and nothing pending
	// or going for it.
	ChangesAwaiting PlanningStatus = "changes awaiting"
	// Planned is a Cycle with any other Plan, and nothing pending or going for it.
	Planned PlanningStatus = "planned"
)

// planningStatus is how planning a Cycle stands with a Plan Proposal `pending`, a
// planning Run `going`, a Plan, or its latest planning Run `failed`, as each says: the
// first of these that holds, in that order, or Unplanned when none does. `needsProposal`
// is whether the Plan needs a new Plan Proposal, and `changesAwait` whether reported
// changes await one.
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

// PlanningStatus is how planning stands, as the Cycle page tags it and Today names it.
func (p CyclePlanning) PlanningStatus() PlanningStatus {
	return planningStatus(p.PendingProposal != nil, p.GoingRunID != 0, p.Plan != nil, p.FailedRun != nil, p.NeedsProposal, p.AwaitingChanges > 0)
}

// PlanningStatusOf is how planning the signed-in User's Cycle `c` stands at `now`.
func (s *Service) PlanningStatusOf(ctx context.Context, c domain.Cycle, now time.Time) (st PlanningStatus, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		times, err := profile.LoadSlotTimesChange(ctx, tx)
		if err != nil {
			return err
		}
		pending, going, planned, failed, err := loadPlanningStatus(ctx, tx, c.ID)
		st = planningStatus(pending, going, planned, failed, c.NeedsProposalAt(now, times), c.AwaitingChangesAt(now, times) > 0)
		return err
	})
	return st, err
}

// RefusalToOpen is why the signed-in User can't open a Cycle at `now`, ErrNoTargets or
// ErrUpcoming, or nil when they can.
func (s *Service) RefusalToOpen(ctx context.Context, now time.Time) error {
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return refusalToOpen(ctx, tx, now) })
}

// refusalToOpen is why the signed-in User can't open a Cycle at `now`, read in `tx`,
// or nil.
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

// Open opens a Cycle for the signed-in User at `now`, as `typed` by field in `l`, and is
// its `cycleID`, unless a field is refused: then it opens nothing and is the problem with
// each. Before their Targets are set it is ErrNoTargets, and ErrUpcoming while a
// Cycle is.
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

// Drop deletes the signed-in User's Cycle `cycleID` while it is upcoming at `now` and its
// Delivery tentative, with its Plan Proposals, its planning Run going cancelled. It is
// ErrNoCycle when `cycleID` isn't upcoming, and ErrOrdered while its Delivery is
// marked ordered.
func (s *Service) Drop(ctx context.Context, cycleID int64, now time.Time) error {
	var stop func(context.Context)
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		// turn's lock, taken first, makes a planning Run still starting seen, and ended.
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

// FindOpen is the signed-in User's Cycle `id` while it is upcoming or current at `now`;
// once it has closed, or when they have none, it is ErrNoCycle.
func (s *Service) FindOpen(ctx context.Context, id int64, now time.Time) (c domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		c, err = findOpen(ctx, tx, id, now)
		return err
	})
	return c, err
}

// findOpen is the Cycle `id` while it is upcoming or current at `now`, else ErrNoCycle.
func findOpen(ctx context.Context, tx pgx.Tx, id int64, now time.Time) (domain.Cycle, error) {
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	for _, open := range []*domain.Cycle{current, upcoming} {
		if open != nil && open.ID == id {
			return *open, err
		}
	}
	return domain.Cycle{}, cmp.Or(err, ErrNoCycle)
}

// FindUpcoming is the signed-in User's Cycle `id` while it is upcoming at `now`;
// otherwise it is ErrNoCycle.
func (s *Service) FindUpcoming(ctx context.Context, id int64, now time.Time) (c domain.Cycle, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		c, err = findUpcoming(ctx, tx, id, now)
		return err
	})
	return c, err
}

// findUpcoming is the Cycle `id` while it is upcoming at `now`, and ErrNoCycle otherwise.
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
