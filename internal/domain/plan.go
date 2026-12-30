package domain

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// The range of a Prep Session's Portion size, against its Recipe's as written.
const (
	MinSize = 0.75
	MaxSize = 1.5
)

type Plan struct {
	PrepSessions      []PrepSession
	UnslottedPortions []UnslottedPortion
	FreezerSplits     []FreezerSplit
}

// Until is `p` cut at `until`, when the next Cycle's Delivery arrives: Portions prepared
// by then and eaten later carry over without a Slot. `p` is left as it was.
func (p Plan) Until(until time.Time, times SlotTimesByDay) Plan {
	cut := p.withoutSlots(func(s Slot) bool { return s.At(times).After(until) })
	cut.FreezerSplits = p.FreezerSplits
	return cut
}

// withoutSlots is `p` with no Prep Session or Portion at the Slots `gone` says, and no
// freezer splits: a Portion prepared at another Slot is left without one. `p` is left as
// it was.
func (p Plan) withoutSlots(gone func(Slot) bool) Plan {
	var left Plan
	for _, ps := range p.PrepSessions {
		if gone(ps.Slot) {
			continue
		}
		ps.Portions = slices.Clone(ps.Portions)
		for i, pp := range ps.Portions {
			if pp.Slot != nil && gone(*pp.Slot) {
				ps.Portions[i].Slot = nil
			}
		}
		left.PrepSessions = append(left.PrepSessions, ps)
	}
	for _, k := range p.UnslottedPortions {
		if !gone(k.Slot) {
			left.UnslottedPortions = append(left.UnslottedPortions, k)
		}
	}
	return left
}

// PrepSession prepares Recipe, its Portions all of Size, or, with no Recipe, sets out
// Quantity of Ingredient for each Portion. ID is 0 in a draft.
type PrepSession struct {
	ID         int64
	Slot       Slot
	Recipe     *Recipe
	Size       float64
	Ingredient *Ingredient
	Quantity   Quantity
	Portions   []PlannedPortion
}

// PlannedPortion's ID is 0 in a draft. Its Slot is nil when it carries over, or when
// Freed: a Deviation withoutSlots the Slot it filled (WithDeviations).
type PlannedPortion struct {
	ID       int64
	Location StorageLocation
	Slot     *Slot
	Freed    bool
	// PortionID is the Portion the Kitchen Ledger holds it as, 0 until it is prepared and
	// WithDeviations has read the Plan.
	PortionID int64
}

// PlannedID names the Planned Portion `id` among Portions before it is in the Kitchen
// Ledger: negated, so it is never a Ledger Portion's.
func PlannedID(id int64) int64 { return -id }

// UnslottedPortion is a Portion without a Slot and the Slot the Plan puts it in.
// PortionID is one the Kitchen Ledger holds, or a PlannedID.
type UnslottedPortion struct {
	PortionID int64
	Slot      Slot
}

// PlannedSlot is a Slot a Plan puts a Portion in: PlannedPortion, its PrepSession nil
// when another Cycle's Plan holds that, or the Kitchen Ledger's PortionID.
type PlannedSlot struct {
	Slot           Slot
	PrepSession    *PrepSession
	PlannedPortion *PlannedPortion
	PortionID      int64
}

// PlannedSlots are first those `p`'s Prep Sessions' Portions are eaten at, then those it
// puts Portions without a Slot in.
func (p Plan) PlannedSlots() []PlannedSlot {
	var out []PlannedSlot
	for i := range p.PrepSessions {
		ps := &p.PrepSessions[i]
		for j, pp := range ps.Portions {
			if pp.Slot != nil {
				out = append(out, PlannedSlot{Slot: *pp.Slot, PrepSession: ps, PlannedPortion: &ps.Portions[j]})
			}
		}
	}
	for _, k := range p.UnslottedPortions {
		out = append(out, p.plannedSlot(k))
	}
	return out
}

func (p Plan) plannedSlot(up UnslottedPortion) PlannedSlot {
	if up.PortionID > 0 {
		return PlannedSlot{Slot: up.Slot, PortionID: up.PortionID}
	}
	id := PlannedID(up.PortionID)
	for i := range p.PrepSessions {
		ps := &p.PrepSessions[i]
		for j, pp := range ps.Portions {
			if pp.ID == id {
				return PlannedSlot{Slot: up.Slot, PrepSession: ps, PlannedPortion: &ps.Portions[j]}
			}
		}
	}
	return PlannedSlot{Slot: up.Slot, PlannedPortion: &PlannedPortion{ID: id}}
}

// PlannedPortions are `p`'s as Portions, by PlannedID.
func (p Plan) PlannedPortions() []Portion {
	var out []Portion
	for _, ps := range p.PrepSessions {
		for _, pp := range ps.Portions {
			if pp.ID != 0 {
				out = append(out, Portion{ID: PlannedID(pp.ID), Name: ps.Name(), Nutrition: ps.NutritionPerPortion().Nutrition})
			}
		}
	}
	return out
}

func (ps PrepSession) Name() string {
	if ps.Recipe != nil {
		return ps.Recipe.Name
	}
	return ps.Ingredient.Name
}

// Ingredients are for all `ps`'s Portions, what is counted in pieces whole and
// never none.
func (ps PrepSession) Ingredients() []RecipeIngredient {
	n := float64(len(ps.Portions))
	if ps.Recipe == nil {
		return []RecipeIngredient{scaled(*ps.Ingredient, ps.Quantity.Number()*n)}
	}
	out := make([]RecipeIngredient, len(ps.Recipe.Ingredients))
	for i, ri := range ps.Recipe.Ingredients {
		out[i] = scaled(ri.Ingredient, ri.Quantity.Number()*n/float64(ps.Recipe.PortionsAsWritten)*ps.Size)
	}
	return out
}

func scaled(ing Ingredient, v float64) RecipeIngredient {
	if ing.Unit == Pieces {
		v = max(1, math.Round(v))
	}
	return RecipeIngredient{Ingredient: ing, Quantity: QuantityOf(v)}
}

// Start is when to begin preparing `ps`, and false for one without a Recipe, set out at
// its Slot.
func (ps PrepSession) Start(times SlotTimesByDay) (time.Time, bool) {
	if ps.Recipe == nil {
		return time.Time{}, false
	}
	return ps.Slot.At(times).Add(-time.Duration(ps.Recipe.TotalMinutes) * time.Minute), true
}

func (ps PrepSession) Preparing(now time.Time, times SlotTimesByDay) bool {
	start, ok := ps.Start(times)
	return ok && !now.Before(start) && now.Before(ps.Slot.At(times))
}

func (ps PrepSession) NutritionPerPortion() NutritionWithFloors {
	if ps.Recipe == nil {
		return perPortion([]RecipeIngredient{{Ingredient: *ps.Ingredient, Quantity: ps.Quantity}}, 1)
	}
	return perPortion(ps.Recipe.Ingredients, float64(ps.Recipe.PortionsAsWritten)/ps.Size)
}

// Unreadable is why `p` can't be read as a Plan, one line each, none when it can.
func (p Plan) Unreadable() []string {
	var problems []string
	for _, ps := range p.PrepSessions {
		if ps.Recipe != nil && (ps.Size < MinSize || ps.Size > MaxSize) {
			problems = append(problems, fmt.Sprintf("%s at %s has Portions of size %g, outside %g–%g", ps.Name(), ps.Slot, ps.Size, MinSize, MaxSize))
		}
		if len(ps.Portions) == 0 {
			problems = append(problems, fmt.Sprintf("%s at %s yields no Portion", ps.Name(), ps.Slot))
		}
	}
	put := map[int64]bool{}
	for _, k := range p.UnslottedPortions {
		if put[k.PortionID] {
			problems = append(problems, fmt.Sprintf("Portion %d is put in two Slots", k.PortionID))
		}
		put[k.PortionID] = true
	}
	return problems
}

type Rule string

// The hard rules a Plan's Slots can break.
const (
	RuleSlotFilledTwice     Rule = "slot-filled-twice"
	RuleEmptySlot           Rule = "empty-slot"
	RuleEatenBeforePrepared Rule = "eaten-before-prepared"
	RuleUnknownPortion      Rule = "unknown-portion"
	RuleOutsideCycle        Rule = "outside-cycle"
)

// The hard rules a Plan's Recipes can break.
const (
	RuleWrongKindOfSlot   Rule = "wrong-kind-of-slot"
	RuleApplianceNotOwned Rule = "appliance-not-owned"
)

func RecipesUnfit(p Plan, owned Appliances) []Violation {
	var vs []Violation
	for _, ps := range p.PrepSessions {
		if ps.Recipe == nil {
			continue
		}
		for _, pp := range ps.Portions {
			if pp.Slot != nil && !slices.Contains(ps.Recipe.SlotKinds, pp.Slot.Kind) {
				vs = append(vs, Violation{Rule: RuleWrongKindOfSlot, Message: fmt.Sprintf("%s is eaten at %s, a kind of Slot it isn't for: %s",
					ps.Name(), *pp.Slot, strings.Join(Codes(ps.Recipe.SlotKinds), ", "))})
			}
		}
		for _, k := range ps.Recipe.Appliances {
			if _, ok := owned[k]; !ok {
				vs = append(vs, Violation{Rule: RuleApplianceNotOwned, Message: fmt.Sprintf("%s at %s needs the appliance %s, which the user doesn't own",
					ps.Name(), ps.Slot, k)})
			}
		}
	}
	return vs
}

// Codes are `kinds` by their codes, as the database stores them and the planner
// reads them.
func Codes[K ~string](kinds []K) []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = string(k)
	}
	return out
}

// The hard rules a Plan breaks by when it is.
const (
	RuleStartsInThePast   Rule = "starts-in-the-past"
	RuleSlotWithDeviation Rule = "slot-with-deviation"
)

// StartsInThePast skips a Slot with one of `deviations`, which has nothing to fill: a
// Plan with one on every Slot never starts in the past.
func StartsInThePast(first, last Slot, deviations []Deviation, times SlotTimesByDay, now time.Time) []Violation {
	for DeviationAt(deviations, first) != nil {
		if !first.Before(last) {
			return nil
		}
		first = first.next()
	}
	if first.At(times).After(now) {
		return nil
	}
	return []Violation{{Rule: RuleStartsInThePast, Message: fmt.Sprintf("its first Slot to fill, %s, has passed", first)}}
}

// Violation's Message is for the planner.
type Violation struct {
	Rule    Rule
	Message string
}

func (v Violation) String() string { return string(v.Rule) + ": " + v.Message }

// SlotViolations are the hard rules `p` breaks, planning `slots`, in order, with
// `unslotted` the Portions without a Slot it may put in them.
func SlotViolations(p Plan, slots []Slot, deviations []Deviation, unslotted []Portion) []Violation {
	var vs []Violation
	add := func(r Rule, format string, args ...any) {
		vs = append(vs, Violation{Rule: r, Message: fmt.Sprintf(format, args...)})
	}
	planned := map[string]bool{}
	for _, s := range slots {
		planned[s.key()] = true
	}
	filled := map[string]string{}
	fill := func(s Slot, name string) {
		if !planned[s.key()] {
			add(RuleOutsideCycle, "%s is eaten at %s, outside the Slots planned", name, s)
			return
		}
		if d := DeviationAt(deviations, s); d != nil {
			add(RuleSlotWithDeviation, "%s is eaten at %s, which has a Deviation (%s): leave it empty", name, s, d.Kind.Describe())
			return
		}
		if earlier, ok := filled[s.key()]; ok {
			add(RuleSlotFilledTwice, "%s is filled twice: by %s and by %s", s, earlier, name)
			return
		}
		filled[s.key()] = name
	}
	for _, ps := range p.PrepSessions {
		name := ps.Name()
		if !planned[ps.Slot.key()] {
			add(RuleOutsideCycle, "%s is prepared at %s, outside the Slots planned", name, ps.Slot)
		} else if d := DeviationAt(deviations, ps.Slot); d != nil {
			add(RuleSlotWithDeviation, "%s is prepared at %s, which has a Deviation (%s): prepare nothing there", name, ps.Slot, d.Kind.Describe())
		}
		for _, pp := range ps.Portions {
			if pp.Slot == nil {
				continue
			}
			if pp.Slot.Before(ps.Slot) {
				add(RuleEatenBeforePrepared, "%s is eaten at %s, before it is prepared at %s", name, *pp.Slot, ps.Slot)
			}
			fill(*pp.Slot, name)
		}
	}
	names := map[int64]string{}
	for _, u := range unslotted {
		names[u.ID] = u.Name
	}
	for _, k := range p.UnslottedPortions {
		name, ok := names[k.PortionID]
		if !ok {
			add(RuleUnknownPortion, "Portion %d put in %s is not a Portion without a Slot", k.PortionID, k.Slot)
			continue
		}
		fill(k.Slot, fmt.Sprintf("Portion %d (%s)", k.PortionID, name))
	}
	for _, s := range slots {
		if _, ok := filled[s.key()]; !ok && DeviationAt(deviations, s) == nil {
			add(RuleEmptySlot, "%s is empty: no Portion fills it", s)
		}
	}
	return vs
}

// FillingPortionID is the Portion filling `s`, a Planned Portion as
// `portionIDByPlannedID` says it was prepared. `ok` is false when none does, or it isn't
// prepared yet.
func (p Plan) FillingPortionID(s Slot, portionIDByPlannedID map[int64]int64) (portionID int64, ok bool) {
	for _, slot := range p.PlannedSlots() {
		switch {
		case !slot.Slot.Equal(s):
		case slot.PlannedPortion != nil:
			portionID, ok = portionIDByPlannedID[slot.PlannedPortion.ID]
			return portionID, ok
		default:
			return slot.PortionID, true
		}
	}
	return 0, false
}

// NextSlotByPortionID is by the kitchen's ids, as FillingPortionID finds them.
func (p Plan) NextSlotByPortionID(portionIDByPlannedID map[int64]int64, times SlotTimesByDay, now time.Time) map[int64]Slot {
	filled := map[int64]Slot{}
	for _, slot := range p.PlannedSlots() {
		if !slot.Slot.At(times).After(now) {
			continue
		}
		if id, ok := p.FillingPortionID(slot.Slot, portionIDByPlannedID); ok {
			if was, seen := filled[id]; !seen || slot.Slot.Before(was) {
				filled[id] = slot.Slot
			}
		}
	}
	return filled
}
