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
// is carried forward from (its Ledger, the Portion each Planned Portion was prepared as,
// the Portions, the Slot times and the Deviations standing) and the resolver of its
// Plans. Its readers keep what falls in the time they look at. A User without a Cycle has
// no more than that: they may have no Profile.
type timeline struct {
	cycles  []domain.Cycle
	kitchen domain.KitchenNow
	resolver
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
	if t.kitchen.Times, err = profile.LoadSlotTimesChange(ctx, q); err != nil {
		return t, err
	}
	if t.kitchen.BroughtUpTo, err = ledger.LoadBroughtUpTo(ctx, q, now); err != nil {
		return t, err
	}
	since := t.kitchen.BroughtUpTo
	if dayBefore := now.AddDate(0, 0, -1); dayBefore.Before(since) {
		since = dayBefore
	}
	for _, c := range t.cycles {
		if !c.Until.IsZero() && !c.Until.After(since) && c.Delivery.State == domain.Arrived {
			continue
		}
		own, err := loadApprovedProposalsOf(ctx, q, c.ID, t.resolver, now.Location())
		if err != nil {
			return t, err
		}
		pc := domain.PlannedCycle{Cycle: c, Plan: c.Plan(own, t.kitchen.Times), HasPlan: len(own) > 0}
		if c.Delivery.State != domain.Tentative {
			fixed, err := loadGroceryLines(ctx, q, c.ID)
			if err != nil {
				return t, err
			}
			pc.FixedLines = groceryLinesOf(t.ingredients, fixed)
		}
		t.kitchen.Cycles = append(t.kitchen.Cycles, pc)
	}
	if t.kitchen.Deviations, err = loadDeviations(ctx, q, now.Location()); err != nil {
		return t, err
	}
	movements, err := ledger.LoadMovements(ctx, q, now.Location())
	if err != nil {
		return t, err
	}
	t.kitchen.Ledger, t.kitchen.Ingredients = domain.NewLedger(movements), t.ingredients
	if t.kitchen.PortionIDByPlannedID, err = ledger.LoadPortionIDByPlannedID(ctx, q); err != nil {
		return t, err
	}
	t.kitchen.Portions, err = ledger.LoadPortions(ctx, q)
	return t, err
}
