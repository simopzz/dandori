package domain

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DeviationKind is what a Deviation says happened, or will, at its Slot.
type DeviationKind string

// The kinds of Deviation: a Meal Out and a skip can be logged ahead, a swap only once its
// Slot has passed. A discard is of Portions held now, and not prepared of a Prep Session
// prepared, both on no Slot.
const (
	MealOut     DeviationKind = "meal_out"
	Skipped     DeviationKind = "skipped"
	Swapped     DeviationKind = "swapped"
	Discarded   DeviationKind = "discarded"
	NotPrepared DeviationKind = "not_prepared"
)

// Describe is `k` as the planner reads it.
func (k DeviationKind) Describe() string {
	if k == MealOut {
		return "Meal Out"
	}
	return string(k) // a plain English word
}

// Deviation is a reported difference from what Dandori takes to happen at a Slot. It
// belongs to its day and kind of Slot, not to a Cycle, but for a discard, of Portions,
// and not prepared, of a Prep Session, whose Slot is zero.
type Deviation struct {
	ID   int64
	Slot Slot
	Kind DeviationKind
	// DiscardedPortionIDs are the Portions a discard took.
	DiscardedPortionIDs []int64
	// PrepSessionID is the id of the Prep Session logged not prepared, 0 for
	// another kind.
	PrepSessionID int64
	// Nutrition is a Meal Out's values, as logged, or what a swap ate's, as it was
	// logged, with its floors: all Unknown for a skip.
	Nutrition NutritionWithFloors
	// SwapPortion is the Portion a swap ate, nil for one of Stock Items, and SwapItems
	// the Stock Items it ate as they are, in the order listed: each Ingredient's id, 0
	// once it is deleted, its name and its Unit, and the quantity. A swap ate one or the
	// other, never both.
	SwapPortion *Portion
	SwapItems   []RecipeIngredient
	// LoggedAhead is whether it was logged before its Slot passed, whatever it was
	// changed to since: what the Plan had there never happened, so removing it once the
	// Slot has passed would give nothing back.
	LoggedAhead bool
	// AwaitsCycleID is the id of the Cycle it awaits a Plan Proposal of, 0 for none.
	AwaitsCycleID int64
	// LoggedAt is when it was logged.
	LoggedAt time.Time
}

// OnSlot is whether `d` is on a Slot: neither a discard nor not prepared.
func (d Deviation) OnSlot() bool { return d.Kind != Discarded && d.Kind != NotPrepared }

// ReportsSame reports whether `d` and `e` report the same of their Slot: their kind and
// values. A swap is never taken to: which Portion it eats is picked as it is logged.
func (d Deviation) ReportsSame(e Deviation) bool {
	return d.Kind == e.Kind && d.Kind != Swapped && d.Nutrition == e.Nutrition
}

// Why a swap is refused.
const (
	// SwapsBoth is a swap for a Portion and Stock Items at once.
	SwapsBoth Problem = "swaps both"
	// NotHeldThen is a Portion Lot the kitchen didn't hold at the Slot's time.
	NotHeldThen Problem = "not held then"
)

// SwapLine is a line of Stock Items a swap ate, as typed: the id of an Ingredient, and
// how much of it.
type SwapLine struct{ IngredientID, Quantity string }

// Blank is whether `l` was left empty.
func (l SwapLine) Blank() bool {
	return strings.TrimSpace(l.IngredientID) == "" && strings.TrimSpace(l.Quantity) == ""
}

// SwapLineFields are the names of the fields of the `i`th line of Stock Items a swap ate:
// its Ingredient's and its quantity's.
func SwapLineFields(i int) (ing, qty string) {
	n := strconv.Itoa(i)
	return "ing_" + n, "qty_" + n
}

// ParseSwapItems reads the Stock Items a swap ate as `lines` give them, each an
// Ingredient of `known` and a quantity above nothing in its Unit, a blank line skipped,
// and why each field is refused, if any is, by its name (SwapLineFields): the first
// line's Ingredient for none at all.
func ParseSwapItems(known []Ingredient, lines []SwapLine) ([]RecipeIngredient, map[string]Problem) {
	problems := map[string]Problem{}
	var items []RecipeIngredient
	for i, l := range lines {
		if l.Blank() {
			continue
		}
		ing, qty := SwapLineFields(i)
		id, _ := strconv.ParseInt(strings.TrimSpace(l.IngredientID), 10, 64)
		k := slices.IndexFunc(known, func(in Ingredient) bool { return in.ID == id })
		switch {
		case k < 0:
			problems[ing] = Required
		case slices.ContainsFunc(items, func(ri RecipeIngredient) bool { return ri.Ingredient.ID == id }):
			problems[ing] = ListedTwice
		}
		unit := Grams
		if k >= 0 {
			unit = known[k].Unit
		}
		q, problem := ParseQuantity(unit, l.Quantity)
		if problem == "" && q == 0 {
			problem = NotAboveZero
		}
		if problem != "" {
			problems[qty] = problem
		}
		if k >= 0 {
			items = append(items, RecipeIngredient{Ingredient: known[k], Quantity: q})
		}
	}
	if len(items) == 0 && len(problems) == 0 {
		ing, _ := SwapLineFields(0)
		problems[ing] = Required
	}
	return items, problems
}

// SwapNutrition is what `items`, eaten as they are, count toward their day: each
// Ingredient's values for its quantity, a Staple's too, a floor where some don't know it.
func SwapNutrition(items []RecipeIngredient) NutritionWithFloors {
	return perPortion(items, 1)
}

// DeviationChange is a Deviation logged on its Slot, or one Removed from it, or one
// Changed for another, with the PortionIDs the kitchen knows the Portions by that it
// frees or takes: for one removed, the Portion its Slot gets back.
type DeviationChange struct {
	Slot             Slot
	Removed, Changed bool
	PortionIDs       []int64
}

// ReliesOn reports whether `p`, a Cycle's Plan without its Deviations laid over it,
// relies on `ch` at `now`, by `times`, so that `ch` awaits a Plan Proposal. It relies on
// one logged where it puts a Portion or prepares a Prep Session, on one removed whose
// Slot, still to come, it leaves empty, and on either when another Slot still to come
// needs one of its Portions, as FillingPortionID finds them with `portionIDByPlannedID`.
// One Changed for another empties the Slot as it did, so only its Portions count. For a
// closed Cycle's Slot, `p` is the current Cycle's Plan: only its Portions count. A
// discard, whose Slot is zero, is relied on only for its Portions, and its removal never:
// that gives the Plan back what the discard took.
func (p Plan) ReliesOn(ch DeviationChange, portionIDByPlannedID map[int64]int64, times SlotTimesByDay, now time.Time) bool {
	if ch.Slot.On.IsZero() && ch.Removed {
		return false
	}
	toCome := func(s Slot) bool { return s.At(times).After(now) }
	slots := p.PlannedSlots()
	filled := slices.ContainsFunc(slots, func(ps PlannedSlot) bool { return ps.Slot.Equal(ch.Slot) })
	prepares := slices.ContainsFunc(p.PrepSessions, func(ps PrepSession) bool { return ps.Slot.Equal(ch.Slot) })
	if !ch.Changed && (ch.Removed && !filled && toCome(ch.Slot) || !ch.Removed && (filled || prepares)) {
		return true
	}
	return slices.ContainsFunc(slots, func(ps PlannedSlot) bool {
		id, ok := p.FillingPortionID(ps.Slot, portionIDByPlannedID)
		return ok && !ps.Slot.Equal(ch.Slot) && toCome(ps.Slot) && slices.Contains(ch.PortionIDs, id)
	})
}

// NotPreparedOf is the one of `deviations` logging the Prep Session `prepSessionID` not
// prepared, nil when there's none.
func NotPreparedOf(deviations []Deviation, prepSessionID int64) *Deviation {
	if i := slices.IndexFunc(deviations, func(d Deviation) bool { return d.Kind == NotPrepared && d.PrepSessionID == prepSessionID }); i >= 0 {
		return &deviations[i]
	}
	return nil
}

// DeviationAt is the one of `deviations` on the Slot `s`, nil when there's none. A
// discard and not prepared are on none.
func DeviationAt(deviations []Deviation, s Slot) *Deviation {
	if i := slices.IndexFunc(deviations, func(e Deviation) bool { return e.OnSlot() && e.Slot.Equal(s) }); i >= 0 {
		return &deviations[i]
	}
	return nil
}

// WithDeviations is each of `plans`, in their order, with `deviations` laid over them
// all: a Slot with a Deviation is empty and the Prep Sessions at it are gone, so every
// Slot their other Portions filled, in whichever of `plans`, holds nothing. One already
// prepared, as `portionIDByPlannedID` gives its Portions, stays: the Deviation was logged
// after it, and each of its Planned Portions has the PortionID it was prepared as, but
// for one logged not prepared, which goes with every Portion it prepared. A Portion of a
// Prep Session that stays, which a Slot with a Deviation held, is Freed, and what a
// freezer split held for one gone is Unneeded. A Portion a swap ate, or a discard took,
// leaves the Slot it had too, Freed. `plans` are left as they were.
func WithDeviations(deviations []Deviation, portionIDByPlannedID map[int64]int64, plans ...Plan) []Plan {
	marked := func(s Slot) bool { return DeviationAt(deviations, s) != nil }
	swapped := map[int64]bool{} // the Portions swaps ate and discards took, by id
	for _, d := range deviations {
		if d.SwapPortion != nil {
			swapped[d.SwapPortion.ID] = true
		}
		for _, id := range d.DiscardedPortionIDs {
			swapped[id] = true
		}
	}
	goes := func(ps PrepSession) bool {
		return NotPreparedOf(deviations, ps.ID) != nil || marked(ps.Slot) && !slices.ContainsFunc(ps.Portions, func(pp PlannedPortion) bool {
			_, prepared := portionIDByPlannedID[pp.ID]
			return prepared
		})
	}
	gone := map[int64]bool{} // the Portions never prepared, by PlannedID, or by id once prepared
	for _, p := range plans {
		for _, ps := range p.PrepSessions {
			for _, pp := range ps.Portions {
				if pp.ID != 0 && goes(ps) {
					gone[PlannedID(pp.ID)] = true
					if id, ok := portionIDByPlannedID[pp.ID]; ok {
						gone[id] = true
					}
				}
			}
		}
	}
	out := make([]Plan, len(plans))
	for i, p := range plans {
		out[i].FreezerSplits = splitsWithDeviations(p, goes)
		for _, ps := range p.PrepSessions {
			if goes(ps) {
				continue
			}
			ps.Portions = slices.Clone(ps.Portions)
			for j, pp := range ps.Portions {
				ps.Portions[j].PortionID = portionIDByPlannedID[pp.ID]
				if pp.Slot != nil && (marked(*pp.Slot) || swapped[ps.Portions[j].PortionID]) {
					ps.Portions[j].Slot, ps.Portions[j].Freed = nil, true
				}
			}
			out[i].PrepSessions = append(out[i].PrepSessions, ps)
		}
		for _, up := range p.UnslottedPortions {
			if !marked(up.Slot) && !gone[up.PortionID] && !swapped[up.PortionID] {
				out[i].UnslottedPortions = append(out[i].UnslottedPortions, up)
			}
		}
	}
	return out
}

// splitsWithDeviations are `p`'s freezer splits, with how much of each is Unneeded once
// the Prep Sessions that `goes` says are gone. A split is taken to hold the Ingredient
// for the latest Prep Sessions needing it, the earlier ones using it fresh.
func splitsWithDeviations(p Plan, goes func(PrepSession) bool) []FreezerSplit {
	if !slices.ContainsFunc(p.PrepSessions, goes) {
		return p.FreezerSplits
	}
	latest := slices.Clone(p.PrepSessions)
	slices.SortStableFunc(latest, func(a, b PrepSession) int {
		switch {
		case b.Slot.Before(a.Slot):
			return -1
		case a.Slot.Before(b.Slot):
			return 1
		}
		return 0
	})
	splits := slices.Clone(p.FreezerSplits)
	for i := range splits {
		left := splits[i].Quantity
		for _, ps := range latest {
			held := min(left, neededBy([]PrepSession{ps}, splits[i].Ingredient.ID))
			left -= held
			if goes(ps) {
				splits[i].Unneeded += held
			}
		}
	}
	return splits
}

// DeviationDays is how many days back a Deviation can be logged after the fact, changed
// or removed.
const DeviationDays = 7

// TooOldForDeviation is whether `s` is of a day more than DeviationDays before `now`'s.
func (s Slot) TooOldForDeviation(now time.Time) bool {
	return DateOf(s.On).Before(DateOf(now).AddDate(0, 0, -DeviationDays))
}

// PutBackEaten is the Movements of the Deviation `deviationID`, logged after the fact on
// the Slot `s`: each Portion assumed eaten there held again where it was eaten from,
// dated as it was eaten. A Count of its Portion Lot since stands, so there the Movement
// changes nothing. `portions` tells which are alike.
func (l KitchenLedger) PutBackEaten(portions []Portion, s Slot, deviationID int64) []Movement {
	eaten := l.EatenPortionIDs(s)
	var written []Movement
	for i, m := range l.movements {
		if m.Cause != PortionEaten || !m.Assumed() || !m.Slot.Equal(s) || !eaten[m.PortionIDs[0]] {
			continue
		}
		back := Movement{At: m.At, StockKey: m.StockKey, PortionIDs: m.PortionIDs, Change: -m.Change, Cause: NotEaten, DeviationID: deviationID, Slot: s}
		if l.countedSince(portions, i, m.PortionIDs[0]) {
			back.Change = 0
		}
		written = append(written, back)
	}
	return written
}

// LedgerBeforeSwap is `l` as a swap logged on the Slot `s` in place of the Deviation
// `standingID`, 0 for none, finds the kitchen: `standingID`'s Movements undone and each
// Portion assumed eaten at `s` held again. `portions` tells which are alike.
func (l KitchenLedger) LedgerBeforeSwap(portions []Portion, s Slot, standingID int64) KitchenLedger {
	if standingID != 0 {
		l = l.withPast(l.Undo(portions, standingID))
	}
	return l.withPast(l.PutBackEaten(portions, s, 0))
}

// SwappableAt is where `l` holds each Portion a swap at `at` can eat, as of then: one
// held then that `l` still holds at `now`. One eaten at a later Slot, or gone otherwise
// since, was eaten once already.
func (l KitchenLedger) SwappableAt(at, now time.Time) map[int64]StorageLocation {
	held, still := l.PortionLocationsAt(at), l.PortionLocationsAt(now)
	maps.DeleteFunc(held, func(id int64, _ StorageLocation) bool {
		_, ok := still[id]
		return !ok
	})
	return held
}

// EatSwapped is the Movement of the Deviation `deviationID`, a swap at the Slot `s`,
// eating one Portion of `lot` at `at`, the Slot's time, as a Count down takes it: one
// without a Slot first, then the one with the latest, as `slotTimes` gives each one's
// next Slot after `at`. `lot` holds one at least.
func (l KitchenLedger) EatSwapped(at time.Time, s Slot, lot PortionLot, slotTimes map[int64]time.Time, deviationID int64) Movement {
	return Movement{
		At: at, StockKey: StockKey{Location: lot.Location}, PortionIDs: lot.takes(1, slotTimes),
		Change: -portionCount(1), Cause: PortionEaten, DeviationID: deviationID, Slot: s,
	}
}

// Discard is the one Movement of the Deviation `deviationID`, written at `now`, of `many`
// of `lot` discarded, with the User's `note`, taken as a Count down takes them: those
// without a Slot first, then the one with the latest, as `slotTimes` gives each one's
// next Slot. When CheckMove refuses it against what `lot` holds, `problem` says why and
// there is no discard.
func (l KitchenLedger) Discard(now time.Time, lot PortionLot, many Quantity, slotTimes map[int64]time.Time, deviationID int64, note string) (_ Movement, problem Problem) {
	if problem = CheckMove(lot.held(), many); problem != "" {
		return Movement{}, problem
	}
	return Movement{
		At: l.WriteAt(now), StockKey: StockKey{Location: lot.Location}, PortionIDs: lot.takes(int(many.Number()), slotTimes),
		Change: -many, Cause: PortionDiscarded, DeviationID: deviationID, Note: note,
	}, ""
}

// EatStock is the Movements of the Deviation `deviationID`, a swap at the Slot `s`,
// eating `items` as they are at `at`, the Slot's time: each Stock Item taken in the order
// a Prep Session uses them up, the freezer last, never more than the kitchen holds from
// `at` until a Count of it since. A Staple, which the kitchen doesn't keep, is taken
// from nowhere.
func (l KitchenLedger) EatStock(at time.Time, s Slot, items []RecipeIngredient, deviationID int64) []Movement {
	stock := l.lowestFrom(at)
	var eaten []Movement
	for _, ri := range items {
		if ri.Ingredient.Staple {
			continue
		}
		taken := usesFrom(stock, ri)
		need := ri.Quantity
		for _, t := range taken {
			need -= t.Quantity
		}
		frozen := StockKey{IngredientID: ri.Ingredient.ID, Location: Freezer}
		if q := take(stock, frozen, need); q > 0 {
			taken = append(taken, stockTaken{frozen, q})
		}
		for _, t := range taken {
			eaten = append(eaten, Movement{At: at, StockKey: t.Key, Change: -t.Quantity, Cause: PortionEaten, DeviationID: deviationID, Slot: s})
		}
	}
	return eaten
}

// lowestFrom is the least each Stock Item of `l` holds from `at` on, until a Count of it
// since, which stands whatever came before it: what can be taken from it at `at` without
// leaving it below nothing.
func (l KitchenLedger) lowestFrom(at time.Time) map[StockKey]Quantity {
	held := l.stock(at)
	lowest, counted := maps.Clone(held), map[StockKey]bool{}
	for _, m := range l.movements {
		if !m.At.After(at) || len(m.PortionIDs) > 0 {
			continue
		}
		keys := []StockKey{m.StockKey}
		if m.Cause.moves() {
			keys = append(keys, StockKey{IngredientID: m.StockKey.IngredientID, Location: m.To})
		}
		for _, key := range keys {
			if counted[key] {
				continue
			}
			if m.StockKey == key && m.Cause.StatesHeld() {
				counted[key] = true
				continue
			}
			held[key], _ = m.after(key, held[key])
			lowest[key] = min(lowest[key], held[key])
		}
	}
	return lowest
}

// withPast is `l` with `ms`, which may be dated before its latest Movement, each among
// those of its time after the ones there: as the Kitchen Ledger orders them once written.
func (l KitchenLedger) withPast(ms []Movement) KitchenLedger {
	out := slices.Clone(l.movements)
	for _, m := range ms {
		i := slices.IndexFunc(out, func(o Movement) bool { return o.At.After(m.At) })
		if i < 0 {
			i = len(out)
		}
		out = slices.Insert(out, i, m)
	}
	return NewLedger(out)
}

// Undo is the Movements removing the Deviation `deviationID`: the inverse of each of its
// own, dated as that is. A Count of the Portion Lot since stands, so there the Movement
// changes nothing, as one of a Stock Item since stands whatever came before it.
// `portions` tells which are alike.
func (l KitchenLedger) Undo(portions []Portion, deviationID int64) []Movement {
	var written []Movement
	for i, m := range l.movements {
		if m.DeviationID != deviationID || m.Cause == Undone {
			continue
		}
		inverse := m
		inverse.Change, inverse.Cause = -m.Change, Undone
		if len(m.PortionIDs) > 0 && l.countedSince(portions, i, m.PortionIDs[0]) {
			inverse.Change = 0
		}
		written = append(written, inverse)
	}
	return written
}

// countedSince is whether the Portion Lot of the Portion `id`, one of those the `i`th
// Movement of `l` lists, was counted after it, where that Portion was, or would have
// been, by then. `portions` holds every Portion `l` lists.
func (l KitchenLedger) countedSince(portions []Portion, i int, id int64) bool {
	location := l.movements[i].StockKey.Location
	portionOf := func(id int64) Portion {
		return portions[slices.IndexFunc(portions, func(p Portion) bool { return p.ID == id })]
	}
	for _, m := range l.movements[i+1:] {
		switch {
		case len(m.PortionIDs) == 0:
		case m.Cause.moves() && slices.Contains(m.PortionIDs, id):
			location = m.To
		case m.Cause == Counted && m.StockKey.Location == location && portionOf(id).alike(portionOf(m.PortionIDs[0])):
			return true
		}
	}
	return false
}

// SlotNutritionOf is what `deviations` count toward their days: each Meal Out its values,
// and each swap what it ate. A skipped Slot counts as nothing, so a day skipped whole
// eats 0, known, at each Slot. A discard counts toward no day.
func SlotNutritionOf(deviations []Deviation) []SlotNutrition {
	var out []SlotNutrition
	for _, d := range deviations {
		switch {
		case d.Kind == MealOut, d.Kind == Swapped:
			out = append(out, SlotNutrition{Slot: d.Slot, Nutrition: d.Nutrition})
		case d.Kind == Skipped && skippedWhole(deviations, d.Slot.On):
			none := Known(0)
			out = append(out, SlotNutrition{Slot: d.Slot, Nutrition: NutritionWithFloors{
				Nutrition: Nutrition{Kcal: none, Protein: none, Carbs: none, Fat: none, Fibre: none, Sugar: none},
			}})
		}
	}
	return out
}

// skippedWhole reports whether `deviations` skip every Slot of the day `on`.
func skippedWhole(deviations []Deviation, on time.Time) bool {
	return !slices.ContainsFunc(SlotKinds, func(k SlotKind) bool {
		d := DeviationAt(deviations, Slot{On: on, Kind: k})
		return d == nil || d.Kind != Skipped
	})
}

// PreparedBy is what `l` records the Prep Session `prepSessionID` prepared: its Slot, and
// the ids of its Portions, in the order prepared; `ok` is false when it records none.
func (l KitchenLedger) PreparedBy(prepSessionID int64) (s Slot, portionIDs []int64, ok bool) {
	for _, m := range l.movements {
		if m.Cause == Prepared && m.Assumed() && m.PrepSessionID == prepSessionID {
			s, ok = m.Slot, true
			portionIDs = append(portionIDs, m.PortionIDs...)
		}
	}
	return s, portionIDs, ok
}

// SlotsEating are the Slots at which `l` assumes one of `portionIDs` eaten, in the order
// eaten, but for those a Deviation standing there says weren't (EatenPortionIDs).
func (l KitchenLedger) SlotsEating(portionIDs []int64) []Slot {
	var slots []Slot
	for _, m := range l.movements {
		if m.Cause != PortionEaten || !m.Assumed() || !slices.ContainsFunc(m.PortionIDs, func(id int64) bool { return slices.Contains(portionIDs, id) }) {
			continue
		}
		if !slices.ContainsFunc(slots, m.Slot.Equal) && l.EatenPortionIDs(m.Slot)[m.PortionIDs[0]] {
			slots = append(slots, m.Slot)
		}
	}
	return slots
}

// NotPreparedMovements is the Movements of the Deviation `deviationID`, logging the Prep
// Session `prepSessionID` not prepared, each dated as what it corrects: the inverse of
// each Movement using up a Stock Item, given back to it, and, for each Portion it
// prepared, one taking it away, which changes nothing where a Count of its Portion Lot
// since stands. A Portion eaten at a Slot since is taken away all the same: the Deviation
// that Slot needs, written first, puts it back there, but once this takes it away before,
// that Slot finds it missing, and the put-back changes nothing (heldPortions.add).
// `portions` tells which are alike.
func (l KitchenLedger) NotPreparedMovements(portions []Portion, prepSessionID, deviationID int64) []Movement {
	var written []Movement
	for i, m := range l.movements {
		if m.PrepSessionID != prepSessionID || !m.Assumed() {
			continue
		}
		back := Movement{At: m.At, StockKey: m.StockKey, Cause: PortionNotPrepared, DeviationID: deviationID, Slot: m.Slot}
		switch m.Cause {
		case UsedUp:
			back.Change = -m.Change
			written = append(written, back)
		case Prepared:
			for _, id := range m.PortionIDs {
				one := back
				one.PortionIDs, one.Change = []int64{id}, -portionCount(1)
				if l.countedSince(portions, i, id) {
					one.Change = 0
				}
				written = append(written, one)
			}
		}
	}
	return written
}
