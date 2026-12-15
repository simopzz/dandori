package planning

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

// timeline is the one snapshot of a User's planning at `now` every page reads, its
// readers keeping what falls in the time they look at. It holds every Cycle, and the
// Plans of those not closed before the earlier of how far the kitchen has been brought
// and a day before `now`, or whose Delivery isn't put away yet. A User without a Cycle
// has only `cycles`: they may have no Profile.
type timeline struct {
	cycles            []domain.Cycle
	current, upcoming *domain.Cycle
	status            map[int64]PlanningStatus
	approved          []domain.PlanProposal
	approvedCycleIDs  []int64
	kitchen           domain.KitchenNow
	resolver
}

// units are the units of `t`'s Ingredients, by id, which the Movements written of them
// are in.
func (t timeline) units() map[int64]domain.Unit {
	units := make(map[int64]domain.Unit, len(t.ingredients))
	for _, ing := range t.ingredients {
		units[ing.ID] = ing.Unit
	}
	return units
}

func (t timeline) proposalsOf(cycleID int64) []domain.PlanProposal {
	var own []domain.PlanProposal
	for i, p := range t.approved {
		if t.approvedCycleIDs[i] == cycleID {
			own = append(own, p)
		}
	}
	return own
}

// approvedPlan has each Plan last as far as its Cycle does: Until the next Cycle's
// Delivery arrives.
func (t timeline) approvedPlan() domain.Plan {
	approved := slices.Clone(t.approved)
	for i := range approved {
		ofCycle := func(c domain.Cycle) bool { return c.ID == t.approvedCycleIDs[i] }
		if j := slices.IndexFunc(t.cycles, ofCycle); j >= 0 && !t.cycles[j].Until.IsZero() {
			approved[i].Plan = approved[i].Plan.Until(t.cycles[j].Until, t.kitchen.Times)
		}
	}
	return domain.ApprovedPlan(approved)
}

func (t timeline) forecast() domain.KitchenForecast { return domain.Forecast(t.kitchen) }

func (s *Service) timeline(ctx context.Context, now time.Time) (t timeline, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		t, err = loadTimeline(ctx, tx, now)
		return err
	})
	return t, err
}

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
	kept := slices.DeleteFunc(slices.Clone(t.cycles), func(c domain.Cycle) bool {
		return !c.Until.IsZero() && !c.Until.After(since) && c.Delivery.State == domain.Arrived
	})
	if len(kept) > 0 {
		// Every Plan Proposal of a Cycle plans to its Delivery's day or later. Seven days
		// back holds the three a planning Run is told of (eatenBefore), and the Cycle
		// before, whose Portions carry over.
		from := kept[0].Delivery.On.AddDate(0, 0, -7)
		if t.approved, t.approvedCycleIDs, err = loadApprovedProposals(ctx, q, from, t.resolver, now.Location()); err != nil {
			return t, err
		}
	}
	for _, c := range kept {
		own := t.proposalsOf(c.ID)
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
	if t.kitchen.Deviations, err = LoadDeviations(ctx, q, now.Location()); err != nil {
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
	if t.kitchen.Portions, err = ledger.LoadPortions(ctx, q); err != nil {
		return t, err
	}
	for i, status := range domain.CycleStatuses(t.cycles, now) {
		switch status {
		case domain.Current:
			t.current = &t.cycles[i]
		case domain.Upcoming:
			t.upcoming = &t.cycles[i]
		}
	}
	t.status = map[int64]PlanningStatus{}
	for _, c := range []*domain.Cycle{t.current, t.upcoming} {
		if c == nil {
			continue
		}
		pending, going, planned, failed, err := loadPlanningStatus(ctx, q, c.ID)
		if err != nil {
			return t, err
		}
		t.status[c.ID] = planningStatus(pending, going, planned, failed, c.NeedsProposalAt(now, t.kitchen.Times), c.AwaitingChangesAt(now, t.kitchen.Times) > 0)
	}
	return t, nil
}
