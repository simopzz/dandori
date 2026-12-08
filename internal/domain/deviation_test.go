package domain_test

import (
	"reflect"
	"testing"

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
			if got := domain.WithDeviations(tt.deviations, given...); !reflect.DeepEqual(got, tt.want) {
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
			p := domain.WithDeviations(skips(tt.skipped...), plan)[0]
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
