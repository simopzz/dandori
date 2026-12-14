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

// timeline is the signed-in User's Plan by time, as one use case reads it: their Cycles,
// the Plans of those not closed before the earlier of how far the kitchen has been
// brought up to now and a day before `now`, or whose Delivery isn't put away yet,
// together (each Cycle's as its approved Plan Proposals leave it, Until the next Cycle's
// Delivery arrives; days between Cycles are in none), the Kitchen those Cycles' forecast
// is carried forward from (its Ledger, the Portion each Planned Portion was prepared as,
// the Portions, the Slot times and the Deviations standing) and the resolver of its
// Plans. Its readers keep what falls in the time they look at. A User without a Cycle has
// no more than that: they may have no Profile.
//
// It is the one snapshot of their planning at `now` every page reads: their current and
// upcoming Cycles, nil when they have none, how planning each stands, by id, and the
// approved Plan Proposals of any Cycle planning to seven days before the earliest
// Delivery of those Cycles or later, oldest first, with the id of the Cycle each plans:
// those days hold what the Slots before a first one to plan eat, and Portions
// carried over.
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

// proposalsOf are the approved Plan Proposals of `t`'s Cycle `cycleID`, oldest first.
func (t timeline) proposalsOf(cycleID int64) []domain.PlanProposal {
	var own []domain.PlanProposal
	for i, p := range t.approved {
		if t.approvedCycleIDs[i] == cycleID {
			own = append(own, p)
		}
	}
	return own
}

// approvedFrom is what `t`'s approved Plan Proposals planning to the day `from` or later
// plan together (domain.ApprovedPlan), each as far as its Cycle lasts: Until the next
// Cycle's Delivery arrives. `from` is no earlier than seven days before a Delivery
// of `t`'s.
func (t timeline) approvedFrom(from time.Time) domain.Plan {
	var approved []domain.PlanProposal
	for i, p := range t.approved {
		if p.LastSlot.On.Before(from) {
			continue
		}
		ofCycle := func(c domain.Cycle) bool { return c.ID == t.approvedCycleIDs[i] }
		if j := slices.IndexFunc(t.cycles, ofCycle); j >= 0 && !t.cycles[j].Until.IsZero() {
			p.Plan = p.Plan.Until(t.cycles[j].Until, t.kitchen.Times)
		}
		approved = append(approved, p)
	}
	return domain.ApprovedPlan(approved)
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
	kept := slices.DeleteFunc(slices.Clone(t.cycles), func(c domain.Cycle) bool {
		return !c.Until.IsZero() && !c.Until.After(since) && c.Delivery.State == domain.Arrived
	})
	if len(kept) > 0 {
		// Every Plan Proposal of a Cycle plans to its Delivery's day or later.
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
