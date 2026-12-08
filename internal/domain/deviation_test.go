package domain_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// skips is the Deviations skipping each of `slots`.
func skips(slots ...domain.Slot) []domain.Deviation {
	var out []domain.Deviation
	for _, s := range slots {
		out = append(out, domain.Deviation{Slot: s, Kind: domain.Skipped})
	}
	return out
}

// freed is the Planned Portion `id` in the fridge whose Slot a Deviation emptied.
func freed(id int64) domain.PlannedPortion {
	return domain.PlannedPortion{ID: id, Location: domain.Fridge, Freed: true}
}

// Laid over a Plan, a Deviation empties its Slot, taking the Prep Session at it, so the
// Slots that one's other Portions filled hold nothing, in whichever Cycle's Plan they
// are. A Portion that filled the Slot from elsewhere is left without one. Here rice is
// set out at Friday's lunch for three Portions: that lunch's, its dinner's, and one the
// next Cycle's Plan puts at Sunday's lunch; a lasagne fills Friday's snack.
func TestThePlanWithDeviationsLaidOverIt(t *testing.T) {
	lunch, snack, dinner, sunday := slot(6, domain.Lunch), slot(6, domain.Snack), slot(6, domain.Dinner), slot(8, domain.Lunch)
	plans := func() []domain.Plan {
		return []domain.Plan{
			{
				PrepSessions:      []domain.PrepSession{session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), planned(12, domain.Fridge, in(dinner)), planned(13, domain.Fridge, nil))},
				UnslottedPortions: []domain.UnslottedPortion{{PortionID: 7, Slot: snack}},
			},
			{UnslottedPortions: []domain.UnslottedPortion{{PortionID: domain.PlannedID(13), Slot: sunday}}},
		}
	}
	lasagne := []domain.UnslottedPortion{{PortionID: 7, Slot: snack}}
	tests := []struct {
		name       string
		deviations []domain.Deviation
		want       []domain.Plan
	}{
		{"none, or one removed, leaves the Plans as they are", nil, plans()},
		{"on the Slot that cooks, its Prep Session goes, and every Slot its Portions filled is empty", skips(lunch),
			[]domain.Plan{{UnslottedPortions: lasagne}, {}}},
		{"on a Slot a Prep Session's later Portion fills, only that Slot is empty", skips(dinner),
			[]domain.Plan{
				{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), freed(12), planned(13, domain.Fridge, nil))}, UnslottedPortions: lasagne},
				plans()[1],
			}},
		{"on a Slot a Portion the kitchen holds fills, only that Slot is empty", skips(snack),
			[]domain.Plan{{PrepSessions: plans()[0].PrepSessions}, plans()[1]}},
		{"on a Slot no Plan fills, nothing changes", skips(slot(7, domain.Lunch)), plans()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := plans()
			if got := domain.WithDeviations(tt.deviations, nil, given...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WithDeviations() = %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(given, plans()) {
				t.Errorf("WithDeviations() changed the Plans it was given: %+v", given)
			}
		})
	}
}

// A Portion a Deviation freed is not one made for after the Cycle.
func TestAFreedPortionIsNotMadeForAfterTheCycle(t *testing.T) {
	lunch := slot(6, domain.Lunch)
	plan := domain.Plan{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100, freed(11), planned(12, domain.Fridge, nil))}}
	if lots := plan.LotsForAfterCycle(); len(lots) != 1 || !reflect.DeepEqual(lots[0].IDs, []int64{domain.PlannedID(12)}) {
		t.Errorf("LotsForAfterCycle() = %+v, want only Planned Portion 12", lots)
	}
}

// The walk writes nothing for a Slot with a Deviation: Friday's lunch needs breast thawed
// on Thursday evening, and with the lunch skipped nothing is thawed, used up, prepared
// or eaten.
func TestTheWalkWritesNothingForAnExceptedSlot(t *testing.T) {
	lunch := slot(6, domain.Lunch)
	k := domain.KitchenNow{
		Ledger:      domain.NewLedger([]domain.Movement{holds(breast, domain.Freezer, 400)}),
		BroughtUpTo: at(5, "12:00"), Times: domain.DefaultSlotTimes, Ingredients: []domain.Ingredient{breast},
		Cycles: []domain.PlannedCycle{{
			Cycle: domain.Cycle{ID: 1, Delivery: domain.Delivery{On: at(4, "00:00"), State: domain.Arrived}, Ends: at(6, "00:00")},
			Plan:  domain.Plan{PrepSessions: []domain.PrepSession{session(1, lunch, breast, 300, planned(11, domain.Fridge, in(lunch)))}}, HasPlan: true,
		}},
	}
	if written := domain.Forecast(k).Through(at(6, "23:00")).Written; len(written) != 4 {
		t.Fatalf("with no Deviation the walk writes %+v, want thawed, used up, prepared and eaten", written)
	}
	k.Deviations = skips(lunch)
	if written := domain.Forecast(k).Through(at(6, "23:00")).Written; len(written) != 0 {
		t.Errorf("with the lunch skipped the walk writes %+v, want nothing", written)
	}
}

// A freezer split holds back what Prep Sessions need later: here 600 g of breast, 300 g
// fresh for Friday's lunch and 300 g frozen for Sunday's. With Sunday's skipped, the 300
// g its Delivery then brings is the lunch's, so none is frozen; ordered before, the other
// 300 g comes all the same and is frozen, not left to spoil. With Friday's skipped,
// Sunday's is still frozen.
func TestADeviationFreezesNothingForThePrepSessionItEmpties(t *testing.T) {
	friday, sunday := slot(6, domain.Lunch), slot(8, domain.Lunch)
	plan := domain.Plan{
		PrepSessions: []domain.PrepSession{
			session(2, sunday, breast, 300, planned(12, domain.Fridge, in(sunday))),
			session(1, friday, breast, 300, planned(11, domain.Fridge, in(friday))),
		},
		FreezerSplits: []domain.FreezerSplit{{Ingredient: breast, Quantity: grams(300)}},
	}
	tests := []struct {
		name              string
		skipped           []domain.Slot
		brings            float64
		frozen, shownToGo domain.Quantity
	}{
		{"no Deviation", nil, 600, grams(300), grams(300)},
		{"no Deviation, 200 g in the kitchen already", nil, 400, grams(300), grams(300)},
		{"the frozen one's skipped", []domain.Slot{sunday}, 300, 0, 0},
		{"the frozen one's skipped once ordered", []domain.Slot{sunday}, 600, grams(300), 0},
		{"the fresh one's skipped", []domain.Slot{friday}, 300, grams(300), grams(300)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := domain.WithDeviations(skips(tt.skipped...), nil, plan)[0]
			var frozen, shown domain.Quantity
			for _, l := range p.PutAway([]domain.GroceryLine{{Ingredient: breast, Quantity: grams(tt.brings)}}) {
				if l.Location == domain.Freezer {
					frozen += l.Quantity
				}
			}
			for _, fs := range p.NeededSplits() {
				shown += fs.Quantity
			}
			if frozen != tt.frozen || shown != tt.shownToGo {
				t.Errorf("%v go to the freezer, %v needed there, want %v and %v", frozen, shown, tt.frozen, tt.shownToGo)
			}
		})
	}
}

// The Plan relies on a Deviation that empties a Slot it fills or cooks at, or that frees
// or takes a Portion another Slot still to come needs; and on a removal that leaves its
// Slot empty, or gives it back a Portion another Slot needs since. Here rice is set out
// at Friday's lunch for that lunch and Saturday's, prepared as Portion 9; Friday's dinner
// eats the lasagne 7, and so does Saturday's dinner, planned since; Friday's snack sets
// out rice for Saturday's only, and Saturday's breakfast is empty.
func TestThePlanReliesOnADeviation(t *testing.T) {
	lunch, snack, dinner := slot(6, domain.Lunch), slot(6, domain.Snack), slot(6, domain.Dinner)
	nextBreakfast, nextLunch, nextSnack, nextDinner := slot(7, domain.Breakfast), slot(7, domain.Lunch), slot(7, domain.Snack), slot(7, domain.Dinner)
	plan := domain.Plan{
		PrepSessions: []domain.PrepSession{
			session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), planned(12, domain.Fridge, in(nextLunch))),
			session(2, snack, plainRice, 100, planned(13, domain.Fridge, in(nextSnack))),
		},
		UnslottedPortions: []domain.UnslottedPortion{{PortionID: 7, Slot: dinner}, {PortionID: 7, Slot: nextDinner}},
	}
	portionIDByPlannedID := map[int64]int64{12: 9}
	closed := slot(5, domain.Dinner) // of the Cycle before, whose Plan isn't asked
	tests := []struct {
		name   string
		change domain.DeviationChange
		want   bool
	}{
		{"it frees the Portion the Plan put in its Slot", domain.DeviationChange{Slot: nextLunch}, true},
		{"it falls on a Slot where the Plan only prepares", domain.DeviationChange{Slot: snack}, true},
		{"it takes a Portion a Slot still to come needs", domain.DeviationChange{Slot: closed, PortionIDs: []int64{7}}, true},
		{"it takes a Planned Portion, prepared since, a Slot still to come needs", domain.DeviationChange{Slot: closed, PortionIDs: []int64{9}}, true},
		{"it takes a Portion no Slot needs", domain.DeviationChange{Slot: closed, PortionIDs: []int64{8}}, false},
		{"it falls on a Slot outside any Plan", domain.DeviationChange{Slot: slot(20, domain.Lunch)}, false},
		{"it falls on a Slot the Plan leaves empty", domain.DeviationChange{Slot: nextBreakfast}, false},
		{"removed, its Slot gets its Portion back", domain.DeviationChange{Slot: nextLunch, Removed: true, PortionIDs: []int64{9}}, false},
		{"removed, its Slot gets back a Portion another needs since", domain.DeviationChange{Slot: dinner, Removed: true, PortionIDs: []int64{7}}, true},
		{"removed, its Slot still to come is left empty", domain.DeviationChange{Slot: nextBreakfast, Removed: true}, true},
		{"removed, its Slot is past, of a closed Cycle", domain.DeviationChange{Slot: closed, Removed: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := plan.ReliesOn(tt.change, portionIDByPlannedID, domain.DefaultSlotTimes, at(6, "07:00")); got != tt.want {
				t.Errorf("ReliesOn(%+v) = %v, want %v", tt.change, got, tt.want)
			}
		})
	}
	if late := at(7, "22:00"); plan.ReliesOn(domain.DeviationChange{Slot: closed, PortionIDs: []int64{7}}, portionIDByPlannedID, domain.DefaultSlotTimes, late) {
		t.Error("the Plan relies on a Portion only Slots already past needed")
	}
}

// Logged after the fact, a Deviation puts the Portion assumed eaten at its Slot back
// where it was eaten from, at the time it was, and its removal takes it away again. A
// Count of its Portion Lot made since stands: the kitchen holds what was counted, with
// the Deviation and without it. Here two bowls are in the fridge, 1 is eaten at Friday's
// dinner, recorded a minute late, and 3 is another food.
func TestADeviationAfterTheFactPutsThePortionBack(t *testing.T) {
	dinner, when := slot(6, domain.Dinner), at(6, "20:01")
	fridge := domain.StockKey{Location: domain.Fridge}
	portions := []domain.Portion{{ID: 1, Name: "Bowl"}, {ID: 2, Name: "bowl"}, {ID: 3, Name: "Soup"}}
	movement := func(cause domain.Cause, change float64) domain.Movement {
		return domain.Movement{At: when, StockKey: fridge, PortionIDs: []int64{1}, Change: grams(change), Cause: cause, DeviationID: 5, Slot: dinner}
	}
	count := func(location domain.StorageLocation, change, stated float64, ids ...int64) domain.Movement {
		return domain.Movement{At: at(7, "09:00"), StockKey: domain.StockKey{Location: location}, PortionIDs: ids, Change: grams(change), Cause: domain.Counted, Believed: grams(stated - change), Stated: grams(stated)}
	}
	past := []domain.Movement{
		{At: at(6, "10:00"), StockKey: fridge, PortionIDs: []int64{1, 2, 3}, Change: grams(3), Cause: domain.Added},
		ate(when, domain.Fridge, 1, dinner),
	}
	// insert is `l` with `ms`, dated `when`, after those at it.
	insert := func(l, ms []domain.Movement) []domain.Movement {
		i := slices.IndexFunc(l, func(m domain.Movement) bool { return m.At.After(when) })
		if i < 0 {
			i = len(l)
		}
		return slices.Insert(slices.Clone(l), i, ms...)
	}
	tests := []struct {
		name string
		// before is what was recorded since the Slot by when the Deviation is logged, and
		// after by when it is removed.
		before, after         []domain.Movement
		logs, removes         domain.Movement
		held, heldOnceRemoved map[int64]domain.StorageLocation
	}{
		{"nothing since", nil, nil, movement(domain.NotEaten, 1), movement(domain.Undone, -1),
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}},
		{"its Lot counted before logging", []domain.Movement{count(domain.Fridge, 0, 1, 2)}, nil, movement(domain.NotEaten, 0), movement(domain.Undone, 0),
			map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}},
		{"another Lot counted", []domain.Movement{count(domain.Fridge, 0, 1, 3)}, nil, movement(domain.NotEaten, 1), movement(domain.Undone, -1),
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}},
		{"its Lot counted down before removing", nil, []domain.Movement{count(domain.Fridge, -1, 1, 2)}, movement(domain.NotEaten, 1), movement(domain.Undone, 0),
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{1: domain.Fridge, 3: domain.Fridge}},
		{"moved to the freezer before removing", nil,
			[]domain.Movement{{At: at(7, "09:00"), StockKey: fridge, To: domain.Freezer, PortionIDs: []int64{1}, Change: grams(1), Cause: domain.Moved}}, movement(domain.NotEaten, 1), movement(domain.Undone, -1),
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}},
		{"moved to the freezer and counted there before removing", nil,
			[]domain.Movement{{At: at(7, "08:00"), StockKey: fridge, To: domain.Freezer, PortionIDs: []int64{1}, Change: grams(1), Cause: domain.Moved}, count(domain.Freezer, 0, 1, 1)}, movement(domain.NotEaten, 1), movement(domain.Undone, 0),
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}, map[int64]domain.StorageLocation{1: domain.Freezer, 2: domain.Fridge, 3: domain.Fridge}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := slices.Concat(past, tt.before)
			logged := domain.NewLedger(l).PutBackEaten(portions, dinner, 5)
			if want := []domain.Movement{tt.logs}; !reflect.DeepEqual(logged, want) {
				t.Fatalf("logging writes %+v, want %+v", logged, want)
			}
			l = insert(l, logged)
			if got := domain.NewLedger(l).PortionLocationsAt(at(8, "09:00")); !reflect.DeepEqual(got, tt.held) {
				t.Errorf("once logged the kitchen holds %v, want %v", got, tt.held)
			}
			if eaten := domain.NewLedger(l).EatenPortionIDs(dinner); eaten[1] {
				t.Error("once logged the Portion is still eaten")
			}
			if again := domain.NewLedger(l).PutBackEaten(portions, dinner, 6); len(again) != 0 {
				t.Errorf("logged again, another is put back: %+v", again)
			}
			l = append(l, tt.after...)
			undone := domain.NewLedger(l).Undo(portions, 5)
			if want := []domain.Movement{tt.removes}; !reflect.DeepEqual(undone, want) {
				t.Fatalf("removing writes %+v, want %+v", undone, want)
			}
			l = insert(l, undone)
			if got := domain.NewLedger(l).PortionLocationsAt(at(8, "09:00")); !reflect.DeepEqual(got, tt.heldOnceRemoved) {
				t.Errorf("once removed the kitchen holds %v, want %v", got, tt.heldOnceRemoved)
			}
			if eaten := domain.NewLedger(l).EatenPortionIDs(dinner); !eaten[1] {
				t.Error("once removed the Portion isn't eaten")
			}
		})
	}
	if got := domain.NewLedger(past).PutBackEaten(portions, slot(6, domain.Lunch), 5); len(got) != 0 {
		t.Errorf("on a Slot nothing was eaten at, it writes %+v", got)
	}
}

// Logged after the fact on a Slot that cooked, a Deviation leaves the Prep Session, which
// happened: the Portion eaten there is freed, and the later Slots its others fill keep
// them. One a Prep Session never happened at still takes it.
func TestADeviationAfterTheFactLeavesThePrepSession(t *testing.T) {
	lunch, dinner := slot(6, domain.Lunch), slot(6, domain.Dinner)
	plan := domain.Plan{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), planned(12, domain.Fridge, in(dinner)))}}
	want := []domain.Plan{{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100,
		domain.PlannedPortion{ID: 11, Location: domain.Fridge, Freed: true, PreparedAs: 1}, domain.PlannedPortion{ID: 12, Location: domain.Fridge, Slot: in(dinner), PreparedAs: 2})}}}
	if got := domain.WithDeviations(skips(lunch), map[int64]int64{11: 1, 12: 2}, plan); !reflect.DeepEqual(got, want) {
		t.Errorf("prepared, WithDeviations() = %+v, want %+v", got, want)
	}
	if got := domain.WithDeviations(skips(lunch), nil, plan); len(got[0].PrepSessions) != 0 {
		t.Errorf("never prepared, WithDeviations() = %+v, want no Prep Session", got)
	}
}

// The bowl Friday's dinner didn't eat after all was eaten at Sunday's lunch, and then not
// there either. With Friday's Deviation removed it was eaten on Friday, so Sunday's,
// which found nothing to eat, puts nothing back.
func TestAPortionEatenEarlierIsntPutBackLater(t *testing.T) {
	friday, sunday := slot(6, domain.Dinner), slot(8, domain.Lunch)
	bowl := func(when time.Time, cause domain.Cause, change float64, deviationID int64, s domain.Slot) domain.Movement {
		return domain.Movement{At: when, StockKey: domain.StockKey{Location: domain.Fridge}, PortionIDs: []int64{1}, Change: grams(change), Cause: cause, DeviationID: deviationID, Slot: s}
	}
	l := domain.NewLedger([]domain.Movement{
		bowl(at(6, "10:00"), domain.Added, 1, 0, domain.Slot{}),
		ate(at(6, "20:00"), domain.Fridge, 1, friday),
		bowl(at(6, "20:00"), domain.NotEaten, 1, 5, friday),
		bowl(at(6, "20:00"), domain.Undone, -1, 5, friday),
		ate(at(8, "13:00"), domain.Fridge, 1, sunday),
		bowl(at(8, "13:00"), domain.NotEaten, 1, 6, sunday),
	})
	if held := l.PortionLocationsAt(at(9, "09:00")); len(held) != 0 {
		t.Errorf("the kitchen holds %v, want nothing", held)
	}
	if !l.EatenPortionIDs(friday)[1] || l.EatenPortionIDs(sunday)[1] {
		t.Error("the bowl isn't eaten on Friday alone")
	}
}

// A replan is offered each Portion already prepared once, where the kitchen holds it, and
// not at all once counted away: the one a Deviation freed by its own id, so its Slot
// keeps it should the Deviation be removed, and the other by its PlannedID.
func TestAReplanIsOfferedAPreparedPortionOnce(t *testing.T) {
	lunch, dinner := slot(6, domain.Lunch), slot(7, domain.Dinner)
	plan := domain.Plan{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), planned(12, domain.Fridge, in(dinner)))}}
	laidOver := domain.WithDeviations(skips(lunch), map[int64]int64{11: 1, 12: 2}, plan)[0]
	for _, tt := range []struct {
		name       string
		held, want []int64
	}{
		{"both held", []int64{1, 2}, []int64{1, -12}},
		{"the freed one counted away", []int64{2}, []int64{-12}},
		{"both counted away", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var lots []domain.PortionLot
			if tt.held != nil {
				lots = []domain.PortionLot{{Name: plainRice.Name, Location: domain.Freezer, IDs: tt.held}}
			}
			_, free := laidOver.KeptAndFreed(slot(7, domain.Breakfast), dinner, lots)
			var got []int64
			for _, lot := range free {
				got = append(got, lot.IDs...)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("the replan is offered %v, want %v", got, tt.want)
			}
		})
	}
}
