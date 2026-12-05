package planning

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// cycleKitchen is what planning a Cycle reads of the kitchen at a Slot: the resolver of
// its Plans, the Portions, what every approved Plan Proposal plans together, the Cycle's
// own Plan, what its Delivery brings once ordered, put away, and the Kitchen Forecast at
// that Slot (domain.KitchenForecast.AtSlot): its stock and its Portion Lots.
type cycleKitchen struct {
	resolver
	portions            []domain.Portion
	approved, cyclePlan domain.Plan
	arriving            []domain.PutAwayLine
	stock               map[domain.StockKey]domain.Quantity
	lots                []domain.PortionLot
}

// kitchenAt is the cycleKitchen of the signed-in User's Cycle `c` at `now`, its forecast
// at the Slot `first`.
func (s *Service) kitchenAt(ctx context.Context, c domain.Cycle, first domain.Slot, now time.Time) (k cycleKitchen, err error) {
	var t timeline
	var approved []domain.PlanProposal
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if t, err = loadTimeline(ctx, tx, now); err != nil {
			return err
		}
		approved, err = loadApprovedProposals(ctx, tx, first.On.AddDate(0, 0, -7), t.resolver, now.Location())
		return err
	})
	if err != nil {
		return k, err
	}
	k.resolver, k.portions = t.resolver, t.kitchen.Portions
	k.approved = domain.ApprovedPlan(approved)
	f := t.forecast()
	fc := f.CycleForecast(c.ID)
	k.cyclePlan = fc.Plan
	if c.Delivery.State == domain.Ordered {
		k.arriving = fc.PutAwayLines
	}
	k.stock, k.lots = f.AtSlot(first)
	return k, nil
}

// groceryLinesOf is the Grocery Lines `fixed` gives by Ingredient id, in the order of
// `ingredients`, name order, which holds their Ingredients.
func groceryLinesOf(ingredients []domain.Ingredient, fixed map[int64]domain.Quantity) []domain.GroceryLine {
	var lines []domain.GroceryLine
	for _, ing := range ingredients {
		if q, ok := fixed[ing.ID]; ok {
			lines = append(lines, domain.GroceryLine{Ingredient: ing, Quantity: q})
		}
	}
	return lines
}

// NextSlotTimeByPortionID is the time of the Slot after `now` each Portion the signed-in
// User's kitchen may hold fills, by its id, in the approved Plans of their Cycles: the
// earliest, for one filling more than one (domain.Plan.NextSlotByPortionID). The kitchen
// feature, which this one depends on, reads it in its own transaction, and app wires it:
// a read, made only of store reads.
func NextSlotTimeByPortionID(ctx context.Context, q db.Querier, now time.Time) (map[int64]time.Time, error) {
	t, err := loadTimeline(ctx, q, now)
	if err != nil || len(t.cycles) == 0 {
		return nil, err
	}
	slots := map[int64]time.Time{}
	for id, s := range t.forecast().Plan().NextSlotByPortionID(t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now) {
		slots[id] = s.At(t.kitchen.Times)
	}
	return slots, nil
}

// PlanProposalView is a Plan Proposal as its Cycle page shows it, with the Portions
// without a Slot it puts in Slots by id, and the Recipe Drafts it prepares, while
// pending. Its Plan Verdict's days are its day table: the days it plans and, for a
// pending one, the seven days before its first Slot; as judged while pending, worked out
// from today's Recipes once approved. Pending with the Cycle's Plan to replace, it has
// what it changes of that Plan: the Slots it fills with other food, and the indexes of
// its Prep Sessions the Plan has none alike of; and before the Delivery, the indexes of
// its freezer splits the Plan has none alike of, and whether it changes the Plan's
// freezer splits at all. Thaws are what its evenings take out of the freezer for the next
// day, in the order they happen, an evening's Ingredients first: for a pending one,
// worked out on the kitchen the forecast holds as the evening before its first day comes;
// for the Plan, those recorded already or walked.
type PlanProposalView struct {
	domain.PlanProposal
	UnslottedPortionByID       map[int64]domain.Portion
	RecipeDrafts               []recipes.ProposalRecipeDraft
	ChangedSlots               []domain.Slot
	ChangedPrepSessionIndexes  []int
	ChangedFreezerSplitIndexes []int
	ChangesFreezerSplits       bool
	Thaws                      []domain.Thaw
}

// CyclePlanning is how planning a Cycle stands: its pending Plan Proposal, its Plan (what
// its approved Plan Proposals leave in place, with the last one's summary, Targets and
// soft misses), each nil when it has none, the id of its planning Run going, 0 when none
// is, whether one is going or a Plan Proposal is pending for any Cycle, its latest
// planning Run when that failed, with its Trace, and with a Plan Proposal pending or a
// Plan, the Cycle's Planning Notes, newest first. The Plan is a PlanProposalView, the
// last approved one's with the Plan in place of its own, because the Cycle page shows a
// Plan with the same day table, summary, Targets and soft misses as a Plan Proposal.
type CyclePlanning struct {
	PendingProposal, Plan *PlanProposalView
	GoingRunID            int64
	AnyCycleBusy          bool
	FailedRun             *runs.Run
	Notes                 []string
}

// PlanningOf is how planning the signed-in User's Cycle `c` stands at `now`, its days in
// `now`'s zone: its Plan as far as `c` lasts, Until the next Cycle's Delivery arrives.
func (s *Service) PlanningOf(ctx context.Context, c domain.Cycle, now time.Time) (CyclePlanning, error) {
	zone := now.Location()
	cycleID := c.ID
	var p CyclePlanning
	var pending *domain.PlanProposal
	var recipeDrafts []recipes.ProposalRecipeDraft
	var own, earlier []domain.PlanProposal
	var last lastRun
	var portions []domain.Portion
	l, _, err := s.profile.Language(ctx)
	if err != nil {
		return p, err
	}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if p.GoingRunID, err = goingRunID(ctx, tx, cycleID); err != nil {
			return err
		}
		if p.AnyCycleBusy, err = planningBusy(ctx, tx, 0); err != nil {
			return err
		}
		if last, err = loadLastRun(ctx, tx, cycleID, zone); err != nil {
			return err
		}
		r, err := loadResolver(ctx, tx)
		if err != nil {
			return err
		}
		if pending, recipeDrafts, err = loadPendingProposal(ctx, tx, cycleID, r, l, zone); err != nil {
			return err
		}
		if own, err = loadApprovedProposalsOf(ctx, tx, cycleID, r, zone); err != nil || (pending == nil && len(own) == 0) {
			return err
		}
		first := pending
		if len(own) > 0 {
			first = &own[0]
		}
		if earlier, err = loadApprovedProposals(ctx, tx, first.FirstSlot.On.AddDate(0, 0, -7), r, zone); err != nil {
			return err
		}
		if p.Notes, err = loadNotes(ctx, tx, cycleID); err != nil {
			return err
		}
		portions, err = ledger.LoadPortions(ctx, tx)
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
	if pending == nil && len(own) == 0 {
		return p, nil
	}
	times, err := s.profile.SlotTimesChange(ctx)
	if err != nil {
		return p, err
	}
	// Worked out again from today's Recipes, as the Plan Verdict's days were: editing a
	// Recipe changes only what is yet to be recorded.
	plan := c.Plan(own, times)
	before := domain.ApprovedPlan(earlier)
	// Every approved Plan's Planned Portions too: the forecast carry-over a Plan puts
	// in Slots.
	named := slices.Concat(portions, plan.PlannedPortions(), before.PlannedPortions())
	if pending != nil {
		p.PendingProposal = &PlanProposalView{PlanProposal: *pending, UnslottedPortionByID: unslottedPortionByID(pending.Plan.UnslottedPortions, named), RecipeDrafts: recipeDrafts}
		if len(own) > 0 {
			p.PendingProposal.ChangedSlots, p.PendingProposal.ChangedPrepSessionIndexes = pending.Plan.Changes(plan, pending.FirstSlot, named)
			// Approved now, would it set the splits the Delivery is put away by?
			if c.Delivery.SetsSplits(now) {
				p.PendingProposal.ChangedFreezerSplitIndexes, p.PendingProposal.ChangesFreezerSplits = pending.Plan.SplitChanges(plan)
			}
		}
	}
	if len(own) > 0 {
		first := own[0].FirstSlot
		proposal := &PlanProposalView{PlanProposal: own[len(own)-1], UnslottedPortionByID: unslottedPortionByID(plan.UnslottedPortions, named)}
		proposal.Plan = plan
		planned := plan.SlotNutrition(named)
		_, proposal.Verdict.Days = domain.PlanDays(before.SlotNutrition(named), planned, first, lastDay(planned, first.On))
		p.Plan = proposal
	}
	return p, s.withThaws(ctx, c, &p, now)
}

// withThaws gives `p`, how planning the Cycle `c` stands at `now`, its pending Plan
// Proposal's and its Plan's Thaws.
func (s *Service) withThaws(ctx context.Context, c domain.Cycle, p *CyclePlanning, now time.Time) error {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return err
	}
	f := t.forecast()
	if v := p.PendingProposal; v != nil {
		// Before the evening its first day's food is thawed: another Plan's thaw then
		// would leave it out of the freezer already.
		stock, lots := f.AtSlot(domain.ThawSlot(v.FirstSlot.On))
		v.Thaws = proposalThaws(*v, stock, lots)
	}
	if v := p.Plan; v != nil {
		w := f.Through(domain.Slot{On: c.Ends, Kind: domain.Dinner}.At(t.kitchen.Times))
		for day := c.Delivery.On; day.Before(c.Ends); day = day.AddDate(0, 0, 1) {
			v.Thaws = append(v.Thaws, w.Thaws(day)...)
		}
	}
	return nil
}

// proposalThaws are the Thaws of the Plan Proposal `v` on the kitchen holding `stock` and
// `lots`: what its Prep Sessions need of the freezer (domain.Plan.Thaws), then each
// Portion eaten out of the freezer, in the order of its Slot: a frozen Portion the
// kitchen holds, or one a Prep Session freezes for a later day.
func proposalThaws(v PlanProposalView, stock map[domain.StockKey]domain.Quantity, lots []domain.PortionLot) []domain.Thaw {
	frozen := map[int64]bool{}
	for _, lot := range lots {
		for _, id := range lot.IDs {
			frozen[id] = lot.Location == domain.Freezer
		}
	}
	var portions []domain.Thaw
	for _, kept := range v.Plan.UnslottedPortions {
		if frozen[kept.PortionID] {
			portions = append(portions, domain.PortionThaw(kept.Slot, v.UnslottedPortionByID[kept.PortionID]))
		}
	}
	for _, ps := range v.Plan.PrepSessions {
		for _, pp := range ps.Portions {
			if pp.Location == domain.Freezer && pp.Slot != nil && pp.Slot.On.After(ps.Slot.On) {
				portions = append(portions, domain.PortionThaw(*pp.Slot, domain.Portion{Name: ps.Name()}))
			}
		}
	}
	slices.SortStableFunc(portions, func(a, b domain.Thaw) int {
		switch {
		case a.Slot().Before(b.Slot()):
			return -1
		case b.Slot().Before(a.Slot()):
			return 1
		}
		return 0
	})
	return append(v.Plan.Thaws(stock), portions...)
}

// RecipeDraft is the Recipe Draft `id` of the signed-in User's pending Plan Proposal, for
// them speaking in their Language, with the id of the Cycle it plans, or ErrNoProposal
// when that doesn't prepare it.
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

// lastDay is the last day `planned` puts a Portion in a Slot on, `first` when none
// is later.
func lastDay(planned []domain.SlotNutrition, first time.Time) time.Time {
	last := first
	for _, e := range planned {
		if e.Slot.On.After(last) {
			last = e.Slot.On
		}
	}
	return last
}

// unslottedPortionByID are the Portions of `portions` that `unslotted` puts in Slots,
// by id.
func unslottedPortionByID(unslotted []domain.UnslottedPortion, portions []domain.Portion) map[int64]domain.Portion {
	out := map[int64]domain.Portion{}
	for _, portion := range portions {
		if slices.ContainsFunc(unslotted, func(k domain.UnslottedPortion) bool { return k.PortionID == portion.ID }) {
			out[portion.ID] = portion
		}
	}
	return out
}
