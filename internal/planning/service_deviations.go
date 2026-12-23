package planning

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

var (
	// ErrSlotTooOld is a Slot of more than domain.DeviationDays ago.
	ErrSlotTooOld = errors.New("the Slot is too old")
	// ErrLoggedAhead: once its Slot has passed, a Deviation logged ahead stands as what
	// happened, and can only be changed.
	ErrLoggedAhead = errors.New("the Deviation was logged ahead, and its Slot has passed")
	// ErrChangedSince is removing a Deviation that no longer stands as it did: nothing
	// is removed.
	ErrChangedSince = errors.New("the Deviation was changed or removed since")
	// ErrOutsideOpenCycle is logging a Deviation ahead on a Slot of no open Cycle.
	ErrOutsideOpenCycle = errors.New("the Slot is in no open Cycle")
	// ErrSwapAhead is logging a swap on a Slot still to come: what was eaten instead can
	// be told only once it has been.
	ErrSwapAhead = errors.New("a swap is logged only once its Slot has passed")
	// errSwapLotGone is a swap for a Portion of a Portion Lot the kitchen didn't hold at
	// the Slot's time, as another write left it.
	errSwapLotGone = errors.New("the Portion Lot wasn't held at the Slot's time")
)

// A Deviation is logged ahead on a Slot of an open Cycle, and after the fact on any of
// the last domain.DeviationDays.
type DeviationStatus struct {
	// Deviation is the one standing on the Slot, nil when none is.
	Deviation *domain.Deviation
	// TooOld is more than domain.DeviationDays ago.
	Passed, TooOld bool
	// OpenCycleID is the current or upcoming Cycle the Slot is one of, 0 for none.
	OpenCycleID int64
}

// RefusalToLog is ErrSlotTooOld or ErrOutsideOpenCycle, and refuses changing the
// Deviation standing too.
func (s DeviationStatus) RefusalToLog() error {
	switch {
	case s.TooOld:
		return ErrSlotTooOld
	case !s.Passed && s.OpenCycleID == 0:
		return ErrOutsideOpenCycle
	}
	return nil
}

// RefusalToRemove is ErrSlotTooOld or ErrLoggedAhead, and nil when no Deviation stands.
func (s DeviationStatus) RefusalToRemove() error {
	switch {
	case s.Deviation == nil:
		return nil
	case s.TooOld:
		return ErrSlotTooOld
	case s.Passed && s.Deviation.LoggedAhead:
		return ErrLoggedAhead
	}
	return nil
}

func (s DeviationStatus) Removable() bool {
	return s.Deviation != nil && s.RefusalToRemove() == nil
}

// Opens is whether the Slot's row opens its sheet: a Deviation can be logged on it, or
// the one standing removed.
func (s DeviationStatus) Opens() bool {
	return s.RefusalToLog() == nil || s.Removable()
}

func deviationStatusOf(slot domain.Slot, deviations []domain.Deviation, cycles []domain.Cycle, times domain.SlotTimesByDay, now time.Time) DeviationStatus {
	s := DeviationStatus{Deviation: domain.DeviationAt(deviations, slot), Passed: !slot.At(times).After(now), TooOld: slot.TooOldForDeviation(now)}
	for i, status := range domain.CycleStatuses(cycles, now) {
		if status != domain.Closed && slices.ContainsFunc(cycles[i].Slots(times), slot.Equal) {
			s.OpenCycleID = cycles[i].ID
		}
	}
	return s
}

func (s *Service) DeviationStatusAt(ctx context.Context, slot domain.Slot, now time.Time) (se DeviationStatus, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		se, err = loadDeviationStatus(ctx, tx, slot, now)
		return err
	})
	return se, err
}

func (s *Service) AssumedMovementsSince(ctx context.Context, since, now time.Time) (a AssumedMovements, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		a, err = LoadAssumedMovements(ctx, tx, since, now)
		return err
	})
	return a, err
}

// One without a Cycle or a Deviation may have no Profile: their Slot is in no Cycle.
func loadDeviationStatus(ctx context.Context, q db.Querier, slot domain.Slot, now time.Time) (DeviationStatus, error) {
	cycles, err := loadCycles(ctx, q, now.Location())
	if err != nil {
		return DeviationStatus{}, err
	}
	deviations, err := LoadDeviations(ctx, q, now.Location())
	if err != nil || len(cycles)+len(deviations) == 0 {
		return DeviationStatus{}, err
	}
	times, err := profile.LoadSlotTimesChange(ctx, q)
	if err != nil {
		return DeviationStatus{}, err
	}
	return deviationStatusOf(slot, deviations, cycles, times, now), nil
}

func (s *Service) MealOutPlanningFor(ctx context.Context, slot domain.Slot, now time.Time) (p domain.MealOutPlanning, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		status, err := loadDeviationStatus(ctx, tx, slot, now)
		if err != nil {
			return err
		}
		if p.GoingRunID, err = goingRunID(ctx, tx, status.OpenCycleID); err != nil {
			return err
		}
		latest, _, err := loadProposalStanding(ctx, tx, status.OpenCycleID)
		if err != nil {
			return err
		}
		p.ProposalPending = latest == domain.Pending
		if d := status.Deviation; d != nil && d.Kind == domain.MealOut {
			p.Logged = true
			// shortcut: a Plan Proposal rejected before the Meal Out was logged counts
			// too, as the demo's still clock can't tell which came first; order them once
			// it matters.
			p.Decided = d.AwaitsCycleID == 0 || latest == domain.Rejected
		}
		_, upcoming, err := loadOpenCycles(ctx, tx, now)
		if err != nil || upcoming == nil {
			return err
		}
		p.UpcomingCycleID = upcoming.ID
		if _, p.UpcomingCycleHasPlan, err = loadProposalStanding(ctx, tx, upcoming.ID); err != nil {
			return err
		}
		busy, err := busyCycles(ctx, tx)
		p.UpcomingCycleBusy = slices.Contains(busy, upcoming.ID)
		return err
	})
	return p, err
}

type EndedPlanning string

const (
	NothingEnded  EndedPlanning = ""
	EndedProposal EndedPlanning = "proposal replaced"
	EndedRun      EndedPlanning = "run cancelled"
)

// LogDeviation replaces the Deviation standing on `slot`, unless it is the same. With a
// Meal Out's value in `typed` refused, it logs nothing and is the problem with each. It
// is ErrSlotTooOld or ErrOutsideOpenCycle when none can be logged on `slot`.
func (s *Service) LogDeviation(ctx context.Context, slot domain.Slot, kind domain.DeviationKind, typed map[string]string) (ended EndedPlanning, problems map[string]domain.Problem, err error) {
	e := domain.Deviation{Slot: slot, Kind: kind}
	if kind == domain.MealOut {
		e.Nutrition.Nutrition, problems = domain.ParseMealOut(typed)
	}
	ended, err = s.changeDeviation(ctx, slot, nil, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if err := se.RefusalToLog(); err != nil || len(problems) > 0 {
			return nil, false, err
		}
		return &e, se.Deviation == nil || !se.Deviation.ReportsSame(e), nil
	})
	return ended, problems, err
}

// LogSwap is for one Portion of `lot` or, when nil, for the Stock Items `lines`, never
// both. With a value refused, or `lot` no longer held at the Slot's time, it logs nothing
// and is the problem with each. It is ErrSlotTooOld or ErrSwapAhead when no swap can be
// logged on `slot`.
func (s *Service) LogSwap(ctx context.Context, slot domain.Slot, lot *domain.LotKey, lines []domain.SwapLine) (ended EndedPlanning, problems map[string]domain.Problem, err error) {
	e := domain.Deviation{Slot: slot, Kind: domain.Swapped}
	swapLot := lot
	if lot != nil {
		problems = map[string]domain.Problem{}
		if slices.ContainsFunc(lines, func(l domain.SwapLine) bool { return !l.Blank() }) {
			problems["swap"] = domain.SwapsBoth
		}
	}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if swapLot == nil {
			known, err := ingredients.LoadIngredients(ctx, tx)
			e.SwapItems, problems = domain.ParseSwapItems(known, lines)
			e.Nutrition = domain.SwapNutrition(e.SwapItems)
			return err
		}
		portions, err := ledger.LoadPortions(ctx, tx)
		if i := slices.IndexFunc(portions, func(p domain.Portion) bool { return p.ID == lot.PortionID }); i >= 0 {
			e.SwapPortion = &portions[i]
			e.Nutrition.Nutrition = wholeNutrition(portions[i].Nutrition)
		} else {
			problems["lot"] = domain.Required
		}
		return err
	})
	if err != nil {
		return NothingEnded, nil, err
	}
	ended, err = s.changeDeviation(ctx, slot, swapLot, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		switch err := se.RefusalToLog(); {
		case err != nil:
			return nil, false, err
		case !se.Passed:
			return nil, false, ErrSwapAhead
		}
		return &e, len(problems) == 0, nil
	})
	if errors.Is(err, errSwapLotGone) {
		return NothingEnded, map[string]domain.Problem{"lot": domain.NotHeldThen}, nil
	}
	return ended, problems, err
}

// wholeNutrition is how a Deviation keeps its values: in whole numbers.
func wholeNutrition(n domain.Nutrition) domain.Nutrition {
	whole := func(a domain.Amount) domain.Amount {
		if !a.Known {
			return a
		}
		return domain.Known(math.Round(a.Value))
	}
	return domain.Nutrition{Kcal: whole(n.Kcal), Protein: whole(n.Protein), Carbs: whole(n.Carbs), Fat: whole(n.Fat), Fibre: whole(n.Fibre), Sugar: whole(n.Sugar)}
}

// SwapChoices' `lots` are those the kitchen held at the Slot's time and still holds, once
// the Deviation standing on it is undone and the Portion assumed eaten there held again
// (domain.KitchenLedger.SwappableAt). `known` is in name order.
func (s *Service) SwapChoices(ctx context.Context, slot domain.Slot) (lots []domain.PortionLot, known []domain.Ingredient, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if known, err = ingredients.LoadIngredients(ctx, tx); err != nil {
			return err
		}
		times, err := profile.LoadSlotTimesChange(ctx, tx)
		if err != nil {
			return err
		}
		deviations, err := LoadDeviations(ctx, tx, slot.On.Location())
		if err != nil {
			return err
		}
		var standingID int64
		if d := domain.DeviationAt(deviations, slot); d != nil {
			standingID = d.ID
		}
		movements, err := ledger.LoadMovements(ctx, tx, slot.On.Location())
		if err != nil {
			return err
		}
		portions, err := ledger.LoadPortions(ctx, tx)
		if err != nil {
			return err
		}
		l := domain.NewLedger(movements).LedgerBeforeSwap(portions, slot, standingID)
		lots = domain.PortionLots(portions, l.SwappableAt(slot.At(times), s.clock.Now()))
		return nil
	})
	return lots, known, err
}

// RemoveDeviation gives the Slot back to the Plan. It is ErrSlotTooOld or ErrLoggedAhead
// when it can't.
func (s *Service) RemoveDeviation(ctx context.Context, slot domain.Slot) (EndedPlanning, error) {
	return s.removeDeviation(ctx, slot, func(DeviationStatus) error { return nil })
}

// UndoDeviation removes the Deviation `deviationID` only: once it no longer stands on
// `slot`, it is ErrChangedSince. That relies on a changed Deviation having a new
// id (saveDeviationChange).
func (s *Service) UndoDeviation(ctx context.Context, slot domain.Slot, deviationID int64) (EndedPlanning, error) {
	return s.removeDeviation(ctx, slot, func(se DeviationStatus) error {
		if se.Deviation == nil || se.Deviation.ID != deviationID {
			return ErrChangedSince
		}
		return nil
	})
}

func (s *Service) removeDeviation(ctx context.Context, slot domain.Slot, refusal func(DeviationStatus) error) (EndedPlanning, error) {
	return s.changeDeviation(ctx, slot, nil, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if err := refusal(se); err != nil {
			return nil, false, err
		}
		return nil, se.Deviation != nil, se.RefusalToRemove()
	})
}

// changeDeviation saves the Deviation `change` gives for how the Slot stands, removing
// the one standing for nil, unless it `changes` nothing.
func (s *Service) changeDeviation(ctx context.Context, slot domain.Slot, swapLot *domain.LotKey, change func(DeviationStatus) (logged *domain.Deviation, changes bool, err error)) (EndedPlanning, error) {
	return s.changeKitchen(ctx, func(k *kitchenChange) error {
		// Read under the lock: the kitchen may have been brought past the Slot meanwhile.
		se, err := loadDeviationStatus(ctx, k.tx, slot, k.now)
		if err != nil {
			return err
		}
		logged, changes, err := change(se)
		if err != nil || !changes {
			return err
		}
		return k.saveDeviationChange(ctx, deviationOnSlot{slot, se, logged, swapLot})
	})
}

// deviationOnSlot's Logged replaces the Deviation standing, none when nil. A swap eats a
// Portion of SwapLot unless nil.
type deviationOnSlot struct {
	Slot    domain.Slot
	Status  DeviationStatus
	Logged  *domain.Deviation
	SwapLot *domain.LotKey
}

// saveDeviationChange saves `c` as kitchenWithDeviationChange does, and decides planning
// on it. The change awaits a Plan Proposal of the Slot's Cycle, the current one for a
// past Slot of no open Cycle, when its Plan relied on it; one Deviation changed for
// another awaits one if that did, as both empty the Slot, or if what it changes of the
// kitchen takes a Portion the Plan needs. On the current Cycle it ends what is pending or
// going for either Cycle, and leaves the upcoming Plan needing a new Plan Proposal when
// it changes what carries over; on the upcoming one it ends only that Cycle's. On a past
// Slot of no open Cycle it does as on the current one, but only when it changes what the
// kitchen holds.
func (k *kitchenChange) saveDeviationChange(ctx context.Context, c deviationOnSlot) error {
	t, now := k.before, k.now
	current, upcoming, err := loadOpenCycles(ctx, k.tx, now)
	if err != nil {
		return err
	}
	se, logged := c.Status, c.Logged
	cycleID := se.OpenCycleID
	if cycleID == 0 && se.Passed && current != nil {
		cycleID = current.ID
	}
	after, err := k.kitchenWithDeviationChange(ctx, c)
	if err != nil {
		return err
	}
	why := reportedChange{Slot: c.Slot, Removed: logged == nil}
	if logged != nil {
		why.Kind = logged.Kind
	} else {
		why.Kind = se.Deviation.Kind
	}
	before, held := t.kitchen.Ledger.PortionLocationsAt(now), after.Ledger.PortionLocationsAt(now)
	change := domain.DeviationChange{Slot: c.Slot, Removed: logged == nil, Changed: logged != nil && se.Deviation != nil}
	switch {
	case se.Passed:
		change.PortionIDs = changedPortionIDs(before, held)
	case !change.Changed:
		change.PortionIDs = t.fillingPortionIDs(c.Slot, cycleID)
	}
	changed := cmp.Or(logged, se.Deviation)
	// One changed for another keeps whether the one before awaited.
	if (!change.Changed || changed.AwaitsCycleID == 0) && t.reliesOn(change, cycleID, now) {
		if err := markAwaits(ctx, k.tx, changed.ID, cycleID); err != nil {
			return err
		}
	}
	if se.OpenCycleID == 0 && maps.Equal(before, held) && maps.Equal(stockHeld(t.kitchen.Ledger, now), stockHeld(after.Ledger, now)) {
		return nil
	}

	onUpcoming := upcoming != nil && se.OpenCycleID == upcoming.ID
	return k.endPlanningAfter(ctx, after, current, upcoming, onUpcoming, why)
}

// kitchenWithDeviationChange saves `c.Logged` in a row of its own, with a new id, which
// Undo relies on, and corrects a past Slot's Kitchen Ledger. Planning is its caller's. It
// reads only what no Deviation changes of `k.before`, so one read serves several changes.
func (k *kitchenChange) kitchenWithDeviationChange(ctx context.Context, c deviationOnSlot) (domain.KitchenNow, error) {
	tx, t, now := k.tx, k.before, k.now
	after, se, logged := t.kitchen, c.Status, c.Logged
	err := removeDeviation(ctx, tx, c.Slot, now)
	if err != nil {
		return after, err
	}
	if logged != nil {
		// Even just after its time, a Slot the kitchen hasn't been brought up to
		// is ahead.
		logged.LoggedAhead = !se.Passed || len(t.cycles) > 0 && c.Slot.At(t.kitchen.Times).After(t.kitchen.BroughtUpTo)
		if se.Deviation != nil {
			logged.LoggedAhead, logged.AwaitsCycleID = se.Deviation.LoggedAhead, se.Deviation.AwaitsCycleID
		}
		if logged.ID, err = saveDeviation(ctx, tx, *logged, now); err != nil {
			return after, err
		}
	}
	if se.Passed {
		if after.Ledger, err = k.correctLedger(ctx, c); err != nil {
			return after, err
		}
	}
	after.Deviations, err = LoadDeviations(ctx, tx, now.Location())
	return after, err
}

// correctLedger undoes the Movements of the Deviation standing, then writes those of the
// one logged, a swap's last, at the Slot's time. It is errSwapLotGone when the kitchen
// held none of `c.SwapLot` then.
func (k *kitchenChange) correctLedger(ctx context.Context, c deviationOnSlot) (domain.KitchenLedger, error) {
	standing, logged := c.Status.Deviation, c.Logged
	if standing != nil {
		err := k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			return w.Ledger.Undo(w.Portions, standing.ID), nil
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	if logged != nil {
		err := k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
			return w.Ledger.PutBackEaten(w.Portions, c.Slot, logged.ID), nil
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	if logged != nil && logged.Kind == domain.Swapped {
		if err := k.eatSwapped(ctx, c.Slot, *logged, c.SwapLot); err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	movements, err := ledger.LoadMovements(ctx, k.tx, k.now.Location())
	return domain.NewLedger(movements), err
}

// eatSwapped eats the swap's Stock Items or, with a `swapLot`, a Portion of it as the
// kitchen held it at the Slot's time and still does now, recorded as the one the swap
// ate: errSwapLotGone when it held none.
func (k *kitchenChange) eatSwapped(ctx context.Context, slot domain.Slot, logged domain.Deviation, swapLot *domain.LotKey) error {
	t, now := k.before, k.now
	times, err := profile.LoadSlotTimesChange(ctx, k.tx)
	if err != nil {
		return err
	}
	at := slot.At(times)
	var picked int64
	err = k.write(ctx, func(w kitchen.LedgerWrite) ([]domain.Movement, error) {
		l, portions := w.Ledger, w.Portions
		if swapLot == nil {
			return l.EatStock(at, slot, logged.SwapItems, logged.ID), nil
		}
		lot, ok := domain.LotOf(portions, l.SwappableAt(at, now), *swapLot)
		if !ok || lot.Count() == 0 {
			return nil, errSwapLotGone
		}
		m := l.EatSwapped(at, slot, lot, t.slotTimes(at), logged.ID)
		picked = m.PortionIDs[0]
		return []domain.Movement{m}, nil
	})
	if err != nil || picked == 0 {
		return err
	}
	return saveSwapPortion(ctx, k.tx, logged.ID, picked)
}

func stockHeld(l domain.KitchenLedger, at time.Time) map[domain.StockKey]domain.Quantity {
	held := map[domain.StockKey]domain.Quantity{}
	for key, item := range l.StockItemsAt(at) {
		if item.Held != 0 {
			held[key] = item.Held
		}
	}
	return held
}

func changedPortionIDs(before, after map[int64]domain.StorageLocation) []int64 {
	var ids []int64
	for id, location := range before {
		if after[id] != location {
			ids = append(ids, id)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (t timeline) planOf(cycleID int64) (p domain.Plan, ok bool) {
	i := slices.IndexFunc(t.kitchen.Cycles, func(c domain.PlannedCycle) bool { return c.Cycle.ID == cycleID })
	if i < 0 || !t.kitchen.Cycles[i].HasPlan {
		return p, false
	}
	return t.kitchen.Cycles[i].Plan, true
}

// fillingPortionIDs is none for a Portion not prepared yet.
func (t timeline) fillingPortionIDs(slot domain.Slot, cycleID int64) []int64 {
	plan, _ := t.planOf(cycleID)
	if id, ok := plan.FillingPortionID(slot, t.kitchen.PortionIDByPlannedID); ok {
		return []int64{id}
	}
	return nil
}

func (t timeline) reliesOn(change domain.DeviationChange, cycleID int64, now time.Time) bool {
	plan, ok := t.planOf(cycleID)
	return ok && plan.ReliesOn(change, t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now)
}

func (s *Service) mealOutStart(ctx context.Context, standing *domain.Deviation) (domain.Nutrition, error) {
	if standing != nil && standing.Kind == domain.MealOut {
		return standing.Nutrition.Nutrition, nil
	}
	p, err := s.profile.Profile(ctx)
	return p.MealOutEstimate, err
}

var ErrNoDeviation = errors.New("no such Deviation")

// DeviationOf finds a removed Deviation too.
func (s *Service) DeviationOf(ctx context.Context, id int64) (d domain.Deviation, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		found, err := loadDeviations(ctx, tx, s.clock.Now().Location(), `d.id = $1`, id)
		if err == nil && len(found) == 0 {
			return ErrNoDeviation
		}
		if err == nil {
			d = found[0]
		}
		return err
	})
	return d, err
}

// A discard or not prepared, logged, awaits a Plan Proposal of the current Cycle when its
// Plan relies on it. It is a change of now, as on the current Cycle (endPlanningAfter).
func (k *kitchenChange) noSlotDeviationChanged(ctx context.Context, deviationID int64, change domain.DeviationChange, why reportedChange) error {
	current, upcoming, err := loadOpenCycles(ctx, k.tx, k.now)
	if err != nil {
		return err
	}
	after, err := k.changedKitchen(ctx)
	if err != nil {
		return err
	}
	if current != nil && k.before.reliesOn(change, current.ID, k.now) {
		if err := markAwaits(ctx, k.tx, deviationID, current.ID); err != nil {
			return err
		}
	}
	return k.endPlanningAfter(ctx, after, current, upcoming, false, why)
}
