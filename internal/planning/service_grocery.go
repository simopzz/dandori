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
	ErrProposalPending = errors.New("a Plan Proposal of the Cycle is pending")
	ErrBeingPlanned    = errors.New("a planning Run of the Cycle is going")
	// ErrArrived refuses undoing marked ordered too.
	ErrArrived = errors.New("the Delivery has arrived")
)

// Once its Delivery is marked ordered, or has arrived, GroceryListOf is the lines fixed
// then; until then, the Plan against the Kitchen Forecast as the Delivery arrives. The
// Staples to check are always the Plan's. It is ErrNoPlan for a Cycle with no Plan, as
// one with no Slot is.
func (s *Service) GroceryListOf(ctx context.Context, c domain.Cycle, now time.Time) (domain.GroceryList, error) {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return domain.GroceryList{}, err
	}
	list, _, err := t.groceryList(c)
	return list, err
}

func (t timeline) groceryList(c domain.Cycle) (domain.GroceryList, domain.Plan, error) {
	fc := t.forecast().CycleForecast(c.ID)
	if !fc.HasPlan {
		return domain.GroceryList{}, domain.Plan{}, ErrNoPlan
	}
	return fc.List, fc.Plan, nil
}

// findOrderable is ErrArrived once the Delivery has arrived, and ErrNoCycle unless the
// Cycle is upcoming or current.
func findOrderable(ctx context.Context, tx pgx.Tx, id int64, now time.Time) (domain.Cycle, error) {
	c, err := findOpen(ctx, tx, id, now)
	if err == nil && c.Delivery.ArrivedBy(now) {
		return c, ErrArrived
	}
	return c, err
}

// MarkOrdered fixes the Grocery List as it stands. It is ErrNoCycle unless `cycleID` is
// upcoming or current, and ErrArrived, ErrProposalPending, ErrBeingPlanned or ErrNoPlan
// as each says. Once marked, it changes nothing.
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

// UndoOrdered has the Grocery List follow the Plan again, and lets the Cycle be dropped.
// It is ErrNoCycle unless `cycleID` is upcoming or current, and ErrArrived once its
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

type DeliveryPutAway struct {
	Lines   []domain.PutAwayLine
	Arrived bool
}

// DeliveryPutAwayAt is the upcoming Cycle's once its Delivery's window has started, or
// else the current one's until the end of the day after its Delivery's day: nil when
// neither is shown or brings nothing.
func (s *Service) DeliveryPutAwayAt(ctx context.Context, now time.Time) (*DeliveryPutAway, error) {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return nil, err
	}
	return t.deliveryPutAway(now), nil
}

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
