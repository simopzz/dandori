package domain

import (
	"slices"
	"strings"
)

// GroceryList is what a Plan needs beyond what the kitchen will hold: a line for each
// Ingredient short, and the Staples it uses, which the kitchen always holds.
type GroceryList struct {
	Lines   []GroceryLine
	Staples []Ingredient
}

// GroceryLine is how much of an Ingredient a Grocery List buys, in its Unit.
type GroceryLine struct {
	Ingredient Ingredient
	Quantity   Quantity
}

// GroceryList is the Grocery List of `p` against `stock`, the Kitchen Forecast as its
// Delivery arrives: what its Prep Sessions need of each Ingredient minus what `stock`
// holds of it in every Storage Location, rounded up to a whole unit, listed only above
// zero, in name order. A Staple is never a line: those `p` uses are named apart, in
// name order.
func (p Plan) GroceryList(stock map[StockKey]Quantity) GroceryList {
	var list GroceryList
	need := map[int64]Quantity{}
	var used []Ingredient
	for _, ps := range p.PrepSessions {
		for _, ri := range ps.Ingredients() {
			if _, ok := need[ri.Ingredient.ID]; !ok {
				used = append(used, ri.Ingredient)
			}
			need[ri.Ingredient.ID] += ri.Quantity
		}
	}
	slices.SortFunc(used, func(a, b Ingredient) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	for _, ing := range used {
		if ing.Staple {
			list.Staples = append(list.Staples, ing)
			continue
		}
		short := need[ing.ID]
		for _, loc := range StorageLocations {
			short -= max(0, stock[StockKey{IngredientID: ing.ID, Location: loc}])
		}
		if short > 0 {
			list.Lines = append(list.Lines, GroceryLine{Ingredient: ing, Quantity: short.RoundUp()})
		}
	}
	return list
}

// FreezerSplit is how much of an Ingredient a Delivery brings that the Plan sends to the
// freezer when it is put away, instead of the Ingredient's usual Storage Location.
// Unneeded is how much of it was for Prep Sessions an Exception emptied (WithExceptions).
type FreezerSplit struct {
	Ingredient Ingredient
	Quantity   Quantity
	Unneeded   Quantity
}

// PutAwayLine is how much of a Grocery List line goes in one Storage Location when its
// Delivery is put away: that Location's share of the line.
type PutAwayLine struct {
	Ingredient Ingredient
	Quantity   Quantity
	Location   StorageLocation
}

// Key is the Stock Item `l` goes to.
func (l PutAwayLine) Key() StockKey {
	return StockKey{IngredientID: l.Ingredient.ID, Location: l.Location}
}

// NeededSplits are `p`'s freezer splits without what is Unneeded, those left with nothing
// left out.
func (p Plan) NeededSplits() []FreezerSplit {
	var needed []FreezerSplit
	for _, s := range p.FreezerSplits {
		if s.Quantity > s.Unneeded {
			needed = append(needed, FreezerSplit{Ingredient: s.Ingredient, Quantity: s.Quantity - s.Unneeded})
		}
	}
	return needed
}

// PutAway is where the Delivery bringing `lines` puts them, by `p`'s freezer splits: each
// line in its Ingredient's usual Storage Location, but for what a split sends to the
// freezer, never more than the line brings. What is Unneeded of a split goes there only
// as far as the line brings more than `p`'s Prep Sessions need, as one ordered before the
// Exception does. A split of an Ingredient no line buys puts nothing away: stock already
// in the kitchen stays where it is.
func (p Plan) PutAway(lines []GroceryLine) []PutAwayLine {
	var put []PutAwayLine
	for _, l := range lines {
		var frozen, unneeded Quantity
		for _, s := range p.FreezerSplits {
			if s.Ingredient.ID == l.Ingredient.ID {
				frozen, unneeded = frozen+s.Quantity, unneeded+s.Unneeded
			}
		}
		if unneeded > 0 {
			beyond := max(0, l.Quantity-neededBy(p.PrepSessions, l.Ingredient.ID))
			frozen -= max(0, unneeded-beyond)
		}
		if l.Ingredient.UsualLocation == Freezer {
			frozen = l.Quantity
		}
		frozen = min(frozen, l.Quantity)
		if rest := l.Quantity - frozen; rest > 0 {
			put = append(put, PutAwayLine{l.Ingredient, rest, l.Ingredient.UsualLocation})
		}
		if frozen > 0 {
			put = append(put, PutAwayLine{l.Ingredient, frozen, Freezer})
		}
	}
	return put
}

// neededBy is how much of the Ingredient `ingredientID` the Prep Sessions
// `sessions` need.
func neededBy(sessions []PrepSession, ingredientID int64) Quantity {
	var needed Quantity
	for _, ps := range sessions {
		for _, ri := range ps.Ingredients() {
			if ri.Ingredient.ID == ingredientID {
				needed += ri.Quantity
			}
		}
	}
	return needed
}
