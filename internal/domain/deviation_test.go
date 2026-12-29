package domain_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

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
		{"a swap for a Portion a Slot holds empties that Slot",
			[]domain.Deviation{{Slot: slot(5, domain.Dinner), Kind: domain.Swapped, SwapPortion: &domain.Portion{ID: 7}}},
			[]domain.Plan{{PrepSessions: plans()[0].PrepSessions}, plans()[1]}},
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
		domain.PlannedPortion{ID: 11, Location: domain.Fridge, Freed: true, PortionID: 1}, domain.PlannedPortion{ID: 12, Location: domain.Fridge, Slot: in(dinner), PortionID: 2})}}}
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

// A swap for a Portion eats one of the Portion Lot picked, as a Count down takes it: one
// without a Slot first, then the one with the latest Slot. Logged in place of a Meal Out
// that put the bowl back, the kitchen it finds holds the bowl again only through that
// Meal Out. Removing it holds the Portion again, and leaves the bowl eaten as it was.
// Here bowl 1 is eaten at Friday's dinner, and chili 2 and 3 are in the fridge, 3 for
// Sunday's lunch.
func TestASwapForAPortionEatsASpareOneFirst(t *testing.T) {
	dinner, when := slot(6, domain.Dinner), at(6, "20:00")
	portions := []domain.Portion{{ID: 1, Name: "Bowl"}, {ID: 2, Name: "Chili"}, {ID: 3, Name: "chili"}, {ID: 4, Name: "Chili"}}
	fridge := domain.StockKey{Location: domain.Fridge}
	past := []domain.Movement{
		{At: at(6, "10:00"), StockKey: fridge, PortionIDs: []int64{1, 2, 3}, Change: grams(3), Cause: domain.Added},
		ate(when, domain.Fridge, 1, dinner),
	}
	l := domain.NewLedger(past).LedgerBeforeSwap(portions, dinner, 0)
	if got, want := l.SwappableAt(when, at(7, "09:00")), map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the swap finds %v, want %v", got, want)
	}
	chili, _ := domain.LotOf(portions, l.SwappableAt(when, at(7, "09:00")), domain.LotKey{PortionID: 2, Location: domain.Fridge})
	for _, tt := range []struct {
		name      string
		slotTimes map[int64]time.Time
		want      int64
	}{
		{"one without a Slot", map[int64]time.Time{3: at(8, "13:00")}, 2},
		{"each with a Slot", map[int64]time.Time{2: at(7, "13:00"), 3: at(8, "13:00")}, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := l.EatSwapped(when, dinner, chili, tt.slotTimes, 7)
			want := domain.Movement{At: when, StockKey: fridge, PortionIDs: []int64{tt.want}, Change: -grams(1), Cause: domain.PortionEaten, DeviationID: 7, Slot: dinner}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("EatSwapped() = %+v, want %+v", got, want)
			}
		})
	}

	swapped := slices.Concat(past, domain.NewLedger(past).PutBackEaten(portions, dinner, 7), []domain.Movement{l.EatSwapped(when, dinner, chili, nil, 7)})
	if got, want := domain.NewLedger(swapped).PortionLocationsAt(at(7, "09:00")), map[int64]domain.StorageLocation{1: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(got, want) {
		t.Errorf("once swapped the kitchen holds %v, want %v", got, want)
	}
	if eaten := domain.NewLedger(swapped).EatenPortionIDs(dinner); len(eaten) != 0 {
		t.Errorf("once swapped %v are eaten at the dinner as planned, want none", eaten)
	}
	again := domain.NewLedger(swapped).LedgerBeforeSwap(portions, dinner, 7)
	if got, want := again.SwappableAt(when, at(7, "09:00")), map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(got, want) {
		t.Errorf("a swap in its place finds %v, want %v", got, want)
	}
	removed := slices.Concat(swapped, domain.NewLedger(swapped).Undo(portions, 7))
	if got, want := domain.NewLedger(removed).PortionLocationsAt(at(7, "09:00")), map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(got, want) {
		t.Errorf("once removed the kitchen holds %v, want %v", got, want)
	}
	if eaten := domain.NewLedger(removed).EatenPortionIDs(dinner); !reflect.DeepEqual(eaten, map[int64]bool{1: true}) {
		t.Errorf("once removed %v are eaten at the dinner, want the bowl", eaten)
	}
}

// A swap can eat only a Portion the kitchen still holds: one held at its Slot but eaten
// at a later Slot, gone since, isn't offered, nor taken from its Portion Lot. Here bowl 1
// is eaten at Friday's dinner, and chili 2 at Saturday's lunch, which has passed.
func TestASwapEatsOnlyAPortionStillHeld(t *testing.T) {
	dinner, when, now := slot(6, domain.Dinner), at(6, "20:00"), at(8, "09:00")
	portions := []domain.Portion{{ID: 1, Name: "Bowl"}, {ID: 2, Name: "Chili"}, {ID: 3, Name: "chili"}}
	fridge := domain.StockKey{Location: domain.Fridge}
	past := []domain.Movement{
		{At: at(6, "10:00"), StockKey: fridge, PortionIDs: []int64{1, 2, 3}, Change: grams(3), Cause: domain.Added},
		ate(when, domain.Fridge, 1, dinner),
		ate(at(7, "13:00"), domain.Fridge, 2, slot(7, domain.Lunch)),
	}
	l := domain.NewLedger(past).LedgerBeforeSwap(portions, dinner, 0)
	held := l.SwappableAt(when, now)
	if want := map[int64]domain.StorageLocation{1: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(held, want) {
		t.Fatalf("the swap finds %v, want %v", held, want)
	}
	chili, _ := domain.LotOf(portions, held, domain.LotKey{PortionID: 2, Location: domain.Fridge})
	if got := l.EatSwapped(when, dinner, chili, nil, 7).PortionIDs; !reflect.DeepEqual(got, []int64{3}) {
		t.Errorf("the swap eats %v, want the chili still held", got)
	}
}

// A swap for Stock Items takes each as a Prep Session uses it up, outside the freezer
// first, and never leaves a Stock Item below nothing, then or since, until a Count. A
// Staple is taken from nowhere. Removing it gives back what it took.
func TestASwapForStockItemsNeverTakesBelowNothing(t *testing.T) {
	dinner, when := slot(6, domain.Dinner), at(6, "20:00")
	bread := domain.Ingredient{ID: 1, Name: "bread", Unit: domain.Grams, UsualLocation: domain.Pantry}
	cheese := domain.Ingredient{ID: 2, Name: "cheese", Unit: domain.Grams, UsualLocation: domain.Fridge}
	key := func(i domain.Ingredient, l domain.StorageLocation) domain.StockKey {
		return domain.StockKey{IngredientID: i.ID, Location: l}
	}
	stock := func(when time.Time, k domain.StockKey, change float64, cause domain.Cause) domain.Movement {
		return domain.Movement{At: when, StockKey: k, Change: grams(change), Cause: cause}
	}
	eats := func(k domain.StockKey, took float64) domain.Movement {
		return domain.Movement{At: when, StockKey: k, Change: -grams(took), Cause: domain.PortionEaten, DeviationID: 7, Slot: dinner}
	}
	items := []domain.RecipeIngredient{{Ingredient: bread, Quantity: grams(100)}, {Ingredient: cheese, Quantity: grams(80)}, {Ingredient: salt, Quantity: grams(2)}}
	for _, tt := range []struct {
		name  string
		since []domain.Movement
		want  []domain.Movement
	}{
		{"enough held", nil, []domain.Movement{eats(key(bread, domain.Pantry), 100), eats(key(cheese, domain.Fridge), 50), eats(key(cheese, domain.Freezer), 30)}},
		{"used up since", []domain.Movement{stock(at(7, "12:00"), key(bread, domain.Pantry), -150, domain.UsedUp)},
			[]domain.Movement{eats(key(bread, domain.Pantry), 50), eats(key(cheese, domain.Fridge), 50), eats(key(cheese, domain.Freezer), 30)}},
		{"used up after a Count since", []domain.Movement{{At: at(7, "09:00"), StockKey: key(bread, domain.Pantry), Change: grams(100), Cause: domain.Counted, Believed: grams(100), Stated: grams(200)}, stock(at(7, "12:00"), key(bread, domain.Pantry), -200, domain.UsedUp)},
			[]domain.Movement{eats(key(bread, domain.Pantry), 100), eats(key(cheese, domain.Fridge), 50), eats(key(cheese, domain.Freezer), 30)}},
		{"the frozen cheese moved since", []domain.Movement{{At: at(7, "09:00"), StockKey: key(cheese, domain.Freezer), To: domain.Fridge, Change: grams(40), Cause: domain.Moved}},
			[]domain.Movement{eats(key(bread, domain.Pantry), 100), eats(key(cheese, domain.Fridge), 50)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := []domain.Movement{
				stock(at(6, "10:00"), key(bread, domain.Pantry), 200, domain.Delivered),
				stock(at(6, "10:00"), key(cheese, domain.Fridge), 50, domain.Delivered),
				stock(at(6, "10:00"), key(cheese, domain.Freezer), 40, domain.Delivered),
			}
			got := domain.NewLedger(slices.Concat(before, tt.since)).EatStock(when, dinner, items, 7)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("EatStock() = %+v, want %+v", got, tt.want)
			}
			swapped := domain.NewLedger(slices.Concat(before, got, tt.since))
			for k, item := range swapped.StockItemsAt(at(8, "09:00")) {
				if item.Held < 0 {
					t.Errorf("%+v holds %v, below nothing", k, item.Held)
				}
			}
			undone := swapped.Undo(nil, 7)
			for i, m := range undone {
				if m.Cause != domain.Undone || m.Change != -got[i].Change || m.StockKey != got[i].StockKey || !m.At.Equal(when) {
					t.Errorf("removing writes %+v for %+v", m, got[i])
				}
			}
		})
	}
}

// A swap counts what it ate toward its day, as a Meal Out counts its values: the Stock
// Items' values for the quantities listed, a Staple's too. The rice doesn't know its
// fibre and sugar, so the yogurt's are a floor.
func TestASwapCountsWhatItAte(t *testing.T) {
	items := []domain.RecipeIngredient{{Ingredient: yogurt, Quantity: grams(150)}, {Ingredient: plainRice, Quantity: grams(50)}}
	n := domain.SwapNutrition(items)
	if n.Kcal != domain.Known(265) || n.Protein != domain.Known(19) || n.Sugar != domain.Known(6) || !n.FibreFloor || !n.SugarFloor {
		t.Errorf("SwapNutrition() = %+v, want 265 kcal, 19 g protein and at least 6 g sugar", n)
	}
	d := domain.Deviation{Slot: slot(6, domain.Dinner), Kind: domain.Swapped, Nutrition: n}
	got := domain.SlotNutritionOf([]domain.Deviation{d})
	if len(got) != 1 || got[0].Nutrition != n {
		t.Errorf("SlotNutritionOf() = %+v, want the swap's values", got)
	}
}

// The Stock Items a swap ate are each a known Ingredient with a quantity above nothing in
// its Unit, listed once; blank lines are skipped, and a swap of nothing is refused.
func TestParseSwapItems(t *testing.T) {
	known := []domain.Ingredient{plainRice, onion}
	tests := []struct {
		name     string
		lines    []domain.SwapLine
		want     []domain.RecipeIngredient
		problems map[string]domain.Problem
	}{
		{"two lines and a blank one", []domain.SwapLine{{"1", "80"}, {"", " "}, {"11", "1,5"}},
			[]domain.RecipeIngredient{{Ingredient: plainRice, Quantity: grams(80)}, {Ingredient: onion, Quantity: grams(1.5)}}, map[string]domain.Problem{}},
		{"nothing", []domain.SwapLine{{"", ""}}, nil, map[string]domain.Problem{"ing_0": domain.Required}},
		{"no Ingredient", []domain.SwapLine{{"", "80"}}, nil, map[string]domain.Problem{"ing_0": domain.Required}},
		{"an unknown one", []domain.SwapLine{{"99", "80"}}, nil, map[string]domain.Problem{"ing_0": domain.Required}},
		{"no quantity", []domain.SwapLine{{"1", ""}}, []domain.RecipeIngredient{{Ingredient: plainRice}}, map[string]domain.Problem{"qty_0": domain.Required}},
		{"nothing of it", []domain.SwapLine{{"1", "0"}}, []domain.RecipeIngredient{{Ingredient: plainRice}}, map[string]domain.Problem{"qty_0": domain.NotAboveZero}},
		{"listed twice", []domain.SwapLine{{"1", "80"}, {"1", "20"}}, []domain.RecipeIngredient{{Ingredient: plainRice, Quantity: grams(80)}, {Ingredient: plainRice, Quantity: grams(20)}},
			map[string]domain.Problem{"ing_1": domain.ListedTwice}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, problems := domain.ParseSwapItems(known, tt.lines)
			if !reflect.DeepEqual(problems, tt.problems) {
				t.Errorf("ParseSwapItems() problems = %v, want %v", problems, tt.problems)
			}
			if len(tt.problems) == 0 && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseSwapItems() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A discard takes from its Portion Lot those without a Slot first, then the one with the
// latest Slot, as a Count down does, never more than the Lot holds; its removal gives
// them back, but where a Count of the Lot since stands. Here four bowls are in the
// fridge: 2 fills Saturday's lunch, 3 Friday's, and 1 and 4 none.
func TestADiscardTakesPortionsWithoutASlotFirst(t *testing.T) {
	now := at(6, "18:00")
	portions := []domain.Portion{{ID: 1, Name: "Bowl"}, {ID: 2, Name: "Bowl"}, {ID: 3, Name: "Bowl"}, {ID: 4, Name: "Bowl"}}
	fridge := domain.StockKey{Location: domain.Fridge}
	added := domain.Movement{At: at(6, "10:00"), StockKey: fridge, PortionIDs: []int64{1, 2, 3, 4}, Change: whole(4), Cause: domain.Added}
	l := domain.NewLedger([]domain.Movement{added})
	lot, _ := domain.LotOf(portions, l.PortionLocationsAt(now), domain.LotKey{PortionID: 1, Location: domain.Fridge})
	slotTimes := map[int64]time.Time{2: at(7, "13:00"), 3: at(6, "13:00")}
	for _, tt := range []struct {
		name    string
		many    float64
		taken   []int64
		problem domain.Problem
	}{
		{"those without a Slot", 2, []int64{1, 4}, ""},
		{"then the one with the latest Slot", 3, []int64{1, 4, 2}, ""},
		{"every one", 4, []int64{1, 4, 2, 3}, ""},
		{"none", 0, nil, domain.NothingMoved},
		{"more than the Lot holds", 5, nil, domain.MoreThanHeld},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, problem := l.Discard(now, lot, whole(tt.many), slotTimes, 7, "mouldy")
			if problem != tt.problem {
				t.Fatalf("Discard() problem = %q, want %q", problem, tt.problem)
			}
			if problem != "" {
				return
			}
			want := domain.Movement{At: now, StockKey: fridge, PortionIDs: tt.taken, Change: -whole(tt.many), Cause: domain.PortionDiscarded, DeviationID: 7, Note: "mouldy"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Discard() = %+v, want %+v", got, want)
			}
		})
	}

	discard, _ := l.Discard(now, lot, whole(2), slotTimes, 7, "")
	discarded := []domain.Movement{added, discard}
	if got, want := domain.NewLedger(discarded).PortionLocationsAt(now), map[int64]domain.StorageLocation{2: domain.Fridge, 3: domain.Fridge}; !reflect.DeepEqual(got, want) {
		t.Errorf("once discarded the kitchen holds %v, want %v", got, want)
	}
	removed := slices.Concat(discarded, domain.NewLedger(discarded).Undo(portions, 7))
	if got := domain.NewLedger(removed).PortionLocationsAt(at(6, "19:00")); len(got) != 4 {
		t.Errorf("once removed the kitchen holds %v, want all four", got)
	}
	counted := domain.Movement{At: at(6, "18:30"), StockKey: fridge, PortionIDs: []int64{2, 3}, Cause: domain.Counted, Believed: whole(2), Stated: whole(2)}
	countedSince := append(slices.Clone(discarded), counted)
	undone := domain.NewLedger(countedSince).Undo(portions, 7)
	if len(undone) != 1 || undone[0].Change != 0 || undone[0].Cause != domain.Undone {
		t.Errorf("removed after a Count, it writes %+v, want one undone Movement changing nothing", undone)
	}
}

// A discard has no Slot: laid over the Plans, it only frees the Slots its Portions
// filled, and it counts toward no day.
func TestADiscardLaidOverThePlanFreesItsPortions(t *testing.T) {
	snack, sunday := slot(6, domain.Snack), slot(8, domain.Lunch)
	plans := []domain.Plan{
		{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 7, Slot: snack}, {PortionID: 8, Slot: sunday}}},
		{PrepSessions: []domain.PrepSession{session(1, sunday, plainRice, 100, planned(11, domain.Fridge, in(sunday)))}},
	}
	discards := []domain.Deviation{{Kind: domain.Discarded, DiscardedPortionIDs: []int64{7, 9}}}
	want := []domain.Plan{
		{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 8, Slot: sunday}}},
		plans[1],
	}
	if got := domain.WithDeviations(discards, nil, plans...); !reflect.DeepEqual(got, want) {
		t.Errorf("WithDeviations() = %+v, want %+v", got, want)
	}
	if got := domain.SlotNutritionOf(discards); len(got) != 0 {
		t.Errorf("a discard counts %+v toward its day, want nothing", got)
	}
	if domain.DeviationAt(discards, domain.Slot{}) != nil {
		t.Error("a discard is found on a Slot")
	}
}

// Planned before it was prepared, an upcoming Cycle's Plan holds the Portion by its
// PlannedID, while the Deviation names it as the Kitchen does: 12, prepared from 2.
func TestADeviationFreesTheSlotOfAPortionPlannedBeforeItWasPrepared(t *testing.T) {
	plan := domain.Plan{UnslottedPortions: []domain.UnslottedPortion{{PortionID: domain.PlannedID(2), Slot: slot(7, domain.Dinner)}}}
	for name, d := range map[string]domain.Deviation{
		"discarded": {Kind: domain.Discarded, DiscardedPortionIDs: []int64{12}},
		"swapped":   {Kind: domain.Swapped, Slot: slot(6, domain.Lunch), SwapPortion: &domain.Portion{ID: 12}},
	} {
		if got := domain.WithDeviations([]domain.Deviation{d}, map[int64]int64{2: 12}, plan)[0].UnslottedPortions; len(got) != 0 {
			t.Errorf("%s, the Portion still fills %+v", name, got)
		}
	}
}

// The Plan relies on a discard that takes a Portion a Slot still to come needs, not on
// one of spare Portions, and never on removing one: that gives the Plan back what it had.
func TestThePlanReliesOnADiscard(t *testing.T) {
	dinner, past := slot(6, domain.Dinner), slot(5, domain.Dinner)
	plan := domain.Plan{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 7, Slot: dinner}, {PortionID: 8, Slot: past}}}
	tests := []struct {
		name   string
		change domain.DeviationChange
		want   bool
	}{
		{"it takes a Portion a Slot still to come needs", domain.DeviationChange{PortionIDs: []int64{9, 7}}, true},
		{"it takes only spare Portions", domain.DeviationChange{PortionIDs: []int64{9}}, false},
		{"it takes a Portion only a past Slot needed", domain.DeviationChange{PortionIDs: []int64{8}}, false},
		{"removed, it gives back a Portion a Slot needs", domain.DeviationChange{Removed: true, PortionIDs: []int64{7}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := plan.ReliesOn(tt.change, nil, domain.DefaultSlotTimes, at(6, "07:00")); got != tt.want {
				t.Errorf("ReliesOn(%+v) = %v, want %v", tt.change, got, tt.want)
			}
		})
	}
}

// Logged not prepared, the rice Friday's lunch set out gives back the rice it used up,
// and takes away its three Portions as they were prepared, so with the Deviations on the
// Slots that ate two of them, putting them back, the kitchen holds none. One whose Lot
// was counted since stands as counted. Removing it prepares them again, and the Slots'
// Deviations, which stay, leave the two uneaten.
func TestAPrepSessionNotPrepared(t *testing.T) {
	lunch, dinner := slot(6, domain.Lunch), slot(6, domain.Dinner)
	cooked, ateAtDinner := at(6, "13:00"), at(6, "20:00")
	rice := domain.StockKey{IngredientID: 1, Location: domain.Pantry}
	fridge := domain.StockKey{Location: domain.Fridge}
	portions := []domain.Portion{{ID: 1, Name: "Rice"}, {ID: 2, Name: "Rice"}, {ID: 3, Name: "Rice"}, {ID: 4, Name: "Soup"}}
	past := []domain.Movement{
		{At: at(5, "10:00"), StockKey: rice, Change: grams(500), Cause: domain.Delivered},
		{At: at(5, "10:00"), StockKey: fridge, PortionIDs: []int64{4}, Change: grams(1), Cause: domain.Added},
		{At: cooked, StockKey: rice, Change: grams(-300), Cause: domain.UsedUp, PrepSessionID: 9, Slot: lunch},
		{At: cooked, StockKey: fridge, PortionIDs: []int64{1, 2, 3}, Change: grams(3), Cause: domain.Prepared, PrepSessionID: 9, Slot: lunch},
		ate(cooked, domain.Fridge, 1, lunch),
		ate(ateAtDinner, domain.Fridge, 2, dinner),
	}
	notPrepared := func(change float64, id int64) domain.Movement {
		return domain.Movement{At: cooked, StockKey: fridge, PortionIDs: []int64{id}, Change: grams(change), Cause: domain.PortionNotPrepared, DeviationID: 7, Slot: lunch}
	}
	givesBack := domain.Movement{At: cooked, StockKey: rice, Change: grams(300), Cause: domain.PortionNotPrepared, DeviationID: 7, Slot: lunch}
	countThree := domain.Movement{At: at(7, "09:00"), StockKey: fridge, PortionIDs: []int64{3}, Change: 0, Cause: domain.Counted, Believed: grams(1), Stated: grams(1)}
	tests := []struct {
		name       string
		since      []domain.Movement
		writes     []domain.Movement
		held       map[int64]domain.StorageLocation
		heldUndone map[int64]domain.StorageLocation
	}{
		{"nothing since", nil,
			[]domain.Movement{givesBack, notPrepared(-1, 1), notPrepared(-1, 2), notPrepared(-1, 3)},
			map[int64]domain.StorageLocation{4: domain.Fridge},
			map[int64]domain.StorageLocation{1: domain.Fridge, 2: domain.Fridge, 3: domain.Fridge, 4: domain.Fridge}},
		{"its Lot counted since", []domain.Movement{countThree},
			[]domain.Movement{givesBack, notPrepared(0, 1), notPrepared(0, 2), notPrepared(0, 3)},
			map[int64]domain.StorageLocation{3: domain.Fridge, 4: domain.Fridge},
			map[int64]domain.StorageLocation{3: domain.Fridge, 4: domain.Fridge}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := domain.NewLedger(slices.Concat(past, tt.since))
			on, ids, ok := l.PreparedBy(9)
			if !ok || !on.Equal(lunch) || !reflect.DeepEqual(ids, []int64{1, 2, 3}) {
				t.Fatalf("Prepared(9) = %v, %v, %v, want lunch and its three Portions", on, ids, ok)
			}
			if got := l.SlotsEating(ids); !reflect.DeepEqual(got, []domain.Slot{lunch, dinner}) {
				t.Fatalf("the Slots eating its Portions are %v, want lunch and dinner", got)
			}
			// The Slots' Deviations go first, as the sheet logs them together.
			l = l.WithPast(l.PutBackEaten(portions, lunch, 5))
			l = l.WithPast(l.PutBackEaten(portions, dinner, 6))
			if got := l.SlotsEating(ids); len(got) != 0 {
				t.Fatalf("with their Deviations, the Slots eating its Portions are %v, want none", got)
			}
			written := l.NotPreparedMovements(portions, 9, 7)
			if !reflect.DeepEqual(written, tt.writes) {
				t.Fatalf("not prepared writes %+v, want %+v", written, tt.writes)
			}
			l = l.WithPast(written)
			later := at(8, "09:00")
			if got := l.PortionLocationsAt(later); !reflect.DeepEqual(got, tt.held) {
				t.Errorf("once logged the kitchen holds %v, want %v", got, tt.held)
			}
			if got := l.StockItemsAt(later)[rice].Held; got != grams(500) {
				t.Errorf("once logged the pantry holds %v of rice, want 500", got)
			}
			l = l.WithPast(l.Undo(portions, 7))
			if got := l.PortionLocationsAt(later); !reflect.DeepEqual(got, tt.heldUndone) {
				t.Errorf("once removed the kitchen holds %v, want %v", got, tt.heldUndone)
			}
			if got := l.StockItemsAt(later)[rice].Held; got != grams(200) {
				t.Errorf("once removed the pantry holds %v of rice, want 200", got)
			}
		})
	}
	if _, _, ok := domain.NewLedger(past).PreparedBy(8); ok {
		t.Error("a Prep Session never prepared is found prepared")
	}
}

// A discard of a Portion a Prep Session prepared, removed before or after it is logged
// not prepared, brings back no Portion: dated before the discard, not prepared takes the
// bowl away first, so the discard takes nothing, and its removal puts nothing back.
// Removing not prepared then brings the bowl back for the discard to take, and its
// removal to put back.
func TestADiscardRemovedBringsBackNoPortionNotPrepared(t *testing.T) {
	lunch := slot(6, domain.Lunch)
	cooked, discarded, later := at(6, "13:00"), at(6, "18:00"), at(8, "09:00")
	fridge := domain.StockKey{Location: domain.Fridge}
	portions := []domain.Portion{{ID: 1, Name: "Rice"}}
	prepared := domain.Movement{At: cooked, StockKey: fridge, PortionIDs: []int64{1}, Change: whole(1), Cause: domain.Prepared, PrepSessionID: 9, Slot: lunch}
	discard := domain.Movement{At: discarded, StockKey: fridge, PortionIDs: []int64{1}, Change: -whole(1), Cause: domain.PortionDiscarded, DeviationID: 8}
	for _, tt := range []struct {
		name         string
		removedFirst bool
	}{
		{"the discard removed after", false},
		{"the discard removed before", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := domain.NewLedger([]domain.Movement{prepared, discard})
			if tt.removedFirst {
				l = l.WithPast(l.Undo(portions, 8))
			}
			l = l.WithPast(l.NotPreparedMovements(portions, 9, 7))
			if !tt.removedFirst {
				l = l.WithPast(l.Undo(portions, 8))
			}
			if got := l.PortionLocationsAt(later); len(got) != 0 {
				t.Fatalf("not prepared, the kitchen holds %v, want nothing", got)
			}
			l = l.WithPast(l.Undo(portions, 7))
			if got := l.PortionLocationsAt(later); len(got) != 1 {
				t.Errorf("not prepared removed, the kitchen holds %v, want the bowl", got)
			}
		})
	}
}

// Laid over the Plans, a Prep Session logged not prepared goes, though prepared: the
// Slots its Portions filled hold nothing, and the next Cycle's Plan, which put one of
// them, by the id it was prepared as, in Sunday's lunch, leaves it empty too. It is on no
// Slot, and counts toward no day.
func TestAPrepSessionNotPreparedLaidOverThePlan(t *testing.T) {
	lunch, dinner, sunday := slot(6, domain.Lunch), slot(7, domain.Dinner), slot(8, domain.Lunch)
	plans := []domain.Plan{
		{PrepSessions: []domain.PrepSession{
			session(1, lunch, plainRice, 100, planned(11, domain.Fridge, in(lunch)), planned(12, domain.Fridge, in(dinner)), planned(13, domain.Fridge, nil)),
			session(2, dinner, plainRice, 100, planned(21, domain.Fridge, nil)),
		}},
		{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 3, Slot: sunday}, {PortionID: 4, Slot: sunday}}},
	}
	prepared := map[int64]int64{11: 1, 12: 2, 13: 3}
	deviations := []domain.Deviation{{Kind: domain.NotPrepared, PrepSessionID: 1}}
	want := []domain.Plan{
		{PrepSessions: []domain.PrepSession{session(2, dinner, plainRice, 100, planned(21, domain.Fridge, nil))}},
		{UnslottedPortions: []domain.UnslottedPortion{{PortionID: 4, Slot: sunday}}},
	}
	if got := domain.WithDeviations(deviations, prepared, plans...); !reflect.DeepEqual(got, want) {
		t.Errorf("WithDeviations() = %+v, want %+v", got, want)
	}
	if domain.DeviationAt(deviations, domain.Slot{}) != nil || domain.DeviationAt(deviations, lunch) != nil {
		t.Error("not prepared is found on a Slot")
	}
	if got := domain.SlotNutritionOf(deviations); len(got) != 0 {
		t.Errorf("not prepared counts %+v toward its day, want nothing", got)
	}
}
