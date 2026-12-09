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

// Plan is Prep Sessions with the Portions they yield, the Portions without a Slot it puts
// in Slots, and its freezer splits: a Cycle's from a first Slot on.
type Plan struct {
	PrepSessions      []PrepSession
	UnslottedPortions []UnslottedPortion
	// FreezerSplits are how much of each Ingredient goes in the freezer when the Delivery
	// is put away.
	FreezerSplits []FreezerSplit
}

// Until is `p` as far as `until` by `times`, when the next Cycle's Delivery arrives
// before `p` ends: its Prep Sessions after `until` go, its Portions eaten after `until`
// carry over without a Slot, and those without a Slot it put in Slots after `until` stay
// without one. `p` is left as it was.
func (p Plan) Until(until time.Time, times SlotTimesByDay) Plan {
	after := func(s Slot) bool { return s.At(times).After(until) }
	cut := Plan{FreezerSplits: p.FreezerSplits}
	for _, ps := range p.PrepSessions {
		if after(ps.Slot) {
			continue
		}
		ps.Portions = slices.Clone(ps.Portions)
		for i, pp := range ps.Portions {
			if pp.Slot != nil && after(*pp.Slot) {
				ps.Portions[i].Slot = nil
			}
		}
		cut.PrepSessions = append(cut.PrepSessions, ps)
	}
	for _, k := range p.UnslottedPortions {
		if !after(k.Slot) {
			cut.UnslottedPortions = append(cut.UnslottedPortions, k)
		}
	}
	return cut
}

// PrepSession is one preparation of food at a Slot: of Recipe, its Portions all of Size,
// or, with no Recipe, of Ingredient set out as it is, Quantity of it for each Portion. ID
// is its id once its Plan Proposal is stored, 0 in a draft.
type PrepSession struct {
	ID         int64
	Slot       Slot
	Recipe     *Recipe
	Size       float64
	Ingredient *Ingredient
	Quantity   Quantity
	Portions   []PlannedPortion
}

// PlannedPortion is a Portion a Prep Session yields: its id once its Plan Proposal is
// stored, 0 in a draft, where it is kept, and the Slot it is eaten at, nil when it has
// none and carries over. Freed is whether it has none because a Deviation emptied the
// Slot it filled (WithDeviations).
type PlannedPortion struct {
	ID       int64
	Location StorageLocation
	Slot     *Slot
	Freed    bool
	// PortionID is the id of the Portion the Kitchen Ledger holds it as once prepared,
	// set by WithDeviations; 0 before it is prepared, or before WithDeviations reads
	// the Plan.
	PortionID int64
}

// PlannedID is how the Portions without a Slot name the Planned Portion `id`, prepared
// but not yet in the Kitchen Ledger: its `id` negated, so it is never a Ledger Portion's.
func PlannedID(id int64) int64 { return -id }

// UnslottedPortion is a Portion without a Slot, and the Slot the Plan puts it in: by
// PortionID, one the Kitchen Ledger holds, or a Planned Portion by its PlannedID.
type UnslottedPortion struct {
	PortionID int64
	Slot      Slot
}

// PlannedSlot is a Slot a Plan puts a Portion in, and that Portion: a Planned Portion,
// with the PrepSession it comes from when the Plan holds that, or the Portion the Kitchen
// Ledger holds whose id is PortionID.
type PlannedSlot struct {
	Slot           Slot
	PrepSession    *PrepSession
	PlannedPortion *PlannedPortion
	PortionID      int64
}

// PlannedSlots is every Slot `p` puts a Portion in, and that Portion: first those its
// Prep Sessions' Portions are eaten at, then those it puts Portions without a Slot in. A
// Planned Portion put there by its PlannedID comes with its Prep Session, unless another
// Cycle's Plan holds that, when only its id is known. A Slot left empty, or marked by a
// Deviation, is none of them.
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

// plannedSlot is the Slot `up` puts its Portion in, resolving a Planned
// Portion's PlannedID.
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

// PlannedPortions are `p`'s Planned Portions as Portions, by PlannedID: those a Plan
// Proposal replacing `p` from a later Slot may put in Slots again.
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

// Name is what `ps` prepares: its Recipe, or its Ingredient.
func (ps PrepSession) Name() string {
	if ps.Recipe != nil {
		return ps.Recipe.Name
	}
	return ps.Ingredient.Name
}

// Ingredients are what `ps` uses for all its Portions: its Recipe's Ingredients scaled by
// the Portions it yields over the Portions as written, times its size, or its
// Ingredient's quantity for each Portion. What is counted in pieces is rounded to whole
// ones, never to none.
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

// scaled is `v` of `ing`, whole and at least one if `ing` is counted in pieces.
func scaled(ing Ingredient, v float64) RecipeIngredient {
	if ing.Unit == Pieces {
		v = max(1, math.Round(v))
	}
	return RecipeIngredient{Ingredient: ing, Quantity: QuantityOf(v)}
}

// Start is when to begin preparing `ps` for its Slot by `times`, its Recipe's total
// minutes before, and false for one without a Recipe, set out at its Slot.
func (ps PrepSession) Start(times SlotTimesByDay) (time.Time, bool) {
	if ps.Recipe == nil {
		return time.Time{}, false
	}
	return ps.Slot.At(times).Add(-time.Duration(ps.Recipe.TotalMinutes) * time.Minute), true
}

// Preparing is whether `ps` is being prepared at `now` by `times`: from its Start until
// its Slot's time.
func (ps PrepSession) Preparing(now time.Time, times SlotTimesByDay) bool {
	start, ok := ps.Start(times)
	return ok && !now.Before(start) && now.Before(ps.Slot.At(times))
}

// NutritionPerPortion is one of `ps`'s Portions' nutritional values: its Recipe's Portion
// as written scaled by its size, or its Ingredient at its quantity.
func (ps PrepSession) NutritionPerPortion() NutritionWithFloors {
	if ps.Recipe == nil {
		return perPortion([]RecipeIngredient{{Ingredient: *ps.Ingredient, Quantity: ps.Quantity}}, 1)
	}
	return perPortion(ps.Recipe.Ingredients, float64(ps.Recipe.PortionsAsWritten)/ps.Size)
}

// Unreadable is why `p` can't be read as a Plan, one line each: a Portion size outside
// MinSize–MaxSize, a Prep Session yielding no Portion, a Portion without a Slot put in
// two. None when it can.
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

// Rule is a rule a Plan can break.
type Rule string

// The hard rules a Plan's Slots can break.
const (
	RuleSlotFilledTwice     Rule = "slot-filled-twice"
	RuleEmptySlot           Rule = "empty-slot"
	RuleEatenBeforePrepared Rule = "eaten-before-prepared"
	RuleUnknownPortion      Rule = "unknown-portion"
	RuleOutsideCycle        Rule = "outside-cycle"
)

// The hard rules a Plan's Recipes can break: eaten at a kind of Slot they aren't for, or
// needing an appliance the User doesn't own.
const (
	RuleWrongKindOfSlot   Rule = "wrong-kind-of-slot"
	RuleApplianceNotOwned Rule = "appliance-not-owned"
)

// RecipesUnfit are the violations of `p`'s Prep Sessions of a Recipe: each Portion eaten
// at a kind of Slot the Recipe isn't for, and each appliance it needs that `owned` lacks.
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

// The hard rules a Plan breaks by when it is: its first Slot to fill already passed, and
// filling a Slot with a Deviation, or preparing a Prep Session at one.
const (
	RuleStartsInThePast   Rule = "starts-in-the-past"
	RuleSlotWithDeviation Rule = "slot-with-deviation"
)

// BlocksApproval reports whether breaking `r` stops the User approving a Plan: only the
// rules about time passing or a Deviation do. Every hard rule stops the planner
// submitting one. A pending Plan Proposal never fills a Slot with a Deviation: logging
// one replaces it.
func (r Rule) BlocksApproval() bool {
	return r == RuleStartsInThePast || r == RuleSlotWithDeviation
}

// StartsInThePast is the violation of a Plan of the Slots from `first` to `last` when the
// first of them it fills has passed at `now`, its time of day by `times` reached, or
// none. One of `deviations` leaves its Slot nothing to fill: a Plan with one on every
// Slot never starts in the past.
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

// Violation is a rule a Plan breaks, and where, said for the planner.
type Violation struct {
	Rule    Rule
	Message string
}

func (v Violation) String() string { return string(v.Rule) + ": " + v.Message }

// SlotViolations are the hard rules `p` breaks, planning `slots`, in order, with
// `unslotted` the Portions without a Slot it may put in them: none when it keeps them
// all. A Slot with one of `deviations` is left empty, with no Prep Session at it.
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

// FillingPortionID is the id of the Portion filling the Slot `s` of `p`,
// `portionIDByPlannedID` giving the Portion each Planned Portion was prepared as: a
// Planned Portion eaten there, or a Portion without a Slot put there, one the kitchen
// held or a Planned Portion by its PlannedID, of whichever Cycle's Prep Session. `ok` is
// false when none does, or a Planned Portion filling it isn't prepared yet.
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

// NextSlotByPortionID is the Slot after `now` by `times` each Portion fills in `p`, by
// its id, as FillingPortionID finds it with `portionIDByPlannedID`: the earliest, for one
// filling more than one.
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
