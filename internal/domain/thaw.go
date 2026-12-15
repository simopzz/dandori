package domain

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

// RuleNoEveningToThaw is frozen food needed at a Slot or Prep Session whose evening
// before has passed.
const RuleNoEveningToThaw Rule = "no-evening-to-thaw"

// Thaw is made only by StockThaw and PortionThaw, so exactly one of its ingredient and
// portion is set.
type Thaw struct {
	slot          Slot
	prepSessionID int64
	ingredient    *Ingredient
	quantity      Quantity
	portion       *Portion
}

func StockThaw(s Slot, prepSessionID int64, ing Ingredient, quantity Quantity) Thaw {
	return Thaw{slot: s, prepSessionID: prepSessionID, ingredient: &ing, quantity: quantity}
}

func PortionThaw(s Slot, p Portion) Thaw {
	return Thaw{slot: s, portion: &p}
}

// Slot is the Slot `t` thaws for, not the dinner it thaws at.
func (t Thaw) Slot() Slot { return t.slot }

// Ingredient is not `ok` for a Portion's thaw.
func (t Thaw) Ingredient() (ing Ingredient, quantity Quantity, ok bool) {
	if t.ingredient == nil {
		return Ingredient{}, 0, false
	}
	return *t.ingredient, t.quantity, true
}

// Portion is not `ok` for a Stock Item's thaw.
func (t Thaw) Portion() (p Portion, ok bool) {
	if t.portion == nil {
		return Portion{}, false
	}
	return *t.portion, true
}

// Thaws are what `p`'s Prep Sessions, in the order of their Slots, thaw of `stock`: what
// each still needs once it has used up what needs no thawing, as far as the freezer holds
// it. What falls short comes from elsewhere, never frozen.
func (p Plan) Thaws(stock map[StockKey]Quantity) []Thaw {
	left := maps.Clone(stock)
	var thaws []Thaw
	for _, ps := range p.bySlot() {
		for _, ri := range ps.Ingredients() {
			if thawed := useUp(left, ri); thawed > 0 {
				thaws = append(thaws, StockThaw(ps.Slot, ps.ID, ri.Ingredient, thawed))
			}
		}
	}
	return thaws
}

func (p Plan) bySlot() []PrepSession {
	sessions := slices.Clone(p.PrepSessions)
	slices.SortStableFunc(sessions, func(a, b PrepSession) int {
		switch {
		case a.Slot.Before(b.Slot):
			return -1
		case b.Slot.Before(a.Slot):
			return 1
		}
		return 0
	})
	return sessions
}

const RuleMoreThanHeld Rule = "more-than-held"

// NeedsMoreThanHeld has each Prep Session use up its share of `stock` before the next, in
// the order of their Slots.
func NeedsMoreThanHeld(p Plan, stock map[StockKey]Quantity) []Violation {
	left := maps.Clone(stock)
	var vs []Violation
	for _, ps := range p.bySlot() {
		for _, ri := range ps.Ingredients() {
			var held Quantity
			for _, loc := range StorageLocations {
				held += max(0, left[StockKey{IngredientID: ri.Ingredient.ID, Location: loc}])
			}
			if !ri.Ingredient.Staple && held < ri.Quantity {
				unit := ri.Ingredient.Unit
				vs = append(vs, Violation{Rule: RuleMoreThanHeld, Message: fmt.Sprintf("%s at %s needs %g %s %s, and the kitchen will hold only %g %s",
					ps.Name(), ps.Slot, ri.Quantity.Number(), unit, ri.Ingredient.Name, held.Number(), unit)})
			}
			useUp(left, ri)
		}
	}
	return vs
}

// useUp takes `ri` from `stock`, what needs no thawing first (usesFrom), and is how much
// it thaws.
func useUp(stock map[StockKey]Quantity, ri RecipeIngredient) (thawed Quantity) {
	need := ri.Quantity
	for _, took := range usesFrom(stock, ri) {
		need -= took.Quantity
	}
	return take(stock, StockKey{IngredientID: ri.Ingredient.ID, Location: Freezer}, need)
}

type stockTaken struct {
	Key      StockKey
	Quantity Quantity
}

// usesFrom takes `ri` from `stock` as far as it goes without thawing: from outside the
// freezer, and from in it for an Ingredient used from frozen.
func usesFrom(stock map[StockKey]Quantity, ri RecipeIngredient) []stockTaken {
	need := ri.Quantity
	var taken []stockTaken
	// shortcut: a Stock Item is one per Storage Location, so "oldest first" is the order
	// of StorageLocations; it changes nothing `thawed`.
	for _, loc := range StorageLocations {
		if loc == Freezer && !ri.Ingredient.UseFromFrozen {
			continue
		}
		key := StockKey{IngredientID: ri.Ingredient.ID, Location: loc}
		if q := take(stock, key, need); q > 0 {
			need -= q
			taken = append(taken, stockTaken{key, q})
		}
	}
	return taken
}

func take(stock map[StockKey]Quantity, key StockKey, need Quantity) Quantity {
	took := min(need, stock[key])
	if took <= 0 {
		return 0
	}
	stock[key] -= took
	return took
}

// NoEveningToThaw are the violations of `p`'s frozen food needed on a day already begun
// at `now`, or frozen and eaten the same day. `frozen` is by Portion id. What `p` thaws
// of `stock` counts only once the Delivery arriving at `arrives` has: until then it
// comes fresh.
func NoEveningToThaw(p Plan, frozen map[int64]bool, stock map[StockKey]Quantity, now, arrives time.Time) []Violation {
	var vs []Violation
	add := func(format string, args ...any) {
		vs = append(vs, Violation{Rule: RuleNoEveningToThaw, Message: fmt.Sprintf(format, args...)})
	}
	passed := func(s Slot) bool { return !now.Before(s.On) }
	for _, k := range p.UnslottedPortions {
		if frozen[k.PortionID] && passed(k.Slot) {
			add("Portion %d is frozen, and the evening before %s to thaw it has passed", k.PortionID, k.Slot)
		}
	}
	for _, t := range p.Thaws(stock) {
		if passed(t.slot) && !now.Before(arrives) {
			add("%s needs %g %s %s thawed from the freezer, and the evening before to thaw it has passed", t.slot, t.quantity.Number(), t.ingredient.Unit, t.ingredient.Name)
		}
	}
	for _, ps := range p.PrepSessions {
		for _, pp := range ps.Portions {
			if pp.Location == Freezer && pp.Slot != nil && !pp.Slot.Before(ps.Slot) && !pp.Slot.On.After(ps.Slot.On) {
				add("%s is frozen at %s and eaten at %s, with no evening between to thaw it", ps.Name(), ps.Slot, *pp.Slot)
			}
		}
	}
	return vs
}

// ThawsOf leaves out a Movement of an Ingredient or Portion it isn't given: there is
// nothing to tell of it.
func ThawsOf(thawed []Movement, known []Ingredient, portions []Portion) []Thaw {
	var thaws []Thaw
	for _, m := range thawed {
		if len(m.PortionIDs) > 0 {
			if i := slices.IndexFunc(portions, func(p Portion) bool { return p.ID == m.PortionIDs[0] }); i >= 0 {
				thaws = append(thaws, PortionThaw(m.Slot, portions[i]))
			}
		} else if i := slices.IndexFunc(known, func(ing Ingredient) bool { return ing.ID == m.StockKey.IngredientID }); i >= 0 {
			thaws = append(thaws, StockThaw(m.Slot, m.PrepSessionID, known[i], m.Change))
		}
	}
	return thaws
}
