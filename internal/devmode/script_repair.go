package devmode

import (
	"cmp"
	"slices"

	"github.com/simopzz/dandori/internal/domain"
)

// fillOrder is what a repair puts first in a Slot left empty.
type fillOrder int

const (
	// cookFirst cooks what the kitchen still holds everything for, as what a Deviation
	// displaced, before eating a Portion without a Slot.
	cookFirst fillOrder = iota
	eatHeldFirst
)

// repair is the Plan being replaced less what can't stay, its empty Slots filled by
// `order` from what the kitchen holds. One it finds nothing for stays empty, for the Plan
// Verdict to refuse.
func (p *planningPrompt) repair(order fillOrder) scriptDraft {
	say := scriptWords{p.language}
	r := &repairing{planningPrompt: p, filled: map[domain.Slot]bool{}}
	r.keep()
	kept, empty := len(r.filled), r.emptySlots()
	reads := say.readsPlan(kept, empty)
	for _, slot := range empty {
		switch {
		case r.filled[slot]: // by what an earlier one cooked
		case order == eatHeldFirst && r.eatsHeld(slot):
		case r.cooks(slot):
		case r.eatsHeld(slot):
		case r.setsOut(slot):
		default:
			r.says(say.findsNothing(slot))
		}
	}
	if len(r.moves) == 0 {
		r.says(say.nothingMoves())
	}
	return scriptDraft{r.plan, reads, say.list(r.moves), say.sumsUp(r.moves)}
}

type repairing struct {
	*planningPrompt
	plan   domain.Plan
	filled map[domain.Slot]bool
	moves  []string
}

// says tells `move` once, such as a Recipe taken out of two Prep Sessions.
func (r *repairing) says(move string) {
	if !slices.Contains(r.moves, move) {
		r.moves = append(r.moves, move)
	}
}

func (r *repairing) emptySlots() []domain.Slot {
	return slices.DeleteFunc(slices.Clone(r.slots), func(s domain.Slot) bool { return r.filled[s] })
}

// keep puts back every Prep Session and Portion of the Plan being replaced but those with
// an excluded food, or that the kitchen or its appliances no longer allow.
func (r *repairing) keep() {
	say := scriptWords{r.language}
	type key struct {
		prepared domain.Slot
		name     string
	}
	eatings := map[key][]plannedEating{}
	var order []key // by first eaten
	for _, e := range r.eats {
		if e.portionID == 0 && e.prepared.Before(r.firstSlot()) {
			// Prepared by then: held as a Portion without a Slot, by its Planned
			// Portion's id.
			i := slices.IndexFunc(r.portions, func(h heldPortion) bool { return h.id < 0 && h.name == e.name && !r.placed(h.id) })
			if i < 0 {
				continue
			}
			e.portionID = r.portions[i].id
		}
		if e.portionID != 0 {
			r.keepHeld(e)
			continue
		}
		k := key{e.prepared, e.name}
		if eatings[k] == nil {
			order = append(order, k)
		}
		eatings[k] = append(eatings[k], e)
	}
	for _, k := range order {
		ps := domain.PrepSession{Slot: k.prepared, Size: eatings[k][0].size, Quantity: domain.QuantityOf(eatings[k][0].quantity)}
		if ps.Size > 0 {
			ps.Recipe = r.recipeNamed(k.name)
		} else {
			ps.Ingredient = r.ingredientNamed(k.name)
		}
		if ps.Recipe == nil && ps.Ingredient == nil { // renamed or deleted since
			continue
		}
		if ps.Recipe != nil && r.excludesRecipe(*ps.Recipe) || ps.Ingredient != nil && r.excludes(k.name) {
			r.says(say.excluded(k.name))
			continue
		}
		var slots []domain.Slot
		for _, e := range eatings[k] {
			slots = append(slots, e.slot)
		}
		if !r.prepares(ps, slots) {
			r.says(say.cantCook(k.name))
		}
	}
}

func (r *repairing) keepHeld(e plannedEating) {
	i := slices.IndexFunc(r.portions, func(h heldPortion) bool { return h.id == e.portionID })
	if i < 0 {
		return
	}
	h := r.portions[i]
	if r.excludesHeld(h) {
		r.says(scriptWords{r.language}.excluded(h.name))
		return
	}
	r.eat(h, e.slot)
}

func (r *repairing) excludesHeld(h heldPortion) bool {
	if recipe := r.recipeNamed(h.name); recipe != nil {
		return r.excludesRecipe(*recipe)
	}
	return r.excludes(h.name)
}

// prepares adds `ps` eaten at `slots`, and reports whether the hard rules allow it. A
// dinner's makes two Portions, the second kept in the freezer when it fills no Slot, or
// one when the kitchen holds only enough for that.
//
// shortcut: the prompt tells only the Portions a Plan eats, so one without a Slot is
// taken to be the second of a dinner the Script planned; a Plan a model made can lose one
// it kept. Tell it in the prompt if the Script ever repairs those.
func (r *repairing) prepares(ps domain.PrepSession, slots []domain.Slot) bool {
	for _, s := range slots {
		ps.Portions = append(ps.Portions, domain.PlannedPortion{Location: domain.Fridge, Slot: &s})
	}
	if ps.Recipe != nil && ps.Slot.Kind == domain.Dinner && len(slots) == 1 {
		two := ps
		two.Portions = append(slices.Clone(ps.Portions), domain.PlannedPortion{Location: domain.Freezer})
		if r.add(two) {
			return true
		}
	}
	return r.add(ps)
}

func (r *repairing) add(ps domain.PrepSession) bool {
	next := r.plan
	next.PrepSessions = append(slices.Clone(r.plan.PrepSessions), ps)
	if r.breaksRule(next) {
		return false
	}
	r.plan = next
	for _, pp := range ps.Portions {
		if pp.Slot != nil {
			r.filled[*pp.Slot] = true
		}
	}
	return true
}

// breaksRule judges `plan` as far as the prompt tells what the Plan Verdict judges by: it
// has the last word.
func (r *repairing) breaksRule(plan domain.Plan) bool {
	if len(domain.RecipesUnfit(plan, r.owned)) > 0 || r.stockFixed && len(domain.NeedsMoreThanHeld(plan, r.stock)) > 0 {
		return true
	}
	frozen := map[int64]bool{}
	for _, h := range r.portions {
		frozen[h.id] = h.location == domain.Freezer
	}
	arrives := r.today
	if !r.arrived {
		arrives = r.today.AddDate(0, 0, 1)
	}
	return len(domain.NoEveningToThaw(plan, frozen, r.stock, r.today, arrives)) > 0
}

func (r *repairing) firstSlot() domain.Slot {
	if len(r.slots) == 0 {
		return domain.Slot{On: r.last.AddDate(0, 0, 1)}
	}
	return r.slots[0]
}

func (r *repairing) placed(portionID int64) bool {
	return slices.ContainsFunc(r.plan.UnslottedPortions, func(up domain.UnslottedPortion) bool { return up.PortionID == portionID })
}

func (r *repairing) eat(h heldPortion, slot domain.Slot) bool {
	next := r.plan
	next.UnslottedPortions = append(slices.Clone(r.plan.UnslottedPortions), domain.UnslottedPortion{PortionID: h.id, Slot: slot})
	if r.breaksRule(next) {
		return false
	}
	r.plan = next
	r.filled[slot] = true
	return true
}

// cooks prepares at `slot` a Recipe the kitchen still holds everything for: what uses the
// most of the fridge first, then what the Plan eats least. Its second Portion fills the
// next empty Slot two days on or later.
func (r *repairing) cooks(slot domain.Slot) bool {
	fit := slices.DeleteFunc(slices.Clone(r.recipes), func(c domain.Recipe) bool {
		return !slices.Contains(c.SlotKinds, slot.Kind) || r.excludesRecipe(c)
	})
	fresh := func(c domain.Recipe) (n int) {
		for _, ri := range c.Ingredients {
			if r.stock[domain.StockKey{IngredientID: ri.Ingredient.ID, Location: domain.Fridge}] > 0 {
				n++
			}
		}
		return n
	}
	eaten := func(c domain.Recipe) (n int) {
		for _, ps := range r.plan.PrepSessions {
			if ps.Recipe != nil && ps.Recipe.ID == c.ID {
				n += len(ps.Portions)
			}
		}
		return n
	}
	slices.SortStableFunc(fit, func(a, b domain.Recipe) int {
		return cmp.Or(cmp.Compare(fresh(b), fresh(a)), cmp.Compare(eaten(a), eaten(b)))
	})
	for _, c := range fit {
		ps := domain.PrepSession{Slot: slot, Recipe: &c, Size: 1}
		slots := []domain.Slot{slot}
		if slot.Kind == domain.Lunch || slot.Kind == domain.Dinner {
			for _, later := range r.emptySlots() {
				if !later.On.Before(slot.On.AddDate(0, 0, 2)) && slices.Contains(c.SlotKinds, later.Kind) {
					slots = append(slots, later)
					break
				}
			}
		}
		if len(slots) > 1 && r.prepares(ps, slots) || r.prepares(ps, []domain.Slot{slot}) {
			for _, s := range slots {
				if r.filled[s] {
					r.says(scriptWords{r.language}.cooks(c.Name, s, r.stockFixed))
				}
			}
			return true
		}
	}
	return false
}

// eatsHeld puts a Portion without a Slot at `slot`, one outside the freezer first.
func (r *repairing) eatsHeld(slot domain.Slot) bool {
	for _, frozen := range []bool{false, true} {
		for _, h := range r.portions {
			if (h.location == domain.Freezer) != frozen || r.placed(h.id) || r.excludesHeld(h) || !slices.Contains(r.kindsOf(h), slot.Kind) {
				continue
			}
			if r.eat(h, slot) {
				r.says(scriptWords{r.language}.eats(h, slot))
				return true
			}
		}
	}
	return false
}

// kindsOf takes a Portion of no Recipe, as an added one, for a lunch or a dinner.
func (p *planningPrompt) kindsOf(h heldPortion) []domain.SlotKind {
	if recipe := p.recipeNamed(h.name); recipe != nil {
		return recipe.SlotKinds
	}
	return []domain.SlotKind{domain.Lunch, domain.Dinner}
}

// setsOut puts at `slot` an Ingredient of a Recipe for it that needs no appliance, as
// much as a Portion of that Recipe has.
func (r *repairing) setsOut(slot domain.Slot) bool {
	for _, c := range r.recipes {
		if len(c.Appliances) > 0 || !slices.Contains(c.SlotKinds, slot.Kind) {
			continue
		}
		for _, ri := range c.Ingredients {
			if ri.Ingredient.Staple || r.excludes(ri.Ingredient.Name) {
				continue
			}
			each := domain.QuantityOf(ri.Quantity.Number() / float64(c.PortionsAsWritten))
			if r.prepares(domain.PrepSession{Slot: slot, Ingredient: &ri.Ingredient, Quantity: each}, []domain.Slot{slot}) {
				r.says(scriptWords{r.language}.setsOut(ri.Ingredient.Name, slot))
				return true
			}
		}
	}
	return false
}
