package domain

import (
	"fmt"
	"time"
)

// PlanVerdict is what a draft Plan breaks and misses against the rules of the model: the
// hard rules it breaks (Violations), the seven days before its first Slot (TrailingDays)
// and the Days it plans, the Targets and soft rules it Misses, and the Portions it makes
// for after the Cycle (LotsForAfterCycle).
type PlanVerdict struct {
	Violations         []Violation
	TrailingDays, Days []PlanDay
	Misses             []Miss
	LotsForAfterCycle  []PortionLot
}

// Judge is the PlanVerdict on `plan`, a draft of `cycle`'s Slots by `profile`'s Slot
// times from the Slot `from` on, replacing `current`, the Cycle's Plan if it has one, at
// `now`: `unslottedLots` are the Portion Lots the kitchen holds without a Slot, `stock`
// what it holds of each Stock Item, and `earlierSlotNutrition` what approved Plans put in
// Slots before. `deviations` leave their Slots empty, and count toward their days. The
// Portions it may put in Slots are those `current.KeptAndFreed` frees, and the Prep
// Sessions it keeps count towards back to back. On a current Cycle, no Delivery brings
// what the kitchen doesn't hold, and its Delivery is put away, splitting nothing more. On
// an upcoming Cycle whose Delivery is ordered, it brings only what `stock` holds already,
// but its freezer splits may still change.
func Judge(plan Plan, cycle Cycle, from Slot, profile Profile, current Plan, deviations []Deviation, unslottedLots []PortionLot, stock map[StockKey]Quantity, earlierSlotNutrition []SlotNutrition, now time.Time) PlanVerdict {
	var slots []Slot
	for _, s := range cycle.Slots(profile.SlotTimes) {
		if !s.Before(from) {
			slots = append(slots, s)
		}
	}
	last := from
	if len(slots) > 0 {
		last = slots[len(slots)-1]
	}
	kept, free := current.KeptAndFreed(from, last, unslottedLots)
	var unslotted []Portion
	frozen := map[int64]bool{}
	for _, lot := range free {
		for _, id := range lot.IDs {
			unslotted = append(unslotted, Portion{ID: id, Name: lot.Name, Nutrition: lot.Nutrition})
			frozen[id] = lot.Location == Freezer
		}
	}
	var v PlanVerdict
	v.Violations = append(SlotViolations(plan, slots, deviations, unslotted), RecipesUnfit(plan, profile.Appliances)...)
	v.Violations = append(v.Violations, NoEveningToThaw(plan, frozen, stock, now, cycle.Delivery.Arrives())...)
	if cycle.Delivery.ArrivedBy(now) || cycle.Delivery.State == Ordered {
		v.Violations = append(v.Violations, NeedsMoreThanHeld(plan, stock)...)
	}
	if !cycle.Delivery.SetsSplits(now) { // arrived: any split it names is ignored
		v.Violations = append(v.Violations, SplitsAfterPutAway(plan)...)
	}
	v.Violations = append(v.Violations, StartsInThePast(from, last, deviations, profile.SlotTimes, now)...)
	v.TrailingDays, v.Days = PlanDays(earlierSlotNutrition, plan.SlotNutrition(unslotted), deviations, from, last)
	v.Misses = append(profile.Targets.Misses(v.Days), plan.SoftMisses(free, kept)...)
	v.LotsForAfterCycle = plan.LotsForAfterCycle()
	return v
}

// RuleSplitAfterPutAway is a freezer split in a Plan of the current Cycle: its Delivery
// is already put away.
const RuleSplitAfterPutAway Rule = "split-after-put-away"

// SplitsAfterPutAway are the violations of `p`'s freezer splits, `p` being a Plan of the
// current Cycle.
func SplitsAfterPutAway(p Plan) []Violation {
	var vs []Violation
	for _, fs := range p.FreezerSplits {
		vs = append(vs, Violation{Rule: RuleSplitAfterPutAway, Message: fmt.Sprintf("%g %s %s is split to the freezer, and the Delivery is already put away",
			fs.Quantity.Number(), fs.Ingredient.Unit, fs.Ingredient.Name)})
	}
	return vs
}
