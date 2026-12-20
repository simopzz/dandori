package planning

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// cycleKitchen's `stock` and `lots` are the Kitchen Forecast at the Slot planning starts
// from, and `portionIDByPlannedID` the Portion each Planned Portion was prepared as.
type cycleKitchen struct {
	resolver
	ledger               domain.KitchenLedger
	portions             []domain.Portion
	portionIDByPlannedID map[int64]int64
	approved, cyclePlan  domain.Plan
	arriving             []domain.PutAwayLine
	stock                map[domain.StockKey]domain.Quantity
	lots                 []domain.PortionLot
	deviations           []domain.Deviation
}

func (s *Service) kitchenAt(ctx context.Context, c domain.Cycle, first domain.Slot, now time.Time) (k cycleKitchen, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		k, err = kitchenIn(ctx, tx, c, first, now)
		return err
	})
	return k, err
}

func kitchenIn(ctx context.Context, q db.Querier, c domain.Cycle, first domain.Slot, now time.Time) (k cycleKitchen, err error) {
	t, err := loadTimeline(ctx, q, now)
	if err != nil {
		return k, err
	}
	k.resolver, k.ledger, k.portions, k.deviations = t.resolver, t.kitchen.Ledger, t.kitchen.Portions, t.kitchen.Deviations
	k.portionIDByPlannedID = t.kitchen.PortionIDByPlannedID
	k.approved = domain.WithDeviations(t.kitchen.Deviations, t.kitchen.PortionIDByPlannedID, t.approvedPlan())[0]
	f := t.forecast()
	fc := f.CycleForecast(c.ID)
	k.cyclePlan = fc.Plan
	if c.Delivery.State == domain.Ordered {
		k.arriving = fc.PutAwayLines
	}
	k.stock, k.lots = f.AtSlot(first)
	return k, nil
}

// groceryLinesOf keeps the order of `ingredients`, by name.
func groceryLinesOf(ingredients []domain.Ingredient, fixed map[int64]domain.Quantity) []domain.GroceryLine {
	var lines []domain.GroceryLine
	for _, ing := range ingredients {
		if q, ok := fixed[ing.ID]; ok {
			lines = append(lines, domain.GroceryLine{Ingredient: ing, Quantity: q})
		}
	}
	return lines
}

// NextSlotByPortionID is the earliest Slot after `now` each Portion fills in the User's
// approved Plans. The kitchen feature, which this one depends on, reads it in its own
// transaction, and app wires it: a read, made only of store reads.
func NextSlotByPortionID(ctx context.Context, q db.Querier, now time.Time) (map[int64]domain.Slot, error) {
	t, err := loadTimeline(ctx, q, now)
	if err != nil || len(t.cycles) == 0 {
		return nil, err
	}
	return t.forecast().Plan().NextSlotByPortionID(t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now), nil
}

// PlanProposalView's Plan has the Deviations standing laid over it. Its Verdict's days
// are as judged while pending, and worked out from today's Recipes once approved, a Meal
// Out counted in its day's values.
type PlanProposalView struct {
	domain.PlanProposal
	UnslottedPortionByID map[int64]domain.Portion
	RecipeDrafts         []recipes.ProposalRecipeDraft
	// The Changed fields are set only while pending with a Plan to replace: the Slots it
	// fills with other food, and the indexes of its Prep Sessions and freezer splits the
	// Plan has none alike of, those of freezer splits only before the Delivery.
	ChangedSlots               []domain.Slot
	ChangedPrepSessionIndexes  []int
	ChangedFreezerSplitIndexes []int
	ChangesFreezerSplits       bool
	// Thaws are in the order they happen, an evening's Ingredients first. For a pending
	// one they are walked from the Kitchen Forecast as the evening before its first day
	// comes; for the Plan, recorded already or walked.
	Thaws []domain.Thaw
}

// CyclePlanning's Plan is the last approved Plan Proposal's view with the Plan in its
// place, so the Cycle page shows it as a Plan Proposal. Notes, newest first, are set only
// with a Plan Proposal pending, a Plan or a FailedRun; AnyCycleBusy counts every Cycle.
type CyclePlanning struct {
	// PendingProposal and Plan are nil when the Cycle has none, and GoingRunID is 0 while
	// no planning Run is going.
	PendingProposal, Plan *PlanProposalView
	GoingRunID            int64
	AnyCycleBusy          bool
	NeedsProposal         bool
	AwaitingChanges       int
	FailedRun             *runs.Run
	Notes                 []string
	Slots                 []CycleSlot
	// NotPrepared are the Plan's Prep Sessions logged not prepared. CanLogNotPrepared, by
	// id, holds for each other the kitchen records prepared no more than
	// domain.DeviationDays ago.
	NotPrepared       []domain.PrepSession
	CanLogNotPrepared map[int64]bool
}

type CycleSlot struct {
	domain.Slot
	DeviationStatus
}

// PlanningOf's Plan lasts as far as `c` does, until the next Cycle's Delivery arrives.
func (s *Service) PlanningOf(ctx context.Context, c domain.Cycle, now time.Time) (CyclePlanning, error) {
	zone := now.Location()
	cycleID := c.ID
	var p CyclePlanning
	var pending *domain.PlanProposal
	var recipeDrafts []recipes.ProposalRecipeDraft
	var last lastRun
	var t timeline
	l, _, err := s.profile.Language(ctx)
	if err != nil {
		return p, err
	}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if t, err = loadTimeline(ctx, tx, now); err != nil {
			return err
		}
		if p.GoingRunID, err = goingRunID(ctx, tx, cycleID); err != nil {
			return err
		}
		if p.AnyCycleBusy, err = planningBusy(ctx, tx, 0); err != nil {
			return err
		}
		if last, err = loadLastRun(ctx, tx, cycleID, zone); err != nil {
			return err
		}
		if pending, recipeDrafts, err = loadPendingProposal(ctx, tx, cycleID, t.resolver, l, zone); err != nil {
			return err
		}
		if pending == nil && len(t.proposalsOf(cycleID)) == 0 && last.status != runs.Failed {
			return nil
		}
		p.Notes, err = loadNotes(ctx, tx, cycleID)
		return err
	})
	if err != nil {
		return p, err
	}
	if last.status == runs.Failed {
		run, _, err := s.runs.Find(ctx, last.id)
		if err != nil {
			return p, err
		}
		p.FailedRun = &run
	}
	k := t.kitchen
	times, deviations, portionIDByPlannedID := k.Times, k.Deviations, k.PortionIDByPlannedID
	own := t.proposalsOf(cycleID)
	p.NeedsProposal, p.AwaitingChanges = c.NeedsProposalAt(now, times), c.AwaitingChangesAt(now, times)
	slots := c.Slots(times)
	for _, slot := range slots {
		p.Slots = append(p.Slots, CycleSlot{Slot: slot, DeviationStatus: deviationStatusOf(slot, deviations, t.cycles, times, now)})
	}
	if pending == nil && len(own) == 0 {
		return p, nil
	}
	// Worked out again from today's Recipes, as the Plan Verdict's days were: editing a
	// Recipe changes only what is yet to be recorded.
	approved := c.Plan(own, times)
	p.NotPrepared, p.CanLogNotPrepared = prepSessionsStatus(approved, deviations, k.Ledger, now)
	before := t.approvedPlan()
	// Every approved Plan's Planned Portions too: the forecast carry-over a Plan puts
	// in Slots.
	named := slices.Concat(k.Portions, approved.PlannedPortions(), before.PlannedPortions())
	laidOver := domain.WithDeviations(deviations, portionIDByPlannedID, before, approved)
	plan := laidOver[1]
	if c.Delivery.State == domain.Tentative { // ordered, it brings what is Unneeded too
		plan.FreezerSplits = plan.NeededSplits()
	}
	if pending != nil {
		shown := *pending
		shown.Plan = domain.WithDeviations(deviations, portionIDByPlannedID, before, pending.Plan)[1]
		if c.Delivery.State == domain.Tentative {
			shown.Plan.FreezerSplits = shown.Plan.NeededSplits()
		}
		p.PendingProposal = &PlanProposalView{PlanProposal: shown, UnslottedPortionByID: unslottedPortionByID(shown.Plan.UnslottedPortions, named), RecipeDrafts: recipeDrafts}
		if len(own) > 0 {
			p.PendingProposal.ChangedSlots, p.PendingProposal.ChangedPrepSessionIndexes = shown.Plan.Changes(plan, pending.FirstSlot, named)
			// Approved now, would it set the splits the Delivery is put away by?
			if c.Delivery.SetsSplits(now) {
				p.PendingProposal.ChangedFreezerSplitIndexes, p.PendingProposal.ChangesFreezerSplits = shown.Plan.SplitChanges(plan)
			}
		}
		p.PendingProposal.Thaws = proposalThaws(t, c, own, *pending, now)
	}
	if len(own) > 0 {
		first := own[0].FirstSlot
		proposal := &PlanProposalView{PlanProposal: own[len(own)-1], UnslottedPortionByID: unslottedPortionByID(plan.UnslottedPortions, named)}
		proposal.Plan, proposal.FirstSlot = plan, first
		proposal.Verdict.Days = domain.PlanDays(laidOver[0].SlotNutrition(named), plan.SlotNutrition(named), deviations, first, lastPlannedSlot(own, slots))
		proposal.Thaws = planThaws(t, c)
		p.Plan = proposal
	}
	return p, nil
}

// planThaws run from the evening before the Delivery's day through `c`'s last evening,
// which thaws for the next Cycle's first day.
func planThaws(t timeline, c domain.Cycle) []domain.Thaw {
	return eveningThaws(t.forecast(), c.Delivery.On.AddDate(0, 0, -1), c.Ends, t.kitchen.Times)
}

// proposalThaws walk the Kitchen Forecast as though `pending` were approved at `now`
// after `own`, oldest first, so the Delivery brings what it needs and is put away by its
// freezer splits. They run from the evening before its first Slot through `c`'s last.
func proposalThaws(t timeline, c domain.Cycle, own []domain.PlanProposal, pending domain.PlanProposal, now time.Time) []domain.Thaw {
	k := t.kitchen
	k.Cycles = slices.Clone(k.Cycles)
	if i := slices.IndexFunc(k.Cycles, func(pc domain.PlannedCycle) bool { return pc.Cycle.ID == c.ID }); i >= 0 {
		pending.DecidedAt = now
		k.Cycles[i].Plan, k.Cycles[i].HasPlan = k.Cycles[i].Cycle.Plan(append(slices.Clone(own), pending), k.Times), true
	}
	thaws := eveningThaws(domain.Forecast(k), domain.ThawSlot(pending.FirstSlot.On).On, c.Ends, k.Times)
	return slices.DeleteFunc(thaws, func(th domain.Thaw) bool { return th.Slot().Before(pending.FirstSlot) })
}

func eveningThaws(f domain.KitchenForecast, from, to time.Time, times domain.SlotTimesByDay) []domain.Thaw {
	w := f.Through(domain.Slot{On: to, Kind: domain.Dinner}.At(times))
	var thaws []domain.Thaw
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		thaws = append(thaws, w.Thaws(day)...)
	}
	return thaws
}

// RecipeDraft is ErrNoProposal unless the pending Plan Proposal prepares `id`. Its
// `cycleID` is the Cycle that Plan Proposal plans.
func (s *Service) RecipeDraft(ctx context.Context, id int64) (rec domain.Recipe, cycleID int64, err error) {
	l, _, err := s.profile.Language(ctx)
	if err != nil {
		return rec, 0, err
	}
	var stored []storedRecipeDraft
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		proposalID, err := pendingProposalID(ctx, tx)
		if err != nil {
			return err
		}
		if cycleID, err = cycleOfProposal(ctx, tx, proposalID); err != nil {
			return err
		}
		stored, err = loadRecipeDrafts(ctx, tx, proposalID)
		return err
	})
	if err != nil {
		return rec, 0, err
	}
	i := slices.IndexFunc(stored, func(d storedRecipeDraft) bool { return d.id == id })
	if i < 0 {
		return rec, 0, ErrNoProposal
	}
	ingredients, err := s.ingredients.List(ctx)
	if err != nil {
		return rec, 0, err
	}
	d, err := recipes.ReadStoredProposalRecipeDraft(l, ingredients, id, stored[i].doc)
	return d.Recipe, cycleID, err
}

// lastPlannedSlot stops at the Cycle's last Slot. With no `slots`, when the next Cycle's
// Delivery leaves the Cycle none, it is `own`'s first Plan Proposal's first Slot.
func lastPlannedSlot(own []domain.PlanProposal, slots []domain.Slot) domain.Slot {
	if len(slots) == 0 {
		return own[0].FirstSlot
	}
	last := own[0].LastSlot
	for _, p := range own[1:] {
		if last.Before(p.LastSlot) {
			last = p.LastSlot
		}
	}
	if end := slots[len(slots)-1]; end.Before(last) {
		return end
	}
	return last
}

func unslottedPortionByID(unslotted []domain.UnslottedPortion, portions []domain.Portion) map[int64]domain.Portion {
	out := map[int64]domain.Portion{}
	for _, portion := range portions {
		if slices.ContainsFunc(unslotted, func(k domain.UnslottedPortion) bool { return k.PortionID == portion.ID }) {
			out[portion.ID] = portion
		}
	}
	return out
}

func prepSessionsStatus(p domain.Plan, deviations []domain.Deviation, kitchen domain.KitchenLedger, now time.Time) (notPrepared []domain.PrepSession, canLog map[int64]bool) {
	canLog = map[int64]bool{}
	for _, ps := range p.PrepSessions {
		if domain.NotPreparedOf(deviations, ps.ID) != nil {
			notPrepared = append(notPrepared, ps)
			continue
		}
		canLog[ps.ID] = canLogNotPrepared(kitchen, ps, now)
	}
	return notPrepared, canLog
}
