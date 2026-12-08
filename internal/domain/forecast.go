package domain

import (
	"slices"
	"time"
)

// KitchenNow is what the Kitchen Forecast is carried forward from: the Kitchen Ledger as
// recorded, how far it has been brought up to now (BroughtUpTo), the Portion each Planned
// Portion was prepared as, the Portions and Ingredients its Movements name, the Slot
// times, the open Cycles, in Delivery order, and the Exceptions standing, which the
// forecast lays over their Plans.
type KitchenNow struct {
	Ledger               KitchenLedger
	BroughtUpTo          time.Time
	PortionIDByPlannedID map[int64]int64
	Portions             []Portion
	Ingredients          []Ingredient
	Times                SlotTimesByDay
	Cycles               []PlannedCycle
	Exceptions           []Exception
}

// PlannedCycle is a Cycle with its Plan, its freezer splits those in force, as far as it
// lasts, whether it has a Plan at all (HasPlan), and its Grocery List's Fixed lines
// (FixedLines) once its Delivery is ordered or put away.
type PlannedCycle struct {
	Cycle      Cycle
	Plan       Plan
	HasPlan    bool
	FixedLines []GroceryLine
}

// KitchenForecast is the Kitchen Forecast of a KitchenNow: its Ledger carried forward
// from BroughtUpTo by one walk (KitchenLedger.MovementsUpTo) of every Cycle's Plan
// together and of the Deliveries not put away yet. A Delivery ordered brings its Fixed
// lines, and one still tentative its Grocery List against the stock the walk holds as
// it arrives.
type KitchenForecast struct {
	k    KitchenNow
	plan Plan
}

// Forecast is the Kitchen Forecast of `k`, every Plan in it `k`'s with its Exceptions
// laid over them (WithExceptions).
func Forecast(k KitchenNow) KitchenForecast {
	plans := make([]Plan, len(k.Cycles))
	for i, c := range k.Cycles {
		plans[i] = c.Plan
	}
	k.Cycles = slices.Clone(k.Cycles)
	for i, p := range WithExceptions(k.Exceptions, plans...) {
		k.Cycles[i].Plan = p
	}
	f := KitchenForecast{k: k}
	for _, c := range k.Cycles {
		f.plan.PrepSessions = append(f.plan.PrepSessions, c.Plan.PrepSessions...)
		f.plan.UnslottedPortions = append(f.plan.UnslottedPortions, c.Plan.UnslottedPortions...)
	}
	return f
}

// Plan is what every Cycle's Plan plans together.
func (f KitchenForecast) Plan() Plan { return f.plan }

// CycleForecast is what a Cycle's Delivery brings: its Plan, whether it has one
// (HasPlan), its Grocery List, and that list's lines put away (PutAwayLines) by the
// Plan's freezer splits.
type CycleForecast struct {
	Plan         Plan
	HasPlan      bool
	List         GroceryList
	PutAwayLines []PutAwayLine
}

// CycleForecast is the CycleForecast of the Cycle `cycleID`: its Grocery List the Fixed
// lines once its Delivery is ordered or put away, and until then what its Plan needs
// beyond the stock the forecast holds as its Delivery arrives, before it brings anything.
// A Cycle not among the KitchenNow's Cycles has none.
func (f KitchenForecast) CycleForecast(cycleID int64) CycleForecast {
	i := slices.IndexFunc(f.k.Cycles, func(c PlannedCycle) bool { return c.Cycle.ID == cycleID })
	if i < 0 {
		return CycleForecast{}
	}
	c := f.k.Cycles[i]
	out := CycleForecast{Plan: c.Plan, HasPlan: c.HasPlan, List: c.Plan.GroceryList(nil)}
	out.List.Lines = c.FixedLines
	if c.Cycle.Delivery.State == Tentative {
		out.List.Lines = f.walk(c.Cycle.Delivery.Arrives(), 0).lists[cycleID]
	}
	out.PutAwayLines = PutAway(out.List.Lines, c.Plan.FreezerSplits)
	return out
}

// Through is the forecast walked from BroughtUpTo through `t`: a Slot at `t` included.
func (f KitchenForecast) Through(t time.Time) Walk { return f.walk(t, 0) }

// AtSlot is what the forecast holds as the Slot `s` comes, before anything at its own
// time happens: of each Stock Item, and its Portion Lots, the Portions the Plans prepare
// by then by PlannedID. The Cycle whose Slots hold `s` has its own Delivery, while
// tentative, bring nothing: what is missing then is what its Grocery List buys.
func (f KitchenForecast) AtSlot(s Slot) (map[StockKey]Quantity, []PortionLot) {
	var ownCycleID int64
	for _, c := range f.k.Cycles {
		if slices.ContainsFunc(c.Cycle.Slots(f.k.Times), s.Equal) {
			ownCycleID = c.Cycle.ID
		}
	}
	w := f.walk(s.At(f.k.Times).Add(-time.Nanosecond), ownCycleID)
	end := w.ledger.WriteAt(s.At(f.k.Times))
	return w.ledger.stock(end), PortionLots(w.portions, w.ledger.PortionLocationsAt(end))
}

// walk is the forecast walked from BroughtUpTo through `to`, the tentative Delivery of
// the Cycle `ownCycleID`, if any, bringing nothing.
func (f KitchenForecast) walk(to time.Time, ownCycleID int64) Walk {
	lists := map[int64][]GroceryLine{}
	var arrived []ArrivingDelivery
	var arrivals []Arrival
	for _, c := range f.k.Cycles {
		d := c.Cycle.Delivery
		if d.State == Arrived {
			continue // the Ledger has it
		}
		a := Arrival{At: d.Arrives(), Ordered: d.State == Ordered}
		if a.Ordered {
			a.PutAwayLines = PutAway(c.FixedLines, c.Plan.FreezerSplits)
		}
		a.arrive = func(stock map[StockKey]Quantity) []PutAwayLine {
			lines := c.FixedLines
			if !a.Ordered {
				lines = c.Plan.GroceryList(stock).Lines
				lists[c.Cycle.ID] = lines
			}
			arrived = append(arrived, ArrivingDelivery{CycleID: c.Cycle.ID, Lines: lines})
			if !a.Ordered && c.Cycle.ID == ownCycleID {
				return nil
			}
			return PutAway(lines, c.Plan.FreezerSplits)
		}
		arrivals = append(arrivals, a)
	}
	w := f.k.Ledger.walk(f.plan, f.k.PortionIDByPlannedID, arrivals, f.k.Times, f.k.BroughtUpTo, to)
	w.Arrivals, w.lists, w.known, w.times = arrived, lists, f.k.Ingredients, f.k.Times
	w.portions = append(slices.Clone(f.k.Portions), w.Prepared...)
	return w
}

// ArrivingDelivery is a Delivery of the Cycle whose id is CycleID, arriving in a walk,
// with the Grocery List Lines it brings.
type ArrivingDelivery struct {
	CycleID int64
	Lines   []GroceryLine
}

// Walk is the Kitchen Forecast walked to a moment: the Movements Written, in the order
// they happen, the Portions Prepared (KitchenLedger.MovementsUpTo), and the Deliveries
// that arrive, in the order they do.
type Walk struct {
	Written  []Movement
	Prepared []Portion
	Arrivals []ArrivingDelivery
	ledger   KitchenLedger
	takes    map[int64]map[int64][]StorageLocation
	lists    map[int64][]GroceryLine
	portions []Portion
	known    []Ingredient
	times    SlotTimesByDay
}

// Thaws are the Thaws on the evening of `day`, at its dinner's time, recorded already or
// walked, in the order they happen.
func (w Walk) Thaws(day time.Time) []Thaw {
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
// (KitchenLedger.TakesFrom), nil for one the walk doesn't reach.
func (w Walk) TakesFrom(ps PrepSession) map[int64][]StorageLocation { return w.takes[ps.ID] }
