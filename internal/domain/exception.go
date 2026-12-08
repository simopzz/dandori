package domain

import "slices"

// ExceptionKind is what an Exception says happened, or will, at its Slot.
type ExceptionKind string

// The kinds of Exception that can be logged ahead.
const (
	MealOut ExceptionKind = "meal_out"
	Skipped ExceptionKind = "skipped"
)

// Exception is a logged deviation from what Dandori takes to happen at a Slot. It belongs
// to its day and kind of Slot, not to a Cycle.
type Exception struct {
	ID   int64
	Slot Slot
	Kind ExceptionKind
	// Nutrition is a Meal Out's values, as logged: all Unknown for any other kind.
	Nutrition Nutrition
}

// ExceptionAt is the one of `exceptions` on the Slot `s`, nil when there's none.
func ExceptionAt(exceptions []Exception, s Slot) *Exception {
	if i := slices.IndexFunc(exceptions, func(e Exception) bool { return e.Slot.Equal(s) }); i >= 0 {
		return &exceptions[i]
	}
	return nil
}

// WithExceptions is each of `plans`, in their order, with `exceptions` laid over them
// all: an excepted Slot is empty and the Prep Sessions at it are gone, so every Slot
// their other Portions filled, in whichever of `plans`, holds nothing. A Portion of
// another Prep Session an excepted Slot held is Freed. `plans` are left as they were.
func WithExceptions(exceptions []Exception, plans ...Plan) []Plan {
	excepted := func(s Slot) bool { return ExceptionAt(exceptions, s) != nil }
	gone := map[int64]bool{} // the Portions never prepared, by PlannedID
	for _, p := range plans {
		for _, ps := range p.PrepSessions {
			for _, pp := range ps.Portions {
				if pp.ID != 0 && excepted(ps.Slot) {
					gone[PlannedID(pp.ID)] = true
				}
			}
		}
	}
	out := make([]Plan, len(plans))
	for i, p := range plans {
		out[i].FreezerSplits = p.FreezerSplits
		for _, ps := range p.PrepSessions {
			if excepted(ps.Slot) {
				continue
			}
			ps.Portions = slices.Clone(ps.Portions)
			for j, pp := range ps.Portions {
				if pp.Slot != nil && excepted(*pp.Slot) {
					ps.Portions[j].Slot, ps.Portions[j].Freed = nil, true
				}
			}
			out[i].PrepSessions = append(out[i].PrepSessions, ps)
		}
		for _, up := range p.UnslottedPortions {
			if !excepted(up.Slot) && !gone[up.PortionID] {
				out[i].UnslottedPortions = append(out[i].UnslottedPortions, up)
			}
		}
	}
	return out
}

// SlotNutritionOf is what each Meal Out of `exceptions` on one of `slots` counts toward
// its day. A skipped Slot counts as nothing.
func SlotNutritionOf(exceptions []Exception, slots []Slot) []SlotNutrition {
	var out []SlotNutrition
	for _, s := range slots {
		if e := ExceptionAt(exceptions, s); e != nil && e.Kind == MealOut {
			out = append(out, SlotNutrition{Slot: s, Nutrition: NutritionWithFloors{Nutrition: e.Nutrition}})
		}
	}
	return out
}
