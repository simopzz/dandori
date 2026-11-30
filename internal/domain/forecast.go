package domain

import (
	"slices"
	"time"
)

// Kitchen is what the Kitchen Forecast is carried forward from: the Kitchen Ledger as
// recorded, how far it has been brought UpTo now, the Portion each Planned Portion was
// prepared as, the Portions and Ingredients its Movements name, the Slot times, and the
// open Cycles, in Delivery order.
type Kitchen struct {
	Ledger   Ledger
	UpTo     time.Time
	MadeFrom map[int64]int64
	Portions []Portion
	Known    []Ingredient
	Times    Times
	Cycles   []PlannedCycle
}

// PlannedCycle is a Cycle with its Plan, its freezer splits those in force, as far as it
// lasts, whether it has a Plan at all, and its Grocery List's Fixed lines once its
// Delivery is ordered or put away.
type PlannedCycle struct {
	Cycle   Cycle
	Plan    Plan
	Planned bool
	Fixed   []GroceryLine
}

// KitchenForecast is the Kitchen Forecast of a Kitchen: its Ledger carried forward from
// UpTo by one walk (Ledger.UpToNow) of every Cycle's Plan together and of the Deliveries
// not put away yet. A Delivery ordered brings its Fixed lines, and one still tentative
// its Grocery List against the stock the walk holds as it arrives.
type KitchenForecast struct {
	k    Kitchen
	plan Plan
}

// Forecast is the Kitchen Forecast of `k`.
func Forecast(k Kitchen) KitchenForecast {
	f := KitchenForecast{k: k}
	for _, c := range k.Cycles {
		f.plan.PrepSessions = append(f.plan.PrepSessions, c.Plan.PrepSessions...)
		f.plan.Kept = append(f.plan.Kept, c.Plan.Kept...)
	}
	return f
}

// Plan is what every Cycle's Plan plans together.
func (f KitchenForecast) Plan() Plan { return f.plan }

// CycleForecast is what a Cycle's Delivery brings: its Plan, whether it has one, its
// Grocery List, and that list's lines Put away by the Plan's freezer splits.
type CycleForecast struct {
	Plan    Plan
	Planned bool
	List    GroceryList
	Put     []PutAwayLine
}

// Cycle is the CycleForecast of the Cycle `id`: its Grocery List the Fixed lines once its
// Delivery is ordered or put away, and until then what its Plan needs beyond the stock
// the forecast holds as its Delivery arrives, before it brings anything. A Cycle not
// among the Kitchen's has none.
func (f KitchenForecast) Cycle(id int64) CycleForecast {
	i := slices.IndexFunc(f.k.Cycles, func(c PlannedCycle) bool { return c.Cycle.ID == id })
	if i < 0 {
		return CycleForecast{}
	}
	c := f.k.Cycles[i]
	out := CycleForecast{Plan: c.Plan, Planned: c.Planned, List: c.Plan.GroceryList(nil)}
	out.List.Lines = c.Fixed
	if c.Cycle.Delivery.State == Tentative {
		out.List.Lines = f.walk(c.Cycle.Delivery.Arrives(), 0).lists[id]
	}
	out.Put = PutAway(out.List.Lines, c.Plan.FreezerSplits)
	return out
}

// Through is the forecast walked from UpTo through `t`: a Slot at `t` included.
func (f KitchenForecast) Through(t time.Time) Walked { return f.walk(t, 0) }

// AtSlot is what the forecast holds as the Slot `s` comes, before anything at its own
// time happens: of each Stock Item, and its Portion Lots, the Portions the Plans prepare
// by then by PlannedID. The Cycle whose Slots hold `s` has its own Delivery, while
// tentative, bring nothing: what is missing then is what its Grocery List buys.
func (f KitchenForecast) AtSlot(s Slot) (map[StockKey]Quantity, []PortionLot) {
	var own int64
	for _, c := range f.k.Cycles {
		if slices.ContainsFunc(c.Cycle.Slots(f.k.Times), s.Equal) {
			own = c.Cycle.ID
		}
	}
	w := f.walk(s.At(f.k.Times).Add(-time.Nanosecond), own)
	end := w.ledger.WriteAt(s.At(f.k.Times))
	return w.ledger.stock(end), PortionLots(w.portions, w.ledger.PortionsAt(end))
}

// walk is the forecast walked from UpTo through `to`, the tentative Delivery of the Cycle
// `own`, if any, bringing nothing.
func (f KitchenForecast) walk(to time.Time, own int64) Walked {
	lists := map[int64][]GroceryLine{}
	var arrived []Arriving
	var arrivals []Arrival
	for _, c := range f.k.Cycles {
		d := c.Cycle.Delivery
		if d.State == Arrived {
			continue // the Ledger has it
		}
		a := Arrival{At: d.Arrives(), Ordered: d.State == Ordered}
		if a.Ordered {
			a.Put = PutAway(c.Fixed, c.Plan.FreezerSplits)
		}
		a.arrive = func(stock map[StockKey]Quantity) []PutAwayLine {
			lines := c.Fixed
			if !a.Ordered {
				lines = c.Plan.GroceryList(stock).Lines
				lists[c.Cycle.ID] = lines
			}
			arrived = append(arrived, Arriving{Cycle: c.Cycle.ID, Lines: lines})
			if !a.Ordered && c.Cycle.ID == own {
				return nil
			}
			return PutAway(lines, c.Plan.FreezerSplits)
		}
		arrivals = append(arrivals, a)
	}
	w := f.k.Ledger.walk(f.plan, f.k.MadeFrom, arrivals, f.k.Times, f.k.UpTo, to)
	w.Arrivals, w.lists, w.known, w.times = arrived, lists, f.k.Known, f.k.Times
	w.portions = slices.Clone(f.k.Portions)
	for _, p := range w.Made {
		w.portions = append(w.portions, Portion{ID: PlannedID(p.Planned), Name: p.Name, Nutrition: p.Nutrition})
	}
	return w
}

// Arriving is a Delivery of the Cycle Cycle arriving in a walk, with the Grocery List
// Lines it brings.
type Arriving struct {
	Cycle int64
	Lines []GroceryLine
}

// Walked is the Kitchen Forecast walked to a moment: the Movements Written, in the order
// they happen, the Portions Made (Ledger.UpToNow), and the Deliveries that arrive, in the
// order they do.
type Walked struct {
	Written  []Movement
	Made     []PreparedPortion
	Arrivals []Arriving
	ledger   Ledger
	takes    map[int64]map[int64][]StorageLocation
	lists    map[int64][]GroceryLine
	portions []Portion
	known    []Ingredient
	times    Times
}

// Thaws are the Thaws on the evening of `day`, at its dinner's time, recorded already or
// walked, in the order they happen.
func (w Walked) Thaws(day time.Time) []Thaw {
	from := Slot{On: day, Kind: Dinner}.At(w.times)
	until := Slot{On: day.AddDate(0, 0, 1), Kind: Dinner}.At(w.times)
	var thawed []Movement
	for _, m := range w.ledger.movements {
		if m.Cause == Thawed && !m.At.Before(from) && m.At.Before(until) {
			thawed = append(thawed, m)
		}
	}
	return ThawsOf(thawed, w.known, w.portions)
}

// TakesFrom is where the Prep Session `ps` takes each of its Ingredients from in the walk
// (Ledger.TakesFrom), nil for one the walk doesn't reach.
func (w Walked) TakesFrom(ps PrepSession) map[int64][]StorageLocation { return w.takes[ps.ID] }
