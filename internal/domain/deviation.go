package domain

import (
	"slices"
	"time"
)

// DeviationKind is what a Deviation says happened, or will, at its Slot.
type DeviationKind string

// The kinds of Deviation that can be logged ahead.
const (
	MealOut DeviationKind = "meal_out"
	Skipped DeviationKind = "skipped"
)

// Describe is `k` as the planner reads it.
func (k DeviationKind) Describe() string {
	if k == MealOut {
		return "Meal Out"
	}
	return string(k) // a plain English word
}

// Deviation is a reported difference from what Dandori takes to happen at a Slot. It
// belongs to its day and kind of Slot, not to a Cycle.
type Deviation struct {
	ID   int64
	Slot Slot
	Kind DeviationKind
	// Nutrition is a Meal Out's values, as logged: all Unknown for any other kind.
	Nutrition Nutrition
	// LoggedAhead is whether it was logged before its Slot passed, whatever it was
	// changed to since: what the Plan had there never happened, so removing it once the
	// Slot has passed would give nothing back.
	LoggedAhead bool
	// AwaitsCycleID is the id of the Cycle it awaits a Plan Proposal of, 0 for none.
	AwaitsCycleID int64
}

// ReportsSame reports whether `d` and `e` report the same of their Slot: their kind
// and values.
func (d Deviation) ReportsSame(e Deviation) bool {
	return d.Kind == e.Kind && d.Nutrition == e.Nutrition
}

// DeviationChange is a Deviation logged on its Slot, or one Removed from it, with the
// PortionIDs the kitchen knows the Portions by that it frees or takes: for one removed,
// the Portion its Slot gets back.
type DeviationChange struct {
	Slot       Slot
	Removed    bool
	PortionIDs []int64
}

// ReliesOn reports whether `p`, a Cycle's Plan without its Deviations laid over it,
// relies on `ch` at `now`, by `times`, so that `ch` awaits a Plan Proposal. It relies on
// one logged where it puts a Portion or prepares a Prep Session, on one removed whose
// Slot, still to come, it leaves empty, and on either when another Slot still to come
// needs one of its Portions, as FillingPortionID finds them with `portionIDByPlannedID`.
// For a closed Cycle's Slot, `p` is the current Cycle's Plan: only its Portions count.
func (p Plan) ReliesOn(ch DeviationChange, portionIDByPlannedID map[int64]int64, times SlotTimesByDay, now time.Time) bool {
	toCome := func(s Slot) bool { return s.At(times).After(now) }
	slots := p.PlannedSlots()
	filled := slices.ContainsFunc(slots, func(ps PlannedSlot) bool { return ps.Slot.Equal(ch.Slot) })
	prepares := slices.ContainsFunc(p.PrepSessions, func(ps PrepSession) bool { return ps.Slot.Equal(ch.Slot) })
	if ch.Removed && !filled && toCome(ch.Slot) || !ch.Removed && (filled || prepares) {
		return true
	}
	return slices.ContainsFunc(slots, func(ps PlannedSlot) bool {
		id, ok := p.FillingPortionID(ps.Slot, portionIDByPlannedID)
		return ok && !ps.Slot.Equal(ch.Slot) && toCome(ps.Slot) && slices.Contains(ch.PortionIDs, id)
	})
}

// DeviationAt is the one of `deviations` on the Slot `s`, nil when there's none.
func DeviationAt(deviations []Deviation, s Slot) *Deviation {
	if i := slices.IndexFunc(deviations, func(e Deviation) bool { return e.Slot.Equal(s) }); i >= 0 {
		return &deviations[i]
	}
	return nil
}

// WithDeviations is each of `plans`, in their order, with `deviations` laid over them
// all: a Slot with a Deviation is empty and the Prep Sessions at it are gone, so every
// Slot their other Portions filled, in whichever of `plans`, holds nothing. One already
// prepared, as `portionIDByPlannedID` gives its Portions, stays: the Deviation was logged
// after it. A Portion of a Prep Session that stays, which a Slot with a Deviation held,
// is Freed, and what a freezer split held for one gone is Unneeded. `plans` are left as
// they were.
func WithDeviations(deviations []Deviation, portionIDByPlannedID map[int64]int64, plans ...Plan) []Plan {
	marked := func(s Slot) bool { return DeviationAt(deviations, s) != nil }
	goes := func(ps PrepSession) bool {
		return marked(ps.Slot) && !slices.ContainsFunc(ps.Portions, func(pp PlannedPortion) bool {
			_, prepared := portionIDByPlannedID[pp.ID]
			return prepared
		})
	}
	gone := map[int64]bool{} // the Portions never prepared, by PlannedID
	for _, p := range plans {
		for _, ps := range p.PrepSessions {
			for _, pp := range ps.Portions {
				if pp.ID != 0 && goes(ps) {
					gone[PlannedID(pp.ID)] = true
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
				if pp.Slot != nil && marked(*pp.Slot) {
					ps.Portions[j].Slot, ps.Portions[j].Freed = nil, true
				}
			}
			out[i].PrepSessions = append(out[i].PrepSessions, ps)
		}
		for _, up := range p.UnslottedPortions {
			if !marked(up.Slot) && !gone[up.PortionID] {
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

// EatenAt are the ids of the Portions `l` records eaten at the Slot `s`, whatever a
// Deviation says since.
func (l KitchenLedger) EatenAt(s Slot) []int64 {
	var ids []int64
	for _, m := range l.movements {
		if m.Cause == PortionEaten && m.Assumed() && m.Slot.Equal(s) {
			ids = append(ids, m.PortionIDs...)
		}
	}
	return ids
}

// NotEaten is the Movements of the Deviation `deviationID`, logged after the fact on the
// Slot `s`: each Portion assumed eaten there held again where it was eaten from, dated as
// it was eaten. A Count of its Portion Lot since stands, so there the Movement changes
// nothing. `portions` tells which are alike.
func (l KitchenLedger) NotEaten(portions []Portion, s Slot, deviationID int64) []Movement {
	corrected := func(eaten Movement) bool { // by a Deviation standing
		n := 0
		for _, m := range l.movements {
			switch {
			case !m.Slot.Equal(s) || !slices.Equal(m.PortionIDs, eaten.PortionIDs):
			case m.Cause == NotEaten:
				n++
			case m.Cause == Undone:
				n--
			}
		}
		return n > 0
	}
	var written []Movement
	for i, m := range l.movements {
		if m.Cause != PortionEaten || !m.Assumed() || !m.Slot.Equal(s) || corrected(m) {
			continue
		}
		back := Movement{At: m.At, StockKey: m.StockKey, PortionIDs: m.PortionIDs, Change: -m.Change, Cause: NotEaten, DeviationID: deviationID, Slot: s}
		if l.countedSince(portions, i) {
			back.Change = 0
		}
		written = append(written, back)
	}
	return written
}

// Undo is the Movements removing the Deviation `deviationID`: the inverse of each of its
// own, dated as that is. A Count of the Portion Lot since stands, so there the Movement
// changes nothing. `portions` tells which are alike.
func (l KitchenLedger) Undo(portions []Portion, deviationID int64) []Movement {
	var written []Movement
	for i, m := range l.movements {
		if m.DeviationID != deviationID || m.Cause == Undone {
			continue
		}
		inverse := m
		inverse.Change, inverse.Cause = -m.Change, Undone
		if l.countedSince(portions, i) {
			inverse.Change = 0
		}
		written = append(written, inverse)
	}
	return written
}

// countedSince is whether the Portion Lot of the Portion the `i`th Movement of `l` lists
// was counted after it, where that Portion was, or would have been, by then. `portions`
// holds every Portion `l` lists.
func (l KitchenLedger) countedSince(portions []Portion, i int) bool {
	id, location := l.movements[i].PortionIDs[0], l.movements[i].StockKey.Location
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

// SlotNutritionOf is what `deviations` count toward their days: each Meal Out its values.
// A skipped Slot counts as nothing, so a day skipped whole eats 0, known, at each Slot.
func SlotNutritionOf(deviations []Deviation) []SlotNutrition {
	var out []SlotNutrition
	for _, d := range deviations {
		switch {
		case d.Kind == MealOut:
			out = append(out, SlotNutrition{Slot: d.Slot, Nutrition: NutritionWithFloors{Nutrition: d.Nutrition}})
		case skippedWhole(deviations, d.Slot.On):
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
