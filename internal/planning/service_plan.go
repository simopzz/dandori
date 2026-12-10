package planning

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// cycleKitchen is what planning a Cycle reads of the kitchen at a Slot: the resolver of
// its Plans, the Portions, what every approved Plan Proposal plans together, the Cycle's
// own Plan, the Deviations standing laid over both, what its Delivery brings once
// ordered, put away, and the Kitchen Forecast at that Slot
// (domain.KitchenForecast.AtSlot): its stock and its Portion Lots. `deviations` are those
// standing, and `portionIDByPlannedID` the Portion each Planned Portion was prepared as.
type cycleKitchen struct {
	resolver
	portions             []domain.Portion
	portionIDByPlannedID map[int64]int64
	approved, cyclePlan  domain.Plan
	arriving             []domain.PutAwayLine
	stock                map[domain.StockKey]domain.Quantity
	lots                 []domain.PortionLot
	deviations           []domain.Deviation
}

// kitchenAt is the cycleKitchen of the signed-in User's Cycle `c` at `now`, its forecast
// at the Slot `first`.
func (s *Service) kitchenAt(ctx context.Context, c domain.Cycle, first domain.Slot, now time.Time) (k cycleKitchen, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		k, err = kitchenIn(ctx, tx, c, first, now)
		return err
	})
	return k, err
}

// kitchenIn is kitchenAt read through `q`.
func kitchenIn(ctx context.Context, q db.Querier, c domain.Cycle, first domain.Slot, now time.Time) (k cycleKitchen, err error) {
	t, err := loadTimeline(ctx, q, now)
	if err != nil {
		return k, err
	}
	approved, err := loadApprovedProposals(ctx, q, first.On.AddDate(0, 0, -7), t.resolver, now.Location())
	if err != nil {
		return k, err
	}
	k.resolver, k.portions, k.deviations = t.resolver, t.kitchen.Portions, t.kitchen.Deviations
	k.portionIDByPlannedID = t.kitchen.PortionIDByPlannedID
	k.approved = domain.WithDeviations(t.kitchen.Deviations, t.kitchen.PortionIDByPlannedID, domain.ApprovedPlan(approved))[0]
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

// NextSlotByPortionID is the Slot after `now` each Portion the signed-in User's kitchen
// may hold fills, with its time, by its id, in the approved Plans of their Cycles: the
// earliest, for one filling more than one (domain.Plan.NextSlotByPortionID). The kitchen
// feature, which this one depends on, reads it in its own transaction, and app wires it:
// a read, made only of store reads.
func NextSlotByPortionID(ctx context.Context, q db.Querier, now time.Time) (map[int64]kitchen.NextSlot, error) {
	t, err := loadTimeline(ctx, q, now)
	if err != nil || len(t.cycles) == 0 {
		return nil, err
	}
	slots := map[int64]kitchen.NextSlot{}
	for id, s := range t.forecast().Plan().NextSlotByPortionID(t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now) {
		slots[id] = kitchen.NextSlot{Slot: s, At: s.At(t.kitchen.Times)}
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
// for the Plan, those recorded already or walked. The Deviations standing are laid over
// its Plan (domain.WithDeviations), and a Meal Out counts in the values of its day.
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
// Plan, the Cycle's Planning Notes, newest first, and Slots, the Cycle's Slots, in order,
// with the Deviations on them, planned or not. NeedsProposal is whether the Plan needs a
// new Plan Proposal, and AwaitingChanges how many reported changes await one. The Plan is
// a PlanProposalView, the last approved one's with the Plan in place of its own, because
// the Cycle page shows a Plan with the same day table, summary, Targets and soft misses
// as a Plan Proposal.
type CyclePlanning struct {
	PendingProposal, Plan *PlanProposalView
	GoingRunID            int64
	AnyCycleBusy          bool
	NeedsProposal         bool
	AwaitingChanges       int
	FailedRun             *runs.Run
	Notes                 []string
	Slots                 []CycleSlot
	// NotPrepared are the Plan's Prep Sessions logged not prepared, which it shows apart,
	// and CanLogNotPrepared whether each of its others, by id, can be: the kitchen
	// records it prepared, no more than domain.DeviationDays ago.
	NotPrepared       []domain.PrepSession
	CanLogNotPrepared map[int64]bool
}

// CycleSlot is a Slot of a Cycle and how it stands for a Deviation.
type CycleSlot struct {
	domain.Slot
	DeviationStatus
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
	var portionIDByPlannedID map[int64]int64
	l, _, err := s.profile.Language(ctx)
	if err != nil {
		return p, err
	}
	var deviations []domain.Deviation
	var cycles []domain.Cycle
	var kitchen domain.KitchenLedger
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if deviations, err = LoadDeviations(ctx, tx, zone); err != nil {
			return err
		}
		movements, err := ledger.LoadMovements(ctx, tx, zone)
		if err != nil {
			return err
		}
		kitchen = domain.NewLedger(movements)
		if cycles, err = loadCycles(ctx, tx, zone); err != nil {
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
		if portionIDByPlannedID, err = ledger.LoadPortionIDByPlannedID(ctx, tx); err != nil {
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
	times, err := s.profile.SlotTimesChange(ctx)
	if err != nil {
		return p, err
	}
	p.NeedsProposal, p.AwaitingChanges = c.NeedsProposalAt(now, times), c.AwaitingChangesAt(now, times)
	slots := c.Slots(times)
	for _, slot := range slots {
		p.Slots = append(p.Slots, CycleSlot{Slot: slot, DeviationStatus: deviationStatusOf(slot, deviations, cycles, times, now)})
	}
	if pending == nil && len(own) == 0 {
		return p, nil
	}
	// Worked out again from today's Recipes, as the Plan Verdict's days were: editing a
	// Recipe changes only what is yet to be recorded.
	approved := c.Plan(own, times)
	p.NotPrepared, p.CanLogNotPrepared = prepSessionsStatus(approved, deviations, kitchen, now)
	before := domain.ApprovedPlan(earlier)
	// Every approved Plan's Planned Portions too: the forecast carry-over a Plan puts
	// in Slots.
	named := slices.Concat(portions, approved.PlannedPortions(), before.PlannedPortions())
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
	}
	if len(own) > 0 {
		first := own[0].FirstSlot
		proposal := &PlanProposalView{PlanProposal: own[len(own)-1], UnslottedPortionByID: unslottedPortionByID(plan.UnslottedPortions, named)}
		proposal.Plan, proposal.FirstSlot = plan, first
		_, proposal.Verdict.Days = domain.PlanDays(laidOver[0].SlotNutrition(named), plan.SlotNutrition(named), deviations, first, lastPlannedSlot(own, slots))
		p.Plan = proposal
	}
	t, err := s.timeline(ctx, now)
	if err != nil {
		return p, err
	}
	if p.Plan != nil {
		p.Plan.Thaws = planThaws(t, c)
	}
	if p.PendingProposal != nil {
		p.PendingProposal.Thaws = proposalThaws(t, c, own, *pending, now)
	}
	return p, nil
}

// planThaws are the Thaws of the Plan of the Cycle `c` on the timeline `t`: those of its
// Kitchen Forecast from the evening before the Delivery's day, which thaws for that day's
// Slots, through `c`'s last, which thaws for the upcoming Cycle's first day.
func planThaws(t timeline, c domain.Cycle) []domain.Thaw {
	return eveningThaws(t.forecast(), c.Delivery.On.AddDate(0, 0, -1), c.Ends, t.kitchen.Times)
}

// proposalThaws are the Thaws of the pending Plan Proposal `pending` of the Cycle `c`, on
// the timeline `t`, for its Slots: those of the Kitchen Forecast walked as though
// `pending` were approved at `now` after `own`, `c`'s approved Plan Proposals oldest
// first, so the Delivery brings what it needs and puts it away by its freezer splits.
// They run from the evening before its first Slot through `c`'s last evening.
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

// eveningThaws are the Thaws of `f` on each evening from `from` through `to`, in the
// order they happen.
func eveningThaws(f domain.KitchenForecast, from, to time.Time, times domain.SlotTimesByDay) []domain.Thaw {
	w := f.Through(domain.Slot{On: to, Kind: domain.Dinner}.At(times))
	var thaws []domain.Thaw
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		thaws = append(thaws, w.Thaws(day)...)
	}
	return thaws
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

// lastPlannedSlot is the last Slot `own`, a Cycle's approved Plan Proposals, plan of
// `slots`, the Cycle's, in order, whether they fill it or leave it empty for a Deviation:
// their first when the next Cycle's Delivery leaves the Cycle none.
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

// prepSessionsStatus are those of `p`'s Prep Sessions that `deviations` log not prepared,
// and whether each of the others, by id, can be at `now` (canLogNotPrepared).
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
