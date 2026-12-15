package domain

import (
	"slices"
	"time"
)

// KitchenNow is what the Kitchen Forecast is carried forward from. Portions and
// Ingredients are those its Ledger names. Cycles are the open ones, in Delivery order,
// their Plans without Deviations, which Forecast lays over them.
type KitchenNow struct {
	Ledger               KitchenLedger
	BroughtUpTo          time.Time
	PortionIDByPlannedID map[int64]int64
	Portions             []Portion
	Ingredients          []Ingredient
	Times                SlotTimesByDay
	Cycles               []PlannedCycle
	Deviations           []Deviation
}

// PlannedCycle's Plan is as far as the Cycle lasts, its freezer splits those in force.
// FixedLines are its Grocery List's once its Delivery is ordered or put away.
type PlannedCycle struct {
	Cycle      Cycle
	Plan       Plan
	HasPlan    bool
	FixedLines []GroceryLine
}

// KitchenForecast carries a KitchenNow's Ledger forward by one walk of every Cycle's Plan
// together and of the Deliveries not put away yet. One ordered brings its FixedLines, one
// tentative its Grocery List against the stock held as it arrives.
type KitchenForecast struct {
	k    KitchenNow
	plan Plan
}

func Forecast(k KitchenNow) KitchenForecast {
	plans := make([]Plan, len(k.Cycles))
	for i, c := range k.Cycles {
		plans[i] = c.Plan
	}
	k.Cycles = slices.Clone(k.Cycles)
	for i, p := range WithDeviations(k.Deviations, k.PortionIDByPlannedID, plans...) {
		k.Cycles[i].Plan = p
	}
	f := KitchenForecast{k: k}
	for _, c := range k.Cycles {
		f.plan.PrepSessions = append(f.plan.PrepSessions, c.Plan.PrepSessions...)
		f.plan.UnslottedPortions = append(f.plan.UnslottedPortions, c.Plan.UnslottedPortions...)
	}
	return f
}

// Plan is every Cycle's Plan together, their Deviations laid over them, without their
// freezer splits.
func (f KitchenForecast) Plan() Plan { return f.plan }

// CycleForecast's PutAwayLines are List's, by Plan's freezer splits.
type CycleForecast struct {
	Plan         Plan
	HasPlan      bool
	List         GroceryList
	PutAwayLines []PutAwayLine
}

// CycleForecast's List is the Fixed lines once the Delivery is ordered or put away, and
// until then what the Plan needs beyond the stock held as it arrives, before it brings
// anything. A Cycle not among the KitchenNow's has none.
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
	out.PutAwayLines = c.Plan.PutAway(out.List.Lines)
	return out
}

// Through includes a Slot at `t`.
func (f KitchenForecast) Through(t time.Time) Walk { return f.walk(t, 0) }

// AtSlot is what `f` holds as `s` comes, before anything at its time happens, a Portion
// prepared by then by PlannedID. The tentative Delivery of the Cycle `s` is of brings
// nothing: what is missing then is what its Grocery List buys.
func (f KitchenForecast) AtSlot(s Slot) (map[StockKey]Quantity, []PortionLot) {
	var ownCycleID int64
	for _, c := range f.k.Cycles {
		if slices.ContainsFunc(c.Cycle.Slots(f.k.Times), s.Equal) {
			ownCycleID = c.Cycle.ID
		}
	}
	w := f.walk(s.At(f.k.Times).Add(-time.Nanosecond), ownCycleID)
	end := w.ledger.writeAt(s.At(f.k.Times))
	return w.ledger.stock(end), PortionLots(w.portions, w.ledger.PortionLocationsAt(end))
}

// walk has the tentative Delivery of the Cycle `ownCycleID`, 0 for none, bring nothing.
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
			a.PutAwayLines = c.Plan.PutAway(c.FixedLines)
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
			return c.Plan.PutAway(lines)
		}
		arrivals = append(arrivals, a)
	}
	w := f.k.Ledger.walk(f.plan, f.k.PortionIDByPlannedID, arrivals, f.k.Times, f.k.BroughtUpTo, to)
	w.Arrivals, w.lists, w.known, w.times = arrived, lists, f.k.Ingredients, f.k.Times
	w.portions = append(slices.Clone(f.k.Portions), w.Prepared...)
	return w
}

type ArrivingDelivery struct {
	CycleID int64
	Lines   []GroceryLine
}

// Walk's Written and Arrivals are in the order they happen, its Prepared by PlannedID.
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

// Thaws are those on the evening of `day`, recorded already or walked, in the order
// they happen.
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

// TakesFrom is nil for a Prep Session the walk doesn't reach.
func (w Walk) TakesFrom(ps PrepSession) map[int64][]StorageLocation { return w.takes[ps.ID] }
