package domain

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// Arrival is a Delivery taken as arrived At the end of its window. An evening's thaw
// counts one Ordered and still to come as held.
type Arrival struct {
	At           time.Time
	PutAwayLines []PutAwayLine
	Ordered      bool
	// arrive, when set, is what it puts away instead of PutAwayLines, given the stock
	// held as it arrives: a tentative Delivery's Grocery List as it stands then.
	arrive func(stock map[StockKey]Quantity) []PutAwayLine
}

// step is in the order steps at one moment happen.
type step int

const (
	arrives step = iota
	usesUp
	prepares
	eats
	thaws
)

// happening's day is the one an evening's thaw is for.
type happening struct {
	day     time.Time
	at      time.Time
	step    step
	arrival Arrival
	session PrepSession
	slot    Slot
}

// MovementsUpTo brings `l` up to `to` from just after `from`, each Movement dated at its
// time or later (writeAt). Those of the Portions `prepared` list them by PlannedID until
// they are stored. An arrival after `to` doesn't happen, but an evening's thaw counts
// it held.
func (l KitchenLedger) MovementsUpTo(p Plan, portionIDByPlannedID map[int64]int64, arrivals []Arrival, times SlotTimesByDay, from, to time.Time) (written []Movement, prepared []Portion) {
	w := l.walk(p, portionIDByPlannedID, arrivals, times, from, to)
	return w.Written, w.Prepared
}

// walk is MovementsUpTo, with the KitchenLedger it leaves and where each Prep Session it
// walks takes its Ingredients from, by its id.
func (l KitchenLedger) walk(p Plan, portionIDByPlannedID map[int64]int64, arrivals []Arrival, times SlotTimesByDay, from, to time.Time) (w Walk) {
	w.takes = map[int64]map[int64][]StorageLocation{}
	in := func(s Slot) bool { t := s.At(times); return t.After(from) && !t.After(to) }
	var happenings []happening
	for _, a := range arrivals {
		if !a.At.After(to) {
			happenings = append(happenings, happening{at: a.At, step: arrives, arrival: a})
		}
	}
	filled, evenings := map[string]bool{}, map[string]bool{}
	thawFor := func(day time.Time) {
		evening := ThawSlot(day)
		if in(evening) && !evenings[evening.key()] {
			evenings[evening.key()] = true
			happenings = append(happenings, happening{at: evening.At(times), step: thaws, day: day})
		}
	}
	fill := func(s Slot) {
		thawFor(s.On)
		if in(s) && !filled[s.key()] {
			filled[s.key()] = true
			happenings = append(happenings, happening{at: s.At(times), step: eats, slot: s})
		}
	}
	for _, ps := range p.PrepSessions {
		thawFor(ps.Slot.On)
		if in(ps.Slot) {
			at := ps.Slot.At(times)
			happenings = append(happenings, happening{at: at, step: usesUp, session: ps}, happening{at: at, step: prepares, session: ps})
		}
		for _, pp := range ps.Portions {
			if pp.Slot != nil {
				fill(*pp.Slot)
			}
		}
	}
	for _, k := range p.UnslottedPortions {
		fill(k.Slot)
	}
	slices.SortStableFunc(happenings, func(a, b happening) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.step, b.step)) })
	prepared := map[int64]int64{}
	maps.Copy(prepared, portionIDByPlannedID)
	for _, e := range happenings {
		var ms []Movement
		switch e.step {
		case arrives:
			put := e.arrival.PutAwayLines
			if e.arrival.arrive != nil {
				put = e.arrival.arrive(l.stock(l.writeAt(e.at)))
			}
			ms = l.Deliver(e.at, put)
		case usesUp:
			w.takes[e.session.ID] = l.TakesFrom(l.writeAt(e.at), []PrepSession{e.session})[0]
			ms = l.usesUp(e.at, e.session)
		case prepares:
			var portions []Portion
			ms, portions = l.prepares(e.at, e.session)
			for _, made := range portions {
				prepared[PlannedID(made.ID)] = made.ID
			}
			w.Prepared = append(w.Prepared, portions...)
		case eats:
			ms = l.eats(e.at, p, e.slot, prepared)
		case thaws:
			ms = l.thaw(e.at, p, e.day, arrivals, prepared, times)
		}
		l = l.with(ms)
		w.Written = append(w.Written, ms...)
	}
	w.ledger = l
	return w
}

// thaw is the evening's, written at `now`, for the Slots of the day `day`. It counts each
// of `arrivals` still to come, Ordered and due before the day's first Slot, as held where
// it is put away.
func (l KitchenLedger) thaw(now time.Time, p Plan, day time.Time, arrivals []Arrival, prepared map[int64]int64, times SlotTimesByDay) []Movement {
	at := l.writeAt(now)
	var sessions []PrepSession
	var slots []Slot
	for _, ps := range p.PrepSessions {
		if ps.Slot.On.Equal(day) {
			sessions = append(sessions, ps)
			slots = append(slots, ps.Slot)
		}
		for _, pp := range ps.Portions {
			if pp.Slot != nil && pp.Slot.On.Equal(day) {
				slots = append(slots, *pp.Slot)
			}
		}
	}
	for _, k := range p.UnslottedPortions {
		if k.Slot.On.Equal(day) {
			slots = append(slots, k.Slot)
		}
	}
	slices.SortStableFunc(slots, func(a, b Slot) int { return a.At(times).Compare(b.At(times)) })
	slots = slices.CompactFunc(slots, Slot.Equal)
	stock := l.stock(at)
	for _, a := range arrivals {
		if !a.Ordered || !a.At.After(at) || len(slots) == 0 || !a.At.Before(slots[0].At(times)) {
			continue
		}
		for _, put := range a.PutAwayLines {
			// A split of an Ingredient not used from frozen isn't held: no evening is
			// left to thaw it.
			if put.Location != Freezer || put.Ingredient.UseFromFrozen {
				stock[StockKey{IngredientID: put.Ingredient.ID, Location: put.Location}] += put.Quantity
			}
		}
	}
	var ms []Movement
	for _, t := range (Plan{PrepSessions: sessions}).Thaws(stock) {
		ms = append(ms, Movement{At: at, StockKey: StockKey{IngredientID: t.ingredient.ID, Location: Freezer}, To: Fridge, Change: t.quantity, Cause: Thawed, PrepSessionID: t.prepSessionID, Slot: t.slot})
	}
	where := l.PortionLocationsAt(at)
	for _, s := range slots {
		if id, ok := p.FillingPortionID(s, prepared); ok && where[id] == Freezer {
			ms = append(ms, Movement{At: at, StockKey: StockKey{Location: Freezer}, To: Fridge, PortionIDs: []int64{id}, Change: portionCount(1), Cause: Thawed, Slot: s})
		}
	}
	return ms
}

// with is `l` with `ms`, all written after it (withPast).
func (l KitchenLedger) with(ms []Movement) KitchenLedger {
	if len(ms) == 0 {
		return l
	}
	return KitchenLedger{movements: append(slices.Clip(l.movements), ms...), latest: ms[len(ms)-1].At}
}

// usesUp goes only as far as the stock that needs no thawing (usesFrom).
func (l KitchenLedger) usesUp(now time.Time, ps PrepSession) []Movement {
	at := l.writeAt(now)
	stock := l.stock(at)
	var used []Movement
	for _, ri := range ps.Ingredients() {
		if ri.Ingredient.Staple {
			continue
		}
		for _, t := range usesFrom(stock, ri) {
			used = append(used, Movement{At: at, StockKey: t.Key, Change: -t.Quantity, Cause: UsedUp, PrepSessionID: ps.ID, Slot: ps.Slot})
		}
	}
	return used
}

// TakesFrom is where each of `sessions`, in turn, takes each Ingredient from, by its id:
// none for one the kitchen holds none of once those before it took their share. A Staple
// has no entry.
func (l KitchenLedger) TakesFrom(at time.Time, sessions []PrepSession) []map[int64][]StorageLocation {
	stock := l.stock(at)
	out := make([]map[int64][]StorageLocation, len(sessions))
	for i, ps := range sessions {
		out[i] = map[int64][]StorageLocation{}
		for _, ri := range ps.Ingredients() {
			if ri.Ingredient.Staple {
				continue
			}
			out[i][ri.Ingredient.ID] = []StorageLocation{}
			for _, t := range usesFrom(stock, ri) {
				out[i][ri.Ingredient.ID] = append(out[i][ri.Ingredient.ID], t.Key.Location)
			}
		}
	}
	return out
}

func (l KitchenLedger) stock(at time.Time) map[StockKey]Quantity {
	stock := map[StockKey]Quantity{}
	for key, item := range l.StockItemsAt(at) {
		stock[key] = item.Held
	}
	return stock
}

// prepares writes one Movement per Storage Location, its Portions by PlannedID.
func (l KitchenLedger) prepares(now time.Time, ps PrepSession) (ms []Movement, made []Portion) {
	at := l.writeAt(now)
	name, n := ps.Name(), ps.NutritionPerPortion().Nutrition
	for _, location := range StorageLocations {
		var ids []int64
		for _, pp := range ps.Portions {
			if pp.Location == location {
				ids = append(ids, PlannedID(pp.ID))
				made = append(made, Portion{ID: PlannedID(pp.ID), Name: name, Nutrition: n})
			}
		}
		if len(ids) > 0 {
			ms = append(ms, Movement{At: at, StockKey: StockKey{Location: location}, PortionIDs: ids, Change: portionCount(len(ids)), Cause: Prepared, PrepSessionID: ps.ID, Slot: ps.Slot})
		}
	}
	return ms, made
}

// eats writes nothing for a Portion the kitchen doesn't hold.
func (l KitchenLedger) eats(now time.Time, p Plan, s Slot, prepared map[int64]int64) []Movement {
	at := l.writeAt(now)
	id, ok := p.FillingPortionID(s, prepared)
	location, held := l.PortionLocationsAt(at)[id]
	if !ok || !held {
		return nil
	}
	return []Movement{{At: at, StockKey: StockKey{Location: location}, PortionIDs: []int64{id}, Change: -portionCount(1), Cause: PortionEaten, Slot: s}}
}
