package domain

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

type DeviationKind string

// A Meal Out and a skip can be logged ahead, a swap only once its Slot has passed. A
// discard, of Portions held now, and not prepared, of a Prep Session prepared, are on
// no Slot.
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

// Deviation belongs to its day and kind of Slot, not to a Cycle. A discard's Slot is
// zero, as is that of one not prepared.
type Deviation struct {
	ID                  int64
	Slot                Slot
	Kind                DeviationKind
	DiscardedPortionIDs []int64
	// PrepSessionID is of the Prep Session logged not prepared, 0 for another kind.
	PrepSessionID int64
	// Nutrition is as logged: a Meal Out's values, or what a swap ate, all Unknown for
	// a skip.
	Nutrition NutritionWithFloors
	// A swap ate SwapPortion, or SwapItems as they are, never both. An Ingredient of
	// SwapItems deleted since has id 0.
	SwapPortion *Portion
	SwapItems   []RecipeIngredient
	// LoggedAhead is whether it was logged before its Slot passed, whatever it was
	// changed to since: what the Plan had there never happened, so removing it later
	// gives nothing back.
	LoggedAhead bool
	// AwaitsCycleID is the Cycle it awaits a Plan Proposal of, 0 for none.
	AwaitsCycleID int64
	LoggedAt      time.Time
}

func (d Deviation) OnSlot() bool { return d.Kind != Discarded && d.Kind != NotPrepared }

// ReportsSame is never true of a swap: which Portion it eats is picked as it is logged.
func (d Deviation) ReportsSame(e Deviation) bool {
	return d.Kind == e.Kind && d.Kind != Swapped && d.Nutrition == e.Nutrition
}

// Why a swap is refused.
const (
	SwapsBoth Problem = "swaps both"
	// NotHeldThen is a Portion Lot the kitchen didn't hold at the Slot's time.
	NotHeldThen Problem = "not held then"
)

type SwapLine struct{ IngredientID, Quantity string }

func (l SwapLine) Blank() bool {
	return strings.TrimSpace(l.IngredientID) == "" && strings.TrimSpace(l.Quantity) == ""
}

func SwapLineFields(i int) (ing, qty string) {
	n := strconv.Itoa(i)
	return "ing_" + n, "qty_" + n
}

// ParseSwapItems skips a blank line, and gives why each field is refused by its name
// (SwapLineFields): the first line's Ingredient when there is no line at all.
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

// SwapNutrition counts a Staple's values too.
func SwapNutrition(items []RecipeIngredient) NutritionWithFloors {
	return perPortion(items, 1)
}

// DeviationChange is a Deviation logged on Slot, one Removed from it, or one Changed for
// another. PortionIDs, by the kitchen's ids, are the Portions it frees or takes: for one
// Removed, the Portion its Slot gets back.
type DeviationChange struct {
	Slot             Slot
	Removed, Changed bool
	PortionIDs       []int64
}

// ReliesOn reports whether `p`, a Cycle's Plan without its Deviations laid over it,
// relies on `ch` at `now`, so that `ch` awaits a Plan Proposal. For a closed Cycle's
// Slot, `p` is the current Cycle's Plan: only `ch`'s Portions count.
func (p Plan) ReliesOn(ch DeviationChange, portionIDByPlannedID map[int64]int64, times SlotTimesByDay, now time.Time) bool {
	// Removing a discard, or one not prepared, gives the Plan back what it took.
	if ch.Slot.On.IsZero() && ch.Removed {
		return false
	}
	toCome := func(s Slot) bool { return s.At(times).After(now) }
	slots := p.PlannedSlots()
	filled := slices.ContainsFunc(slots, func(ps PlannedSlot) bool { return ps.Slot.Equal(ch.Slot) })
	prepares := slices.ContainsFunc(p.PrepSessions, func(ps PrepSession) bool { return ps.Slot.Equal(ch.Slot) })
	// One Changed for another empties the Slot as it did, so only its Portions count.
	if !ch.Changed && (ch.Removed && !filled && toCome(ch.Slot) || !ch.Removed && (filled || prepares)) {
		return true
	}
	return slices.ContainsFunc(slots, func(ps PlannedSlot) bool {
		id, ok := p.FillingPortionID(ps.Slot, portionIDByPlannedID)
		return ok && !ps.Slot.Equal(ch.Slot) && toCome(ps.Slot) && slices.Contains(ch.PortionIDs, id)
	})
}

func NotPreparedOf(deviations []Deviation, prepSessionID int64) *Deviation {
	if i := slices.IndexFunc(deviations, func(d Deviation) bool { return d.Kind == NotPrepared && d.PrepSessionID == prepSessionID }); i >= 0 {
		return &deviations[i]
	}
	return nil
}

func DeviationAt(deviations []Deviation, s Slot) *Deviation {
	if i := slices.IndexFunc(deviations, func(e Deviation) bool { return e.OnSlot() && e.Slot.Equal(s) }); i >= 0 {
		return &deviations[i]
	}
	return nil
}

// WithDeviations lays `deviations` over `plans` together: a Slot with one is empty and
// the Prep Sessions at it not yet prepared are gone, so every Slot their Portions filled,
// in whichever of `plans`, holds nothing. A Portion swapped or discarded leaves its Slot
// too. It sets each Planned Portion's PortionID and Freed, and leaves `plans` as
// they were.
func WithDeviations(deviations []Deviation, portionIDByPlannedID map[int64]int64, plans ...Plan) []Plan {
	marked := func(s Slot) bool { return DeviationAt(deviations, s) != nil }
	swapped := map[int64]bool{} // the Portions swaps ate and discards took, by id and by PlannedID
	for _, d := range deviations {
		if d.SwapPortion != nil {
			swapped[d.SwapPortion.ID] = true
		}
		for _, id := range d.DiscardedPortionIDs {
			swapped[id] = true
		}
	}
	for plannedID, id := range portionIDByPlannedID {
		if swapped[id] {
			swapped[PlannedID(plannedID)] = true
		}
	}
	// A Prep Session already prepared stays, the Deviation on its Slot logged after it,
	// unless one logs it not prepared.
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

// splitsWithDeviations are `p`'s freezer splits once the Prep Sessions `goes` says are
// gone. A split is taken to hold the Ingredient for the latest Prep Sessions needing it,
// the earlier ones using it fresh.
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

// DeviationDays is how many days back a Deviation can be logged, changed or removed.
const DeviationDays = 7

func (s Slot) TooOldForDeviation(now time.Time) bool {
	return DateOf(s.On).Before(DateOf(now).AddDate(0, 0, -DeviationDays))
}

// PutBackEaten holds again, where and when it was eaten, each Portion assumed eaten at
// `s`, as the Movements of the Deviation `deviationID`. A Count of its Portion Lot since
// stands, so there the Movement changes nothing. `portions` holds every Portion
// `l` lists.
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

// LedgerBeforeSwap is `l` as a swap logged on `s` finds the kitchen: the Movements of the
// Deviation `standingID`, 0 for none, undone, and each Portion assumed eaten at `s` held
// again. `portions` holds every Portion `l` lists.
func (l KitchenLedger) LedgerBeforeSwap(portions []Portion, s Slot, standingID int64) KitchenLedger {
	if standingID != 0 {
		l = l.withPast(l.Undo(portions, standingID))
	}
	return l.withPast(l.PutBackEaten(portions, s, 0))
}

// SwappableAt is where each Portion a swap at `at` can eat was then: one that `l` still
// holds at `now`. One gone since was eaten once already.
func (l KitchenLedger) SwappableAt(at, now time.Time) map[int64]StorageLocation {
	held, still := l.PortionLocationsAt(at), l.PortionLocationsAt(now)
	maps.DeleteFunc(held, func(id int64, _ StorageLocation) bool {
		_, ok := still[id]
		return !ok
	})
	return held
}

// EatSwapped eats one Portion of `lot` at `at`, the Slot's time, picked as a Count down
// picks it (takes) by `slotTimes`, each one's next Slot after `at`. `lot` holds one
// at least.
func (l KitchenLedger) EatSwapped(at time.Time, s Slot, lot PortionLot, slotTimes map[int64]time.Time, deviationID int64) Movement {
	return Movement{
		At: at, StockKey: StockKey{Location: lot.Location}, PortionIDs: lot.takes(1, slotTimes),
		Change: -portionCount(1), Cause: PortionEaten, DeviationID: deviationID, Slot: s,
	}
}

// Discard picks `many` of `lot` as a Count down does (takes). When CheckMove refuses,
// `problem` says why and there is no discard.
func (l KitchenLedger) Discard(now time.Time, lot PortionLot, many Quantity, slotTimes map[int64]time.Time, deviationID int64, note string) (_ Movement, problem Problem) {
	if problem = CheckMove(lot.held(), many); problem != "" {
		return Movement{}, problem
	}
	return Movement{
		At: l.writeAt(now), StockKey: StockKey{Location: lot.Location}, PortionIDs: lot.takes(int(many.Number()), slotTimes),
		Change: -many, Cause: PortionDiscarded, DeviationID: deviationID, Note: note,
	}, ""
}

// EatStock eats `items` at `at`, the Slot's time, the freezer last, never more than the
// kitchen holds from `at` until a Count of it since.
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

// lowestFrom is the least each Stock Item holds from `at` until a Count of it since,
// which stands whatever came before: what can be taken at `at` without leaving it
// below nothing.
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

// withPast is `l` with `ms`, which may be dated before its latest Movement, each after
// those there of its time: as the Kitchen Ledger orders them once written.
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

// Undo is the inverse of each Movement of the Deviation `deviationID`, dated as that is.
// `portions` holds every Portion `l` lists.
func (l KitchenLedger) Undo(portions []Portion, deviationID int64) []Movement {
	var written []Movement
	for i, m := range l.movements {
		if m.DeviationID != deviationID || m.Cause == Undone {
			continue
		}
		inverse := m
		inverse.Change, inverse.Cause = -m.Change, Undone
		// A Count since stands. One of a Stock Item does by itself: it sets what is held.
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

// SlotNutritionOf counts a skipped Slot as nothing, but as 0, known, on a day
// skipped whole.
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

func skippedWhole(deviations []Deviation, on time.Time) bool {
	return !slices.ContainsFunc(SlotKinds, func(k SlotKind) bool {
		d := DeviationAt(deviations, Slot{On: on, Kind: k})
		return d == nil || d.Kind != Skipped
	})
}

func (l KitchenLedger) PreparedBy(prepSessionID int64) (s Slot, portionIDs []int64, ok bool) {
	for _, m := range l.movements {
		if m.Cause == Prepared && m.Assumed() && m.PrepSessionID == prepSessionID {
			s, ok = m.Slot, true
			portionIDs = append(portionIDs, m.PortionIDs...)
		}
	}
	return s, portionIDs, ok
}

// SlotsEating are in the order eaten, without those where a Deviation standing says the
// Portion wasn't eaten.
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

// NotPreparedMovements gives back the Stock Items the Prep Session `prepSessionID` used
// up and takes away each Portion it prepared, each Movement dated as what it corrects.
// `portions` holds every Portion `l` lists.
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
		// A Portion eaten at a Slot since is taken away all the same: that Slot's
		// Deviation, written first, puts it back, but this, dated before, then makes that
		// change nothing (heldPortions.add).
		case Prepared:
			for _, id := range m.PortionIDs {
				one := back
				one.PortionIDs, one.Change = []int64{id}, -portionCount(1)
				// A Count of its Portion Lot since stands.
				if l.countedSince(portions, i, id) {
					one.Change = 0
				}
				written = append(written, one)
			}
		}
	}
	return written
}
