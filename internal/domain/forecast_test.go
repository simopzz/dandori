package domain_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// skyr is an Ingredient kept in the fridge, weighed to the tenth of a gram.
var skyr = domain.Ingredient{ID: 4, Name: "skyr", Unit: domain.Grams, UsualLocation: domain.Fridge}

// plannedCycle is the Cycle `id` whose Delivery comes on the day of November `on` from
// `from` to `to` o'clock, in `state`, lasting to the day `ends`, Until `until` when not
// zero, planning `sessions`.
func plannedCycle(id int64, on, from, to, ends int, state domain.DeliveryState, until time.Time, sessions ...domain.PrepSession) domain.PlannedCycle {
	c := domain.Cycle{ID: id, Delivery: domain.Delivery{On: day(on), From: domain.TimeOfDay(from * 60), To: domain.TimeOfDay(to * 60), State: state}, Ends: day(ends), Until: until}
	return domain.PlannedCycle{Cycle: c, Plan: domain.Plan{PrepSessions: sessions}, HasPlan: len(sessions) > 0}
}

// countedOn1 is the Counts on the 1st that the fridge holds `quantity` of each `ings`.
func countedOn1(quantity float64, ings ...domain.Ingredient) []domain.Movement {
	var ms []domain.Movement
	for _, ing := range ings {
		ms = append(ms, domain.Movement{At: at(1, "10:00"), StockKey: key(ing, domain.Fridge), Change: grams(quantity), Cause: domain.Counted, Stated: grams(quantity)})
	}
	return ms
}

// fridgeLedger is the Ledger of countedOn1.
func fridgeLedger(quantity float64, ings ...domain.Ingredient) domain.KitchenLedger {
	return domain.NewLedger(countedOn1(quantity, ings...))
}

// line is a Grocery List line buying `quantity` of `ing`.
func line(ing domain.Ingredient, quantity float64) domain.GroceryLine {
	return domain.GroceryLine{Ingredient: ing, Quantity: grams(quantity)}
}

// Walking the forecast from Monday to Saturday records what walking it to Wednesday does,
// then what walking on from there does: how far the kitchen was brought up to now changes
// nothing it will hold.
func TestTheKitchenForecastWalksTheSameFromWhereverItWasRecorded(t *testing.T) {
	tue, thu, fri := slot(3, domain.Lunch), slot(5, domain.Dinner), slot(6, domain.Lunch)
	k := domain.KitchenNow{
		Ledger: fridgeLedger(500, breast), BroughtUpTo: at(2, "10:00"), Times: domain.DefaultSlotTimes,
		Cycles: []domain.PlannedCycle{
			plannedCycle(1, 2, 8, 9, 4, domain.Arrived, at(5, "19:00"), session(11, tue, breast, 300, planned(1, domain.Fridge, &thu))),
			plannedCycle(2, 5, 18, 19, 8, domain.Tentative, time.Time{}, session(21, fri, breast, 600, planned(2, domain.Fridge, nil))),
		},
	}
	whole := domain.Forecast(k).Through(at(7, "21:00"))

	first := domain.Forecast(k).Through(at(4, "21:00"))
	k.Ledger, k.BroughtUpTo = domain.NewLedger(slices.Concat(countedOn1(500, breast), first.Written)), at(4, "21:00")
	k.PortionIDByPlannedID = map[int64]int64{}
	for _, p := range first.Prepared {
		k.PortionIDByPlannedID[domain.PlannedID(p.ID)] = p.ID
	}
	rest := domain.Forecast(k).Through(at(7, "21:00"))

	if got := slices.Concat(first.Written, rest.Written); !reflect.DeepEqual(got, whole.Written) {
		t.Errorf("Through(Wednesday) then on = %+v,\nwant %+v", got, whole.Written)
	}
	if got := slices.Concat(first.Arrivals, rest.Arrivals); !reflect.DeepEqual(got, whole.Arrivals) {
		t.Errorf("arrivals = %+v, want %+v", got, whole.Arrivals)
	}
	if want := []domain.ArrivingDelivery{{CycleID: 2, Lines: []domain.GroceryLine{line(breast, 400)}}}; !reflect.DeepEqual(whole.Arrivals, want) {
		t.Errorf("Thursday's tentative Delivery brings %+v, want %+v: 600 g less the 200 g Tuesday leaves", whole.Arrivals, want)
	}
}

// A Cycle's own tentative Delivery brings nothing to its own forecast, so its Grocery
// List is what its Plan needs beyond what the forecast holds at its first Slot: 600 g of
// chicken breast less the 200 g held is 400 g. Walked for anyone else, the Delivery
// arrives with those 400 g.
func TestACyclesOwnTentativeDeliveryDoesntChangeItsOwnList(t *testing.T) {
	first := slot(5, domain.Dinner)
	c := plannedCycle(2, 5, 18, 19, 8, domain.Tentative, time.Time{}, session(21, slot(6, domain.Lunch), breast, 600, planned(2, domain.Fridge, nil)))
	f := domain.Forecast(domain.KitchenNow{Ledger: fridgeLedger(200, breast), BroughtUpTo: at(2, "10:00"), Times: domain.DefaultSlotTimes, Cycles: []domain.PlannedCycle{c}})
	held, _ := f.AtSlot(first)
	list := f.CycleForecast(2).List.Lines
	if want := c.Plan.GroceryList(held).Lines; !reflect.DeepEqual(list, want) || !reflect.DeepEqual(list, []domain.GroceryLine{line(breast, 400)}) {
		t.Errorf("List = %+v, want %+v, what the Plan needs beyond its first Slot's 200 g", list, want)
	}
	arrived := f.Through(first.At(domain.DefaultSlotTimes)).Arrivals
	if want := []domain.ArrivingDelivery{{CycleID: 2, Lines: list}}; !reflect.DeepEqual(arrived, want) {
		t.Errorf("Through(first Slot) arrivals = %+v, want %+v", arrived, want)
	}
}

// The next Cycle's list counts what the earlier tentative Delivery brings: Thursday buys
// 51 g of skyr for the 50.5 g it needs, so Monday's 100.5 g needs 100 g.
func TestATentativeDeliveryBringsItsGroceryListToTheCyclesAfterIt(t *testing.T) {
	fri, tue := slot(6, domain.Lunch), slot(10, domain.Lunch)
	k := domain.KitchenNow{
		Ledger: fridgeLedger(200, breast), BroughtUpTo: at(2, "10:00"), Times: domain.DefaultSlotTimes,
		Cycles: []domain.PlannedCycle{
			plannedCycle(2, 5, 18, 19, 8, domain.Tentative, at(9, "19:00"),
				session(21, fri, breast, 600, planned(2, domain.Fridge, nil)), session(22, fri, skyr, 50.5, planned(3, domain.Fridge, nil))),
			plannedCycle(3, 9, 18, 19, 12, domain.Tentative, time.Time{}, session(31, tue, skyr, 100.5, planned(4, domain.Fridge, nil))),
		},
	}
	f := domain.Forecast(k)
	if got, want := f.CycleForecast(2).List.Lines, []domain.GroceryLine{line(breast, 400), line(skyr, 51)}; !reflect.DeepEqual(got, want) {
		t.Errorf("Thursday's list = %+v, want %+v", got, want)
	}
	if got, want := f.CycleForecast(3).List.Lines, []domain.GroceryLine{line(skyr, 100)}; !reflect.DeepEqual(got, want) {
		t.Errorf("Monday's list = %+v, want %+v: the half gram left from Thursday's counts", got, want)
	}
}

// An ordered Delivery brings its fixed lines, put away by its Plan's freezer splits, to
// its own forecast too.
func TestAnOrderedDeliveryBringsItsFixedLines(t *testing.T) {
	c := plannedCycle(2, 5, 18, 19, 8, domain.Ordered, time.Time{}, session(21, slot(6, domain.Lunch), breast, 600, planned(2, domain.Fridge, nil)))
	c.FixedLines = []domain.GroceryLine{line(breast, 400), line(peas, 200)}
	c.Plan.FreezerSplits = []domain.FreezerSplit{{Ingredient: breast, Quantity: grams(300)}}
	f := domain.Forecast(domain.KitchenNow{Ledger: fridgeLedger(100, breast), BroughtUpTo: at(2, "10:00"), Times: domain.DefaultSlotTimes, Cycles: []domain.PlannedCycle{c}})
	got := f.CycleForecast(2)
	if !reflect.DeepEqual(got.List.Lines, c.FixedLines) {
		t.Errorf("List = %+v, want the fixed lines %+v", got.List.Lines, c.FixedLines)
	}
	wantPut := []domain.PutAwayLine{
		{Ingredient: breast, Quantity: grams(100), Location: domain.Fridge},
		{Ingredient: breast, Quantity: grams(300), Location: domain.Freezer},
		{Ingredient: peas, Quantity: grams(200), Location: domain.Freezer},
	}
	if !reflect.DeepEqual(got.PutAwayLines, wantPut) {
		t.Errorf("PutAwayLines = %+v, want %+v", got.PutAwayLines, wantPut)
	}
	held, _ := f.AtSlot(slot(5, domain.Dinner))
	if want := stock(200, 300, 200); !reflect.DeepEqual(held, want) {
		t.Errorf("AtSlot() = %+v, want %+v", held, want)
	}
}

// The evening before Thursday's lunch thaws the frozen chicken breast it needs unless an
// ordered Delivery due before that lunch brings it fresh. A tentative one isn't held:
// tonight can't know what it will bring.
func TestAnEveningThawHoldsOnlyAnOrderedDeliveryDueAfterIt(t *testing.T) {
	lunch := slot(5, domain.Lunch)
	for _, tt := range []struct {
		state  domain.DeliveryState
		thawed bool
	}{{domain.Ordered, false}, {domain.Tentative, true}} {
		t.Run(string(tt.state), func(t *testing.T) {
			c := plannedCycle(2, 5, 9, 10, 8, tt.state, time.Time{}, session(21, lunch, breast, 500, planned(2, domain.Fridge, nil)))
			if tt.state == domain.Ordered {
				c.FixedLines = []domain.GroceryLine{line(breast, 500)}
			}
			frozen := domain.NewLedger([]domain.Movement{{At: at(1, "10:00"), StockKey: key(breast, domain.Freezer), Change: grams(300), Cause: domain.Counted, Stated: grams(300)}})
			w := domain.Forecast(domain.KitchenNow{Ledger: frozen, BroughtUpTo: at(2, "10:00"), Times: domain.DefaultSlotTimes, Ingredients: []domain.Ingredient{breast}, Cycles: []domain.PlannedCycle{c}}).Through(at(4, "21:00"))
			var want []domain.Thaw
			if tt.thawed {
				want = []domain.Thaw{domain.StockThaw(lunch, 21, breast, grams(300))}
			}
			if got := w.Thaws(day(4)); !reflect.DeepEqual(got, want) {
				t.Errorf("Thaws(Wednesday) = %+v, want %+v", got, want)
			}
		})
	}
}

// The forecast at a Slot is what the kitchen holds as it comes: the Prep Sessions before
// it, from how far the kitchen was brought up to now, have used up their stock and
// prepared their Portions, held as Portion Lots by PlannedID until eaten, and the
// Portions without a Slot it puts in Slots before it are eaten. Nothing at the Slot
// itself has happened.
func TestTheKitchenForecastAtASlot(t *testing.T) {
	at5 := slot(5, domain.Breakfast)
	lasagne := func(ids ...int64) domain.PortionLot {
		return domain.PortionLot{Name: "lasagne", Location: domain.Freezer, IDs: ids}
	}
	breastLot := func(location domain.StorageLocation, ids ...int64) domain.PortionLot {
		return domain.PortionLot{Name: "chicken breast", Location: location, IDs: ids}
	}
	tests := []struct {
		name  string
		plan  domain.Plan
		stock domain.Quantity
		lots  []domain.PortionLot
	}{
		{"no Plan: what the kitchen holds now", domain.Plan{}, grams(500), []domain.PortionLot{lasagne(7, 8, 9)}},
		{"a Prep Session to come uses up its stock", domain.Plan{PrepSessions: []domain.PrepSession{session(1, slot(4, domain.Dinner), breast, 300, planned(1, domain.Fridge, in(slot(4, domain.Dinner))))}},
			grams(200), []domain.PortionLot{lasagne(7, 8, 9)}},
		{"and never below nothing", domain.Plan{PrepSessions: []domain.PrepSession{session(1, slot(4, domain.Dinner), breast, 900, planned(1, domain.Fridge, in(slot(4, domain.Dinner))))}},
			0, []domain.PortionLot{lasagne(7, 8, 9)}},
		{"one before the kitchen was brought up to now changes nothing", domain.Plan{PrepSessions: []domain.PrepSession{session(1, slot(3, domain.Breakfast), breast, 300, planned(1, domain.Fridge, nil))}},
			grams(500), []domain.PortionLot{lasagne(7, 8, 9)}},
		{"nor its own Prep Session", domain.Plan{PrepSessions: []domain.PrepSession{session(1, at5, breast, 300, planned(1, domain.Fridge, nil))}},
			grams(500), []domain.PortionLot{lasagne(7, 8, 9)}},
		{"its Portions not eaten before the Slot are held, by PlannedID", domain.Plan{PrepSessions: []domain.PrepSession{session(1, slot(4, domain.Dinner), breast, 100,
			planned(1, domain.Fridge, in(slot(4, domain.Dinner))), planned(2, domain.Fridge, in(slot(5, domain.Dinner))), planned(3, domain.Freezer, nil))}},
			grams(200), []domain.PortionLot{breastLot(domain.Fridge, -2), breastLot(domain.Freezer, -3), lasagne(7, 8, 9)}},
		{"a Portion without a Slot eaten before the Slot is gone", domain.Plan{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 8, Slot: slot(4, domain.Lunch)}}},
			grams(500), []domain.PortionLot{lasagne(7, 9)}},
		{"one eaten at the Slot is left, thawed for it the evening before", domain.Plan{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 8, Slot: at5}}},
			grams(500), []domain.PortionLot{{Name: "lasagne", Location: domain.Fridge, IDs: []int64{8}}, lasagne(7, 9)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms := countedOn1(500, breast)
			ms = append(ms, domain.NewLedger(ms).AddPortions(at(1, "11:00"), domain.Freezer, []int64{7, 8, 9}, ""))
			c := plannedCycle(1, 2, 8, 9, 8, domain.Arrived, time.Time{})
			c.Plan = tt.plan
			f := domain.Forecast(domain.KitchenNow{
				Ledger: domain.NewLedger(ms), BroughtUpTo: at(3, "10:00"), Times: domain.DefaultSlotTimes, Cycles: []domain.PlannedCycle{c},
				Portions: []domain.Portion{{ID: 7, Name: "lasagne"}, {ID: 8, Name: "lasagne"}, {ID: 9, Name: "lasagne"}},
			})
			stock, lots := f.AtSlot(at5)
			if got := stock[key(breast, domain.Fridge)]; got != tt.stock {
				t.Errorf("AtSlot() holds %v g of chicken breast, want %v", got.Number(), tt.stock.Number())
			}
			if !reflect.DeepEqual(lots, tt.lots) {
				t.Errorf("AtSlot() lots = %+v, want %+v", lots, tt.lots)
			}
		})
	}
}
