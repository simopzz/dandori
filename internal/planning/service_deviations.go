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
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

var (
	// ErrSlotTooOld is logging, changing or removing a Deviation on a Slot of more than
	// domain.DeviationDays ago.
	ErrSlotTooOld = errors.New("the Slot is too old")
	// ErrLoggedAhead is removing a Deviation logged ahead once its Slot has passed: it
	// stands as what happened, and can only be changed.
	ErrLoggedAhead = errors.New("the Deviation was logged ahead, and its Slot has passed")
	// ErrChangedSince is removing a Deviation that no longer stands, as Undo on the
	// Notice that confirmed it does once it is changed or removed: nothing is removed.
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

// DeviationStatus is how a Slot stands for logging a Deviation on it: ahead on one of an
// open Cycle, and after the fact on any of the last domain.DeviationDays.
type DeviationStatus struct {
	// Deviation is the one standing on the Slot, nil when none is.
	Deviation *domain.Deviation
	// Passed is whether the Slot's time has passed, and TooOld whether that was more than
	// domain.DeviationDays ago.
	Passed, TooOld bool
	// OpenCycleID is the id of the current or upcoming Cycle the Slot is one of, 0
	// for none.
	OpenCycleID int64
}

// RefusalToLog is why no Deviation can be logged on the Slot, or the one standing
// changed: ErrSlotTooOld or ErrOutsideOpenCycle, or nil when one can.
func (s DeviationStatus) RefusalToLog() error {
	switch {
	case s.TooOld:
		return ErrSlotTooOld
	case !s.Passed && s.OpenCycleID == 0:
		return ErrOutsideOpenCycle
	}
	return nil
}

// RefusalToRemove is why the Deviation standing on the Slot can't be removed:
// ErrSlotTooOld or ErrLoggedAhead, or nil when it can, or none stands.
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

// Removable is whether a Deviation stands on the Slot and can be removed.
func (s DeviationStatus) Removable() bool {
	return s.Deviation != nil && s.RefusalToRemove() == nil
}

// Opens is whether the Slot's row opens its sheet: a Deviation can be logged on it, or
// the one standing removed.
func (s DeviationStatus) Opens() bool {
	return s.RefusalToLog() == nil || s.Removable()
}

// deviationStatusOf is how `slot` stands at `now` with the User's `cycles`, by `times`,
// and their `deviations` standing.
func deviationStatusOf(slot domain.Slot, deviations []domain.Deviation, cycles []domain.Cycle, times domain.SlotTimesByDay, now time.Time) DeviationStatus {
	s := DeviationStatus{Deviation: domain.DeviationAt(deviations, slot), Passed: !slot.At(times).After(now), TooOld: slot.TooOldForDeviation(now)}
	for i, status := range domain.CycleStatuses(cycles, now) {
		if status != domain.Closed && slices.ContainsFunc(cycles[i].Slots(times), slot.Equal) {
			s.OpenCycleID = cycles[i].ID
		}
	}
	return s
}

// DeviationStatusAt is how `slot` stands at `now` for the signed-in User.
func (s *Service) DeviationStatusAt(ctx context.Context, slot domain.Slot, now time.Time) (se DeviationStatus, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		se, err = loadDeviationStatus(ctx, tx, slot, now)
		return err
	})
	return se, err
}

// loadDeviationStatus is how `slot` stands at `now` for the signed-in User, read in `q`.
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

// EndedPlanning is what of planning a Deviation logged, changed or removed ended.
type EndedPlanning string

const (
	// NothingEnded is a Deviation that ended nothing.
	NothingEnded EndedPlanning = ""
	// EndedProposal is the pending Plan Proposal replaced.
	EndedProposal EndedPlanning = "proposal replaced"
	// EndedRun is the planning Run going cancelled.
	EndedRun EndedPlanning = "run cancelled"
)

// LogDeviation logs a Deviation of `kind` on the signed-in User's Slot `slot`, ahead or
// after the fact, in place of the one standing on it, if any: a Meal Out with its values
// as `typed`, by field. It is what that `ended` (saveDeviationChange); one the same as
// the one standing changes nothing. With a value refused, it logs nothing and is the
// problem with each. It is ErrSlotTooOld or ErrOutsideOpenCycle when none can be logged
// on `slot`.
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

// LogSwap logs the signed-in User's past Slot `slot` swapped, in place of the Deviation
// standing on it, if any: for one Portion of the Portion Lot `lot`, or, when nil, for the
// Stock Items `lines` list (domain.ParseSwapItems), never both. The Portion is picked as
// the kitchen is held (correctLedger). It is what that `ended` (saveDeviationChange).
// With a value refused, or the Lot no longer held at the Slot's time, it logs nothing and
// is the problem with each. It is ErrSlotTooOld or ErrSwapAhead when no swap can be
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

// wholeNutrition is `n` with each value known rounded to a whole number, as a Deviation
// keeps it.
func wholeNutrition(n domain.Nutrition) domain.Nutrition {
	whole := func(a domain.Amount) domain.Amount {
		if !a.Known {
			return a
		}
		return domain.Known(math.Round(a.Value))
	}
	return domain.Nutrition{Kcal: whole(n.Kcal), Protein: whole(n.Protein), Carbs: whole(n.Carbs), Fat: whole(n.Fat), Fibre: whole(n.Fibre), Sugar: whole(n.Sugar)}
}

// SwapChoices is what a swap on the signed-in User's Slot `slot` can pick from: the
// Portion Lots the kitchen held at its time and still holds, once the Deviation standing
// on it is undone and the Portion assumed eaten there held again
// (domain.KitchenLedger.SwappableAt), and the User's Ingredients, in name order.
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

// RemoveDeviation removes the Deviation standing on the signed-in User's Slot `slot`, if
// any, giving the Slot back to the Plan, and is what that ended (saveDeviationChange). It
// is ErrSlotTooOld or ErrLoggedAhead when it can't be.
func (s *Service) RemoveDeviation(ctx context.Context, slot domain.Slot) (EndedPlanning, error) {
	return s.removeDeviation(ctx, slot, func(DeviationStatus) error { return nil })
}

// UndoDeviation is RemoveDeviation of the Deviation with the id `deviationID` only, as
// Undo on the Notice that confirmed it: ErrChangedSince, removing nothing, once it no
// longer stands on `slot`. It relies on every Deviation logged, changed or removed having
// a row of its own, so a changed one has a new id (saveDeviationChange).
func (s *Service) UndoDeviation(ctx context.Context, slot domain.Slot, deviationID int64) (EndedPlanning, error) {
	return s.removeDeviation(ctx, slot, func(se DeviationStatus) error {
		if se.Deviation == nil || se.Deviation.ID != deviationID {
			return ErrChangedSince
		}
		return nil
	})
}

// removeDeviation removes the Deviation standing on `slot`, if any, unless `refusal` of
// how the Slot stands refuses it, and is what that ended.
func (s *Service) removeDeviation(ctx context.Context, slot domain.Slot, refusal func(DeviationStatus) error) (EndedPlanning, error) {
	return s.changeDeviation(ctx, slot, nil, func(se DeviationStatus) (*domain.Deviation, bool, error) {
		if err := refusal(se); err != nil {
			return nil, false, err
		}
		return nil, se.Deviation != nil, se.RefusalToRemove()
	})
}

// changeDeviation changes the Deviation of the signed-in User's Slot `slot` as `change`
// says of how the Slot stands: to the one `logged`, a swap for a Portion of `swapLot`
// unless nil, or none when nil, unless it `changes` nothing. It is what that `ended`,
// whose Run it stops.
func (s *Service) changeDeviation(ctx context.Context, slot domain.Slot, swapLot *domain.LotKey, change func(DeviationStatus) (logged *domain.Deviation, changes bool, err error)) (ended EndedPlanning, err error) {
	stop := func(context.Context) {}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		// Read under the lock: the kitchen may have been brought past the Slot meanwhile.
		now := s.clock.Now()
		se, err := loadDeviationStatus(ctx, tx, slot, now)
		if err != nil {
			return err
		}
		logged, changes, err := change(se)
		if err != nil || !changes {
			return err
		}
		ended, stop, err = s.saveDeviationChange(ctx, tx, deviationOnSlot{slot, se, logged, swapLot}, now)
		return err
	})
	if err != nil {
		return NothingEnded, err
	}
	stop(ctx)
	return ended, nil
}

// deviationOnSlot is a change of the Deviation on `Slot`: the one `Logged`, or none when
// nil, in place of the one standing as `Status` gives it, a swap eating a Portion of
// `SwapLot` unless nil.
type deviationOnSlot struct {
	Slot    domain.Slot
	Status  DeviationStatus
	Logged  *domain.Deviation
	SwapLot *domain.LotKey
}

// saveDeviationChange saves `c` in `tx` at `now`, as kitchenWithDeviationChange does, and
// decides planning on it. The change awaits a Plan Proposal of the Slot's Cycle, the
// current one for a past Slot of no open Cycle, when its Plan relied on it; one Deviation
// changed for another awaits one if that did, as both empty the Slot, or if what it
// changes of the kitchen takes a Portion the Plan needs. On the current Cycle it ends
// what is pending or going for either Cycle, and leaves the upcoming Plan needing a new
// Plan Proposal when it changes what carries over; on the upcoming one it ends only that
// Cycle's. On a past Slot of no open Cycle it does as on the current one, but only when
// it changes what the kitchen holds. It is what it `ended`, and what stops the Run it
// cancelled: call `stop` only once `tx` has committed.
func (s *Service) saveDeviationChange(ctx context.Context, tx pgx.Tx, c deviationOnSlot, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	t, err := loadTimeline(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	se, logged := c.Status, c.Logged
	cycleID := se.OpenCycleID
	if cycleID == 0 && se.Passed && current != nil {
		cycleID = current.ID
	}
	after, err := kitchenWithDeviationChange(ctx, tx, t, c, now)
	if err != nil {
		return ended, stop, err
	}
	why := deviationCause{Slot: c.Slot, Removed: logged == nil}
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
		if err := markAwaits(ctx, tx, changed.ID, cycleID); err != nil {
			return ended, stop, err
		}
	}
	if se.OpenCycleID == 0 && maps.Equal(before, held) && maps.Equal(stockHeld(t.kitchen.Ledger, now), stockHeld(after.Ledger, now)) {
		return ended, stop, nil
	}

	onUpcoming := upcoming != nil && se.OpenCycleID == upcoming.ID
	return s.endPlanningAfter(ctx, tx, t, after, current, upcoming, onUpcoming, why, now)
}

// kitchenWithDeviationChange is the Kitchen of `t` once `c` is saved in `tx` at `now`:
// `c.Logged` in a row of its own, with a new id, which Undo relies on (UndoDeviation),
// and the Kitchen Ledger of a past Slot corrected (correctLedger). It decides nothing of
// planning, which is its caller's to decide. Of `t` it reads only what no Deviation
// changes, the Cycles and how far the kitchen was brought, so one read before several
// changes serves them all.
func kitchenWithDeviationChange(ctx context.Context, tx pgx.Tx, t timeline, c deviationOnSlot, now time.Time) (domain.KitchenNow, error) {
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
		if after.Ledger, err = correctLedger(ctx, tx, t, c, now); err != nil {
			return after, err
		}
	}
	after.Deviations, err = LoadDeviations(ctx, tx, now.Location())
	return after, err
}

// endPlanningAfter ends what of planning a Deviation `why` logged, changed or removed in
// `tx` at `now` ends, `t` the timeline before it and `after` the Kitchen with it, and
// `current` and `upcoming` the open Cycles, each nil for none. On the upcoming Cycle,
// `onUpcoming`, it ends only that Cycle's pending Plan Proposal or planning Run going;
// otherwise either Cycle's, and leaves the upcoming Plan needing a new Plan Proposal when
// it changes what carries over. It is what it `ended`, and what stops the Run it
// cancelled: call `stop` only once `tx` has committed.
func (s *Service) endPlanningAfter(ctx context.Context, tx pgx.Tx, t timeline, after domain.KitchenNow, current, upcoming *domain.Cycle, onUpcoming bool, why deviationCause, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	var ends []*domain.Cycle
	if !onUpcoming {
		ends = append(ends, current)
		if upcoming != nil && domain.CarryOverChanges(t.kitchen, after, upcoming.ID) {
			if err := markNeedsProposal(ctx, tx, upcoming.ID, now); err != nil {
				return ended, stop, err
			}
		}
	}
	for _, c := range append(ends, upcoming) {
		if c == nil {
			continue
		}
		endedHere, stopRun, err := s.endPlanning(ctx, tx, c.ID, endCause{Deviation: &why}, now)
		if err != nil {
			return ended, stop, err
		}
		if endedHere != NothingEnded { // at most one is pending or going across all Cycles
			ended, stop = endedHere, stopRun
		}
	}
	return ended, stop, nil
}

// correctLedger writes to the Kitchen Ledger, in `tx`, what `c` corrects of its past Slot
// of `t`: the Movements undoing the standing Deviation's, then those of the one logged, a
// swap's last, at the Slot's time. A swap for a Portion eats one of `c.SwapLot`, as the
// kitchen held it then, which it records; it is errSwapLotGone when the kitchen held
// none. It is the Kitchen Ledger after them.
func correctLedger(ctx context.Context, tx pgx.Tx, t timeline, c deviationOnSlot, now time.Time) (domain.KitchenLedger, error) {
	standing, logged := c.Status.Deviation, c.Logged
	// The Portions are read with the kitchen held: a Count may have just added some.
	write := func(written func(domain.KitchenLedger, []domain.Portion) ([]domain.Movement, error)) error {
		return ledger.Write(ctx, tx, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			portions, err := ledger.LoadPortions(ctx, tx)
			if err != nil {
				return nil, err
			}
			return written(l, portions)
		})
	}
	if standing != nil {
		err := write(func(l domain.KitchenLedger, portions []domain.Portion) ([]domain.Movement, error) {
			return l.Undo(portions, standing.ID), nil
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	if logged != nil {
		err := write(func(l domain.KitchenLedger, portions []domain.Portion) ([]domain.Movement, error) {
			return l.PutBackEaten(portions, c.Slot, logged.ID), nil
		})
		if err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	if logged != nil && logged.Kind == domain.Swapped {
		if err := eatSwapped(ctx, tx, t, c.Slot, *logged, c.SwapLot, now, write); err != nil {
			return domain.KitchenLedger{}, err
		}
	}
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	return domain.NewLedger(movements), err
}

// eatSwapped writes, through `write`, what the swap `logged` on the Slot `slot` of `t`
// ate at the Slot's time: its Stock Items, or one Portion of `swapLot` as the kitchen
// held it then and still does at `now`, which it records in `tx` as the one the swap ate.
// It is errSwapLotGone when the kitchen held none of `swapLot`.
func eatSwapped(ctx context.Context, tx pgx.Tx, t timeline, slot domain.Slot, logged domain.Deviation, swapLot *domain.LotKey, now time.Time, write func(func(domain.KitchenLedger, []domain.Portion) ([]domain.Movement, error)) error) error {
	times, err := profile.LoadSlotTimesChange(ctx, tx)
	if err != nil {
		return err
	}
	at := slot.At(times)
	var picked int64
	err = write(func(l domain.KitchenLedger, portions []domain.Portion) ([]domain.Movement, error) {
		if swapLot == nil {
			return l.EatStock(at, slot, logged.SwapItems, logged.ID), nil
		}
		lot, ok := domain.LotOf(portions, l.SwappableAt(at, now), *swapLot)
		if !ok || lot.Count() == 0 {
			return nil, errSwapLotGone
		}
		slotTimes := map[int64]time.Time{}
		if len(t.cycles) > 0 {
			for id, next := range t.forecast().Plan().NextSlotByPortionID(t.kitchen.PortionIDByPlannedID, times, at) {
				slotTimes[id] = next.At(times)
			}
		}
		m := l.EatSwapped(at, slot, lot, slotTimes, logged.ID)
		picked = m.PortionIDs[0]
		return []domain.Movement{m}, nil
	})
	if err != nil || picked == 0 {
		return err
	}
	return saveSwapPortion(ctx, tx, logged.ID, picked)
}

// stockHeld is what each Stock Item of `l` holds at `at`.
func stockHeld(l domain.KitchenLedger, at time.Time) map[domain.StockKey]domain.Quantity {
	held := map[domain.StockKey]domain.Quantity{}
	for key, item := range l.StockItemsAt(at) {
		if item.Held != 0 {
			held[key] = item.Held
		}
	}
	return held
}

// changedPortionIDs are the ids of the Portions held in `before` or `after` alone, or not
// in the same Storage Location.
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

// planOf is the Plan of the open Cycle `cycleID` on `t`, `ok` false when it has none.
func (t timeline) planOf(cycleID int64) (p domain.Plan, ok bool) {
	i := slices.IndexFunc(t.kitchen.Cycles, func(c domain.PlannedCycle) bool { return c.Cycle.ID == cycleID })
	if i < 0 || !t.kitchen.Cycles[i].HasPlan {
		return p, false
	}
	return t.kitchen.Cycles[i].Plan, true
}

// fillingPortionIDs is the id of the Portion the Plan of the open Cycle `cycleID` on `t`
// puts in `slot`, none when it puts none there or it isn't prepared yet.
func (t timeline) fillingPortionIDs(slot domain.Slot, cycleID int64) []int64 {
	plan, _ := t.planOf(cycleID)
	if id, ok := plan.FillingPortionID(slot, t.kitchen.PortionIDByPlannedID); ok {
		return []int64{id}
	}
	return nil
}

// reliesOn reports whether the Plan of the open Cycle `cycleID` on `t`, if it has one,
// relies on `change` at `now`.
func (t timeline) reliesOn(change domain.DeviationChange, cycleID int64, now time.Time) bool {
	plan, ok := t.planOf(cycleID)
	return ok && plan.ReliesOn(change, t.kitchen.PortionIDByPlannedID, t.kitchen.Times, now)
}

// endPlanning cancels the planning Run going for the Cycle `cycleID` and replaces its
// pending Plan Proposal, in `tx` at `now`, as `why` says, and is which it `ended`. Call
// `stop` only once `tx` has committed. The Run goes first: one succeeding meanwhile has
// then stored its Plan Proposal, to be replaced, or never will.
func (s *Service) endPlanning(ctx context.Context, tx pgx.Tx, cycleID int64, why endCause, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	runID, err := goingRunID(ctx, tx, cycleID)
	if err != nil {
		return ended, nil, err
	}
	if stop, err = s.cancelGoingRun(ctx, tx, cycleID, why); err != nil {
		return ended, nil, err
	}
	replaced, err := endPendingProposal(ctx, tx, cycleID, domain.Replaced, why, now)
	switch {
	case replaced:
		ended = EndedProposal
	case runID != 0:
		ended = EndedRun
	}
	return ended, stop, err
}

// mealOutStart is the values logging a Meal Out starts from, with `standing` the
// Deviation on its Slot, nil for none: that one's when it is a Meal Out, else the
// Profile's estimate.
func (s *Service) mealOutStart(ctx context.Context, standing *domain.Deviation) (domain.Nutrition, error) {
	if standing != nil && standing.Kind == domain.MealOut {
		return standing.Nutrition.Nutrition, nil
	}
	p, err := s.profile.Profile(ctx)
	return p.MealOutEstimate, err
}

// ErrNoDeviation is a Deviation the signed-in User has none of.
var ErrNoDeviation = errors.New("no such Deviation")

// DeviationOf is the signed-in User's Deviation `id`, removed or not, or ErrNoDeviation.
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

// noSlotDeviationChanged is what the Deviation `deviationID` on no Slot, a discard or not
// prepared, logged in `tx` at `now`, or removed, as `change` says, does to planning, `t`
// the timeline before it and `why` how it is named. Logged, it awaits a Plan Proposal of
// the current Cycle when its Plan relies on it, as it does when it takes a Portion a Slot
// still to come needs. It is a change of now, as on the current Cycle (endPlanningAfter).
func (s *Service) noSlotDeviationChanged(ctx context.Context, tx pgx.Tx, t timeline, deviationID int64, change domain.DeviationChange, why deviationCause, now time.Time) (ended EndedPlanning, stop func(context.Context), err error) {
	stop = func(context.Context) {}
	current, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return ended, stop, err
	}
	after := t.kitchen
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	if err != nil {
		return ended, stop, err
	}
	after.Ledger = domain.NewLedger(movements)
	if after.Deviations, err = LoadDeviations(ctx, tx, now.Location()); err != nil {
		return ended, stop, err
	}
	if current != nil && t.reliesOn(change, current.ID, now) {
		if err := markAwaits(ctx, tx, deviationID, current.ID); err != nil {
			return ended, stop, err
		}
	}
	return s.endPlanningAfter(ctx, tx, t, after, current, upcoming, false, why, now)
}
