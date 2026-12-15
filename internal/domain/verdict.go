package domain

import (
	"fmt"
	"time"
)

// PlanVerdict has the hard rules a draft Plan breaks as Violations, and the Targets and
// soft rules it misses as Misses.
type PlanVerdict struct {
	Violations        []Violation
	Days              []PlanDay
	Misses            []Miss
	LotsForAfterCycle []PortionLot
}

// Judge judges `plan`, a draft of `cycle`'s Slots from `from` on, as replacing `current`
// at `now`. `unslottedLots` and `stock` are what the kitchen will hold as `from` comes,
// an ordered Delivery's lines included: the Portion Lots without a Slot, and each Stock
// Item. `earlierSlotNutrition` is what approved Plans put in Slots before.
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
	// No Delivery brings more than `stock` any more.
	if cycle.Delivery.ArrivedBy(now) || cycle.Delivery.State == Ordered {
		v.Violations = append(v.Violations, NeedsMoreThanHeld(plan, stock)...)
	}
	if !cycle.Delivery.SetsSplits(now) { // arrived: any split it names is ignored
		v.Violations = append(v.Violations, SplitsAfterPutAway(plan)...)
	}
	v.Violations = append(v.Violations, StartsInThePast(from, last, deviations, profile.SlotTimes, now)...)
	v.Days = PlanDays(earlierSlotNutrition, plan.SlotNutrition(unslotted), deviations, from, last)
	v.Misses = append(profile.Targets.Misses(v.Days), plan.SoftMisses(free, kept)...)
	v.LotsForAfterCycle = plan.LotsForAfterCycle()
	return v
}

const RuleSplitAfterPutAway Rule = "split-after-put-away"

// SplitsAfterPutAway takes `p` as a Plan of the current Cycle: each split breaks
// the rule.
func SplitsAfterPutAway(p Plan) []Violation {
	var vs []Violation
	for _, fs := range p.FreezerSplits {
		vs = append(vs, Violation{Rule: RuleSplitAfterPutAway, Message: fmt.Sprintf("%g %s %s is split to the freezer, and the Delivery is already put away",
			fs.Quantity.Number(), fs.Ingredient.Unit, fs.Ingredient.Name)})
	}
	return vs
}
