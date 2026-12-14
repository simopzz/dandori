package domain

import (
	"slices"
	"strings"
)

// GroceryList's Staples are those the Plan uses, never Lines: the kitchen always
// holds them.
type GroceryList struct {
	Lines   []GroceryLine
	Staples []Ingredient
}

type GroceryLine struct {
	Ingredient Ingredient
	Quantity   Quantity
}

// GroceryList is what `p` needs beyond `stock`, the Kitchen Forecast as its Delivery
// arrives, rounded up to a whole unit, in name order.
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

// FreezerSplit is how much of an Ingredient a Delivery sends to the freezer instead of
// its usual Storage Location. Unneeded is how much of it was for Prep Sessions a
// Deviation emptied (WithDeviations).
type FreezerSplit struct {
	Ingredient Ingredient
	Quantity   Quantity
	Unneeded   Quantity
}

// PutAwayLine is one Storage Location's share of a GroceryLine.
type PutAwayLine struct {
	Ingredient Ingredient
	Quantity   Quantity
	Location   StorageLocation
}

func (l PutAwayLine) Key() StockKey {
	return StockKey{IngredientID: l.Ingredient.ID, Location: l.Location}
}

func (p Plan) NeededSplits() []FreezerSplit {
	var needed []FreezerSplit
	for _, s := range p.FreezerSplits {
		if s.Quantity > s.Unneeded {
			needed = append(needed, FreezerSplit{Ingredient: s.Ingredient, Quantity: s.Quantity - s.Unneeded})
		}
	}
	return needed
}

// PutAway puts each of `lines` in its usual Storage Location, but for what a freezer
// split sends to the freezer, never more than the line brings. A split of an Ingredient
// no line buys puts nothing away: stock already in the kitchen stays where it is.
func (p Plan) PutAway(lines []GroceryLine) []PutAwayLine {
	var put []PutAwayLine
	for _, l := range lines {
		var frozen, unneeded Quantity
		for _, s := range p.FreezerSplits {
			if s.Ingredient.ID == l.Ingredient.ID {
				frozen, unneeded = frozen+s.Quantity, unneeded+s.Unneeded
			}
		}
		// What is Unneeded goes there only as far as the line brings more than `p` needs,
		// as one ordered before the Deviation does.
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
