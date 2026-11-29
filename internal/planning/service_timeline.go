package planning

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

// timeline is the signed-in User's Plan by time, as one use case reads it: their Cycles,
// the Plans of those not closed before the earlier of how far the kitchen has been
// brought up to now and a day before `now`, or whose Delivery isn't put away yet,
// together (each Cycle's as its approved Plan Proposals leave it, Until the next Cycle's
// Delivery arrives; days between Cycles are in none), the Kitchen those Cycles' forecast
// is carried forward from, the Ledger and its Movements, the Portion each Planned Portion
// was prepared as, the Portions, the resolver of its Plans and the Slot times. Its
// readers keep what falls in the time they look at. A User without a Cycle has no more
// than that: they may have no Profile.
type timeline struct {
	cycles    []Cycle
	plan      domain.Plan
	kitchen   domain.Kitchen
	movements []domain.Movement
	ledger    domain.Ledger
	madeFrom  map[int64]int64
	portions  []domain.Portion
	resolver
	times domain.Times
}

// forecast is the Kitchen Forecast of `t`'s Kitchen.
func (t timeline) forecast() domain.KitchenForecast { return domain.Forecast(t.kitchen) }

// timeline is the signed-in User's timeline at `now`.
func (s *Service) timeline(ctx context.Context, now time.Time) (t timeline, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		t, err = loadTimeline(ctx, tx, now)
		return err
	})
	return t, err
}

// loadTimeline is the signed-in User's timeline at `now`, read in `q`.
func loadTimeline(ctx context.Context, q db.Querier, now time.Time) (t timeline, err error) {
	if t.cycles, err = loadCycles(ctx, q, now.Location()); err != nil || len(t.cycles) == 0 {
		return t, err
	}
	if t.resolver, err = loadResolver(ctx, q); err != nil {
		return t, err
	}
	if t.times, err = profile.LoadSlotTimes(ctx, q); err != nil {
		return t, err
	}
	if t.kitchen.UpTo, err = ledger.LoadUpTo(ctx, q, now); err != nil {
		return t, err
	}
	since := t.kitchen.UpTo
	if dayBefore := now.AddDate(0, 0, -1); dayBefore.Before(since) {
		since = dayBefore
	}
	for _, c := range t.cycles {
		if !c.Until.IsZero() && !c.Until.After(since) && c.Delivery.State == domain.Arrived {
			continue
		}
		own, err := loadPlanOf(ctx, q, c.ID, now.Location())
		if err != nil {
			return t, err
		}
		pc := domain.PlannedCycle{ID: c.ID, Cycle: c.Cycle, Plan: t.cyclePlan(c, own, t.times), Planned: len(own) > 0}
		if c.Delivery.State != domain.Tentative {
			fixed, err := loadGroceryLines(ctx, q, c.ID)
			if err != nil {
				return t, err
			}
			pc.Fixed = groceryLinesOf(t.known, fixed)
		}
		t.kitchen.Cycles = append(t.kitchen.Cycles, pc)
	}
	if t.movements, err = ledger.LoadMovements(ctx, q); err != nil {
		return t, err
	}
	t.ledger = domain.NewLedger(t.movements)
	if t.madeFrom, err = ledger.LoadMadeFrom(ctx, q); err != nil {
		return t, err
	}
	if t.portions, err = ledger.LoadPortions(ctx, q); err != nil {
		return t, err
	}
	t.kitchen.Ledger, t.kitchen.MadeFrom, t.kitchen.Portions, t.kitchen.Known, t.kitchen.Times = t.ledger, t.madeFrom, t.portions, t.known, t.times
	t.plan = t.forecast().Plan()
	return t, nil
}
