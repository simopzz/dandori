package domain

import "slices"

// DeviationKind is what a Deviation says happened, or will, at its Slot.
type DeviationKind string

// The kinds of Deviation that can be logged ahead.
const (
	MealOut DeviationKind = "meal_out"
	Skipped DeviationKind = "skipped"
)

// Deviation is a reported difference from what Dandori takes to happen at a Slot. It
// belongs to its day and kind of Slot, not to a Cycle.
type Deviation struct {
	ID   int64
	Slot Slot
	Kind DeviationKind
	// Nutrition is a Meal Out's values, as logged: all Unknown for any other kind.
	Nutrition Nutrition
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
// Slot their other Portions filled, in whichever of `plans`, holds nothing. A Portion of
// another Prep Session a Slot with a Deviation held is Freed, and what a freezer split
// held for a Prep Session gone is Unneeded. `plans` are left as they were.
func WithDeviations(deviations []Deviation, plans ...Plan) []Plan {
	marked := func(s Slot) bool { return DeviationAt(deviations, s) != nil }
	gone := map[int64]bool{} // the Portions never prepared, by PlannedID
	for _, p := range plans {
		for _, ps := range p.PrepSessions {
			for _, pp := range ps.Portions {
				if pp.ID != 0 && marked(ps.Slot) {
					gone[PlannedID(pp.ID)] = true
				}
			}
		}
	}
	out := make([]Plan, len(plans))
	for i, p := range plans {
		out[i].FreezerSplits = splitsWithDeviations(p, marked)
		for _, ps := range p.PrepSessions {
			if marked(ps.Slot) {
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
// the Prep Sessions at the Slots `marked` are gone. A split is taken to hold the
// Ingredient for the latest Prep Sessions needing it, the earlier ones using it fresh.
func splitsWithDeviations(p Plan, marked func(Slot) bool) []FreezerSplit {
	if !slices.ContainsFunc(p.PrepSessions, func(ps PrepSession) bool { return marked(ps.Slot) }) {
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
			if marked(ps.Slot) {
				splits[i].Unneeded += held
			}
		}
	}
	return splits
}

// SlotNutritionOf is what each Meal Out of `deviations` on one of `slots` counts toward
// its day. A skipped Slot counts as nothing.
func SlotNutritionOf(deviations []Deviation, slots []Slot) []SlotNutrition {
	var out []SlotNutrition
	for _, s := range slots {
		if e := DeviationAt(deviations, s); e != nil && e.Kind == MealOut {
			out = append(out, SlotNutrition{Slot: s, Nutrition: NutritionWithFloors{Nutrition: e.Nutrition}})
		}
	}
	return out
}
