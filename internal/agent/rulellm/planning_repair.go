package rulellm

import (
	"cmp"
	"maps"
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

// planChange is what a repair changes though it could stay.
type planChange struct {
	// avoidedNames is the name of what each Slot must not eat.
	avoidedNames map[domain.Slot]string
	// newRecipe, unless nil, is prepared at newRecipeAt.
	newRecipe   *readyMadeRecipe
	newRecipeAt domain.Slot
}

// repair is the Plan being replaced less what can't stay and what `change` takes out, its
// empty Slots filled by `order`. `whole` is false when one stays empty, for the Plan
// Verdict to refuse, or when `change.newRecipe` can't be prepared.
func (p *planningPrompt) repair(order fillOrder, change planChange) (d planDraft, whole bool) {
	r := &planRepair{planningPrompt: p, say: planningWords{p.language}, filled: map[domain.Slot]bool{}, avoidedNames: change.avoidedNames}
	placed := 0
	if change.newRecipe != nil { // before the rest, which stays only as far as it leaves the kitchen enough
		recipe := change.newRecipe.recipe
		if !r.prepares(domain.PrepSession{Slot: change.newRecipeAt, Recipe: &recipe, Size: 1}, []domain.Slot{change.newRecipeAt}) {
			return planDraft{}, false
		}
		placed = 1
		r.says(r.say.newRecipe(recipe.Name))
		r.says(r.say.cooks(recipe.Name, change.newRecipeAt, r.stockFixed))
		d.newRecipe = &change.newRecipe.submitted
	}
	r.keep()
	kept, empty := len(r.filled)-placed, r.emptySlots()
	if tries := maxFillTries; !r.fill(order, &tries) {
		for _, slot := range empty {
			if !r.filled[slot] && !slices.ContainsFunc(r.waysToFill(slot, order), func(fills func() bool) bool { return fills() }) {
				r.says(r.say.findsNothing(slot))
			}
		}
	}
	if len(r.moves) == 0 {
		r.says(r.say.nothingMoves())
	}
	d.plan, d.reads, d.moves, d.summary = r.plan, r.say.readsPlan(kept, empty), r.say.list(r.moves), r.say.sumsUp(r.moves)
	return d, len(r.emptySlots()) == 0
}

// differentRepairs are repairs different from the Plan rejected and, when the User asks
// for changes, from the one there is: then first one with the ready-made Recipe, if it
// can have it, where it changes the fewest Slots.
func (p *planningPrompt) differentRepairs() (drafts []planDraft) {
	differs := func(d planDraft) bool {
		return p.slotsChanged(d.plan, p.rejectedEats) > 0 && (!p.changesAsked || p.slotsChanged(d.plan, p.eats) > 0)
	}
	planned, rejected := namesBySlot(p.eats), namesBySlot(p.rejectedEats)
	slots := slices.Clone(p.slots) // lunches and dinners first
	slices.SortStableFunc(slots, func(a, b domain.Slot) int { return cmp.Compare(slotKindOrder[a.Kind], slotKindOrder[b.Kind]) })

	if newRecipe := p.readyMadeRecipe(); newRecipe != nil && !p.repairsDeviation {
		for _, at := range slots {
			if !slices.Contains(newRecipe.recipe.SlotKinds, at.Kind) {
				continue
			}
			d, whole := p.repair(cookFirst, planChange{avoidedNames: map[domain.Slot]string{at: planned[at]}, newRecipe: newRecipe, newRecipeAt: at})
			if whole && differs(d) && (len(drafts) == 0 || p.slotsChanged(d.plan, p.eats) < p.slotsChanged(drafts[0].plan, p.eats)) {
				drafts = []planDraft{d}
			}
		}
	}
	add := func(order fillOrder, change planChange) {
		if len(drafts) == maxDrafts {
			return
		}
		if d, whole := p.repair(order, change); whole && differs(d) {
			drafts = append(drafts, d)
		}
	}
	add(cookFirst, planChange{})
	add(eatHeldFirst, planChange{})
	for _, s := range slots {
		add(cookFirst, planChange{avoidedNames: map[domain.Slot]string{s: cmp.Or(rejected[s], planned[s])}})
	}
	return drafts
}

var slotKindOrder = map[domain.SlotKind]int{domain.Dinner: 0, domain.Lunch: 1, domain.Breakfast: 2, domain.Snack: 3}

func namesBySlot(eats []plannedEating) map[domain.Slot]string {
	names := map[domain.Slot]string{}
	for _, e := range eats {
		names[e.slot] = e.name
	}
	return names
}

// slotsChanged is how many of the Slots to fill `plan` puts other food in than `eats`.
func (p *planningPrompt) slotsChanged(plan domain.Plan, eats []plannedEating) (n int) {
	was, is := namesBySlot(eats), p.eatenBySlot(plan)
	for _, s := range p.slots {
		if was[s] != is[s] {
			n++
		}
	}
	return n
}

// eatenBySlot is the name of what `plan` puts in each Slot.
func (p *planningPrompt) eatenBySlot(plan domain.Plan) map[domain.Slot]string {
	names := map[domain.Slot]string{}
	for _, ps := range plan.PrepSessions {
		for _, pp := range ps.Portions {
			if pp.Slot != nil {
				names[*pp.Slot] = ps.Name()
			}
		}
	}
	for _, up := range plan.UnslottedPortions {
		if i := slices.IndexFunc(p.portions, func(h heldPortion) bool { return h.id == up.PortionID }); i >= 0 {
			names[up.Slot] = p.portions[i].name
		}
	}
	return names
}

// maxFillTries bounds the search for a way to fill every Slot, which each turn repeats.
const maxFillTries = 500

// fill fills every empty Slot, each the first way that leaves the later ones something,
// or changes nothing and reports false.
func (r *planRepair) fill(order fillOrder, tries *int) bool {
	empty := r.emptySlots()
	if len(empty) == 0 {
		return true
	}
	before := *r
	before.filled = maps.Clone(r.filled)
	undo := func() {
		*r = before
		r.filled = maps.Clone(before.filled)
	}
	for _, slot := range empty {
		fillable := slices.ContainsFunc(r.waysToFill(slot, order), func(fills func() bool) bool { return fills() })
		undo()
		if !fillable {
			return false
		}
	}
	for _, fills := range r.waysToFill(empty[0], order) {
		if *tries--; *tries < 0 {
			return false
		}
		if fills() && r.fill(order, tries) {
			return true
		}
		undo()
	}
	return false
}

// waysToFill are what can go at `slot`, best first. Each reports whether the hard rules
// allow it, and changes nothing when they don't.
func (r *planRepair) waysToFill(slot domain.Slot, order fillOrder) []func() bool {
	cooked, held := r.waysToCook(slot), r.waysToEatHeld(slot)
	if order == eatHeldFirst {
		cooked, held = held, cooked
	}
	return slices.Concat(cooked, held, r.waysToSetOut(slot))
}

type planRepair struct {
	*planningPrompt
	say          planningWords
	plan         domain.Plan
	filled       map[domain.Slot]bool
	avoidedNames map[domain.Slot]string
	moves        []string
}

// says tells `move` once, such as a Recipe taken out of two Prep Sessions.
func (r *planRepair) says(move string) {
	if !slices.Contains(r.moves, move) {
		r.moves = append(r.moves, move)
	}
}

func (r *planRepair) emptySlots() []domain.Slot {
	return slices.DeleteFunc(slices.Clone(r.slots), func(s domain.Slot) bool { return r.filled[s] })
}

// keep puts back every Prep Session and Portion of the Plan being replaced but those with
// an excluded food, or that the kitchen or its appliances no longer allow.
func (r *planRepair) keep() {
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
			r.says(r.say.excluded(k.name))
			continue
		}
		var slots []domain.Slot
		avoided := false
		for _, e := range eatings[k] {
			slots = append(slots, e.slot)
			if r.avoidedNames[e.slot] == k.name {
				avoided = true
				r.says(r.say.noLonger(k.name, e.slot))
			}
		}
		if avoided {
			continue
		}
		if !r.prepares(ps, slots) {
			r.says(r.say.cantCook(k.name))
		}
	}
}

func (r *planRepair) keepHeld(e plannedEating) {
	i := slices.IndexFunc(r.portions, func(h heldPortion) bool { return h.id == e.portionID })
	if i < 0 {
		return
	}
	h := r.portions[i]
	if r.excludesHeld(h) {
		r.says(r.say.excluded(h.name))
		return
	}
	if r.avoidedNames[e.slot] == h.name {
		r.says(r.say.noLonger(h.name, e.slot))
		return
	}
	r.eat(h, e.slot)
}

func (r *planRepair) excludesHeld(h heldPortion) bool {
	if recipe := r.recipeNamed(h.name); recipe != nil {
		return r.excludesRecipe(*recipe)
	}
	return r.excludes(h.name)
}

// prepares adds `ps` eaten at `slots`, a dinner with a second Portion for the freezer if
// it can. shortcut: the prompt tells no Portion without a Slot, so this assumes the
// rules' own habit; tell them there if the rules ever repair a model's Plan.
func (r *planRepair) prepares(ps domain.PrepSession, slots []domain.Slot) bool {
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

func (r *planRepair) add(ps domain.PrepSession) bool {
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
func (r *planRepair) breaksRule(plan domain.Plan) bool {
	for s, name := range r.eatenBySlot(plan) {
		if r.avoidedNames[s] == name {
			return true
		}
	}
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

func (r *planRepair) firstSlot() domain.Slot {
	if len(r.slots) == 0 {
		return domain.Slot{On: r.last.AddDate(0, 0, 1)}
	}
	return r.slots[0]
}

func (r *planRepair) placed(portionID int64) bool {
	return slices.ContainsFunc(r.plan.UnslottedPortions, func(up domain.UnslottedPortion) bool { return up.PortionID == portionID })
}

func (r *planRepair) eat(h heldPortion, slot domain.Slot) bool {
	next := r.plan
	next.UnslottedPortions = append(slices.Clone(r.plan.UnslottedPortions), domain.UnslottedPortion{PortionID: h.id, Slot: slot})
	if r.breaksRule(next) {
		return false
	}
	r.plan = next
	r.filled[slot] = true
	return true
}

// waysToCook are the Recipes for `slot`: what uses the most of the fridge first, then
// what the Plan eats least. A second Portion fills the next empty Slot two days on or
// later, else the freezer, else isn't made.
func (r *planRepair) waysToCook(slot domain.Slot) (ways []func() bool) {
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
		cooks := func(slots ...domain.Slot) bool {
			if !r.prepares(ps, slots) {
				return false
			}
			for _, s := range slots {
				r.says(r.say.cooks(c.Name, s, r.stockFixed))
			}
			return true
		}
		if slot.Kind == domain.Lunch || slot.Kind == domain.Dinner {
			empty := r.emptySlots()
			i := slices.IndexFunc(empty, func(later domain.Slot) bool {
				return !later.On.Before(slot.On.AddDate(0, 0, 2)) && slices.Contains(c.SlotKinds, later.Kind)
			})
			if i >= 0 {
				ways = append(ways, func() bool { return cooks(slot, empty[i]) })
			}
		}
		ways = append(ways, func() bool { return cooks(slot) })
		if slot.Kind == domain.Dinner {
			ways = append(ways, func() bool {
				ps.Portions = []domain.PlannedPortion{{Location: domain.Fridge, Slot: &slot}}
				if !r.add(ps) {
					return false
				}
				r.says(r.say.cooks(c.Name, slot, r.stockFixed))
				return true
			})
		}
	}
	return ways
}

// waysToEatHeld are the Portions without a Slot, those outside the freezer first.
func (r *planRepair) waysToEatHeld(slot domain.Slot) (ways []func() bool) {
	type alike struct {
		name   string
		frozen bool
	}
	seen := map[alike]bool{}
	for _, frozen := range []bool{false, true} {
		for _, h := range r.portions {
			k := alike{h.name, frozen}
			if (h.location == domain.Freezer) != frozen || seen[k] || r.placed(h.id) || r.excludesHeld(h) || !slices.Contains(r.kindsOf(h), slot.Kind) {
				continue
			}
			seen[k] = true
			ways = append(ways, func() bool {
				if !r.eat(h, slot) {
					return false
				}
				r.says(r.say.eats(h, slot))
				return true
			})
		}
	}
	return ways
}

// kindsOf takes a Portion of no Recipe, as an added one, for a lunch or a dinner.
func (p *planningPrompt) kindsOf(h heldPortion) []domain.SlotKind {
	if recipe := p.recipeNamed(h.name); recipe != nil {
		return recipe.SlotKinds
	}
	return []domain.SlotKind{domain.Lunch, domain.Dinner}
}

// waysToSetOut are the Ingredients of the Recipes for `slot` that need no appliance, as
// much as a Portion of that Recipe has.
func (r *planRepair) waysToSetOut(slot domain.Slot) (ways []func() bool) {
	for _, c := range r.recipes {
		if len(c.Appliances) > 0 || !slices.Contains(c.SlotKinds, slot.Kind) {
			continue
		}
		for _, ri := range c.Ingredients {
			if ri.Ingredient.Staple || r.excludes(ri.Ingredient.Name) {
				continue
			}
			each := domain.QuantityOf(ri.Quantity.Number() / float64(c.PortionsAsWritten))
			ways = append(ways, func() bool {
				if !r.prepares(domain.PrepSession{Slot: slot, Ingredient: &ri.Ingredient, Quantity: each}, []domain.Slot{slot}) {
					return false
				}
				r.says(r.say.setsOut(ri.Ingredient.Name, slot))
				return true
			})
		}
	}
	return ways
}
