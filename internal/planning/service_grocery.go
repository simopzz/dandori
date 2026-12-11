package planning

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

var (
	// ErrProposalPending is marking ordered the Delivery of a Cycle with a Plan
	// Proposal pending.
	ErrProposalPending = errors.New("a Plan Proposal of the Cycle is pending")
	// ErrBeingPlanned is marking ordered the Delivery of a Cycle with a planning
	// Run going.
	ErrBeingPlanned = errors.New("a planning Run of the Cycle is going")
	// ErrArrived is marking ordered, or undoing that, a Delivery that has arrived.
	ErrArrived = errors.New("the Delivery has arrived")
)

// GroceryListOf is the Grocery List of the signed-in User's Cycle `c` at `now`: once its
// Delivery is marked ordered, or has arrived, the lines fixed then; until then, its Plan
// against the Kitchen Forecast as its Delivery arrives
// (domain.KitchenForecast.CycleForecast). The Staples to check are always those its Plan
// uses. It is ErrNoPlan while `c` has no Plan, as a Cycle with no Slot never does.
func (s *Service) GroceryListOf(ctx context.Context, c domain.Cycle, now time.Time) (domain.GroceryList, error) {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return domain.GroceryList{}, err
	}
	list, _, err := t.groceryList(c)
	return list, err
}

// groceryList is GroceryListOf `c` on `t`, with the Plan it follows.
func (t timeline) groceryList(c domain.Cycle) (domain.GroceryList, domain.Plan, error) {
	fc := t.forecast().CycleForecast(c.ID)
	if !fc.HasPlan {
		return domain.GroceryList{}, domain.Plan{}, ErrNoPlan
	}
	return fc.List, fc.Plan, nil
}

// findOrderable is the Cycle `id` while its Delivery can be marked ordered, or that
// undone, at `now`: ErrArrived once it has arrived, and ErrNoCycle unless it is upcoming
// or current.
func findOrderable(ctx context.Context, tx pgx.Tx, id int64, now time.Time) (domain.Cycle, error) {
	c, err := findOpen(ctx, tx, id, now)
	if err == nil && c.Delivery.ArrivedBy(now) {
		return c, ErrArrived
	}
	return c, err
}

// MarkOrdered marks the Delivery of the signed-in User's upcoming Cycle `cycleID` ordered
// at `now`, fixing its Grocery List as it stands. It is ErrNoCycle when `cycleID` isn't
// upcoming, ErrArrived once it has arrived, ErrProposalPending or ErrBeingPlanned while a
// Plan Proposal of it is pending or a planning Run of it going, and ErrNoPlan while it
// has no Plan. Once marked, it changes nothing.
func (s *Service) MarkOrdered(ctx context.Context, cycleID int64, now time.Time) error {
	var c domain.Cycle
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		c, err = findOrderable(ctx, tx, cycleID, now)
		return err
	})
	if err != nil || c.Delivery.State == domain.Ordered {
		return err
	}
	// Read with the list: a replan pending or going by the time it is fixed is one after
	// ordering, which leaves the list as fixed.
	t, err := s.timeline(ctx, now)
	if err != nil {
		return err
	}
	switch t.status[c.ID] {
	case ProposalWaiting:
		return ErrProposalPending
	case BeingPlanned:
		return ErrBeingPlanned
	}
	list, _, err := t.groceryList(c)
	if err != nil {
		return err
	}
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		// Drop's lock: a Cycle dropped meanwhile is ErrNoCycle, and one marked ordered
		// meanwhile is never dropped.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		if _, err := findOrderable(ctx, tx, cycleID, now); err != nil {
			return err
		}
		return markOrdered(ctx, tx, cycleID, now, list.Lines)
	})
}

// UndoOrdered makes the Delivery of the signed-in User's upcoming Cycle `cycleID`
// tentative again at `now`: its Grocery List follows its Plan again, and it can be
// dropped. It is ErrNoCycle when `cycleID` isn't upcoming, and ErrArrived once its
// Delivery has arrived.
func (s *Service) UndoOrdered(ctx context.Context, cycleID int64, now time.Time) error {
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		// BringUpToNow's lock: a Delivery being put away keeps the list it is put
		// away with.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		if _, err := findOrderable(ctx, tx, cycleID, now); err != nil {
			return err
		}
		return undoOrdered(ctx, tx, cycleID)
	})
}

// DeliveryPutAway is where a Delivery puts its Grocery List, as Today shows it: its lines
// (domain.PutAway), and whether it has arrived (domain.Delivery.ArrivedBy).
type DeliveryPutAway struct {
	Lines   []domain.PutAwayLine
	Arrived bool
}

// DeliveryPutAwayAt is the DeliveryPutAway Today shows the signed-in User at `now`: the
// upcoming Cycle's once its Delivery's window has started, or else the current one's
// until the end of the day after its Delivery's day. It is nil when neither is shown or
// brings nothing.
func (s *Service) DeliveryPutAwayAt(ctx context.Context, now time.Time) (*DeliveryPutAway, error) {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return nil, err
	}
	return t.deliveryPutAway(now), nil
}

// deliveryPutAway is the DeliveryPutAway Today shows on `t` at `now`, nil when none.
func (t timeline) deliveryPutAway(now time.Time) *DeliveryPutAway {
	for _, c := range []*domain.Cycle{t.upcoming, t.current} {
		if c == nil || now.Before(c.Delivery.Starts()) || !now.Before(c.Delivery.PutAwayEnds()) {
			continue
		}
		list, plan, err := t.groceryList(*c)
		if err != nil { // ErrNoPlan, its only error
			return nil
		}
		lines := plan.PutAway(list.Lines)
		if len(lines) == 0 {
			return nil
		}
		return &DeliveryPutAway{Lines: lines, Arrived: c.Delivery.ArrivedBy(now)}
	}
	return nil
}
