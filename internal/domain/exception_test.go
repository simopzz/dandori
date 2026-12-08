package domain_test

import (
	"reflect"
	"testing"

	"github.com/simopzz/dandori/internal/domain"
)

// skips is the Exceptions skipping each of `slots`.
func skips(slots ...domain.Slot) []domain.Exception {
	var out []domain.Exception
	for _, s := range slots {
		out = append(out, domain.Exception{Slot: s, Kind: domain.Skipped})
	}
	return out
}

// freed is the Planned Portion `id` in the fridge whose Slot an Exception emptied.
func freed(id int64) domain.PlannedPortion {
	return domain.PlannedPortion{ID: id, Location: domain.Fridge, Freed: true}
}

// Laid over a Plan, an Exception empties its Slot, taking the Prep Session at it, so the
// Slots that one's other Portions filled hold nothing, in whichever Cycle's Plan they
// are. A Portion that filled the Slot from elsewhere is left without one. Here rice is
// set out at Friday's lunch for three Portions: that lunch's, its dinner's, and one the
// next Cycle's Plan puts at Sunday's lunch; a lasagne fills Friday's snack.
func TestThePlanWithExceptionsLaidOverIt(t *testing.T) {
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
		exceptions []domain.Exception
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
			if got := domain.WithExceptions(tt.exceptions, given...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WithExceptions() = %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(given, plans()) {
				t.Errorf("WithExceptions() changed the Plans it was given: %+v", given)
			}
		})
	}
}

// A Portion an Exception freed is not one made for after the Cycle.
func TestAFreedPortionIsNotMadeForAfterTheCycle(t *testing.T) {
	lunch := slot(6, domain.Lunch)
	plan := domain.Plan{PrepSessions: []domain.PrepSession{session(1, lunch, plainRice, 100, freed(11), planned(12, domain.Fridge, nil))}}
	if lots := plan.LotsForAfterCycle(); len(lots) != 1 || !reflect.DeepEqual(lots[0].IDs, []int64{domain.PlannedID(12)}) {
		t.Errorf("LotsForAfterCycle() = %+v, want only Planned Portion 12", lots)
	}
}

// The walk writes nothing for an excepted Slot: Friday's lunch needs breast thawed on
// Thursday evening, and with the lunch skipped nothing is thawed, used up, prepared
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
		t.Fatalf("with no Exception the walk writes %+v, want thawed, used up, prepared and eaten", written)
	}
	k.Exceptions = skips(lunch)
	if written := domain.Forecast(k).Through(at(6, "23:00")).Written; len(written) != 0 {
		t.Errorf("with the lunch skipped the walk writes %+v, want nothing", written)
	}
}
