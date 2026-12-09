package domain_test

import (
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// The upcoming Plan counts on what carries over: how many Portions of each Recipe, and
// the very Portions it puts in Slots, by PlannedID or the Kitchen Ledger's id. Anything
// else a replan of the current Cycle changes leaves it be.
func TestWhatTheUpcomingPlanCountsOnCarryingOver(t *testing.T) {
	lunch, dinner, saturday := slot(6, domain.Lunch), slot(6, domain.Dinner), slot(7, domain.Dinner)
	// Skyr set out on Friday, one Portion eaten at lunch and one carried over.
	skyrs := func(sessionID, firstID int64, quantity float64) domain.PrepSession {
		return session(sessionID, lunch, skyr, quantity, planned(firstID, domain.Fridge, &lunch), planned(firstID+1, domain.Fridge, nil))
	}
	breasts := session(12, dinner, breast, 100, planned(3, domain.Fridge, &dinner))
	current := domain.Plan{PrepSessions: []domain.PrepSession{skyrs(11, 1, 100), breasts}}
	eating := func(portionID int64) domain.Plan {
		return domain.Plan{PrepSessions: current.PrepSessions[:1], UnslottedPortions: []domain.UnslottedPortion{{PortionID: portionID, Slot: dinner}}}
	}
	// Two lasagne in the fridge, 101 and 102.
	added := domain.Movement{At: at(1, "10:00"), StockKey: domain.StockKey{Location: domain.Fridge}, PortionIDs: []int64{101, 102}, Change: grams(2), Cause: domain.Added}
	kitchen := func(plan domain.Plan, unplanned bool, claimed []int64) domain.KitchenNow {
		upcoming := plannedCycle(2, 6, 21, 22, 8, domain.Tentative, time.Time{})
		upcoming.HasPlan = !unplanned
		for _, id := range claimed {
			upcoming.Plan.UnslottedPortions = append(upcoming.Plan.UnslottedPortions, domain.UnslottedPortion{PortionID: id, Slot: saturday})
		}
		now := plannedCycle(1, 5, 18, 20, 6, domain.Arrived, at(6, "22:00"))
		now.Plan, now.HasPlan = plan, true
		return domain.KitchenNow{
			Ledger: domain.NewLedger(append(countedOn1(1000, skyr, breast), added)), BroughtUpTo: at(5, "21:00"), Times: domain.DefaultSlotTimes,
			Portions: []domain.Portion{{ID: 101, Name: "lasagne"}, {ID: 102, Name: "lasagne"}},
			Cycles:   []domain.PlannedCycle{now, upcoming},
		}
	}

	tests := []struct {
		name      string
		before    domain.Plan
		after     domain.Plan
		claimed   []int64
		unplanned bool
		want      bool
	}{
		{name: "nothing replanned", before: current, after: current, claimed: []int64{domain.PlannedID(2), 101}},
		{name: "a replan of what doesn't carry over", before: current, claimed: []int64{domain.PlannedID(2), 101},
			after: domain.Plan{PrepSessions: []domain.PrepSession{skyrs(11, 1, 100), session(22, dinner, breast, 200, planned(23, domain.Fridge, &dinner))}}},
		{name: "fewer Portions of a Recipe, none of them in a Slot", before: current, after: eating(101), want: true},
		{name: "more Portions of a Recipe", before: eating(101), after: current, want: true},
		{name: "a Prep Session replaced by one alike, its Portion in a Slot", before: current, claimed: []int64{domain.PlannedID(2)}, want: true,
			after: domain.Plan{PrepSessions: []domain.PrepSession{skyrs(21, 21, 100), breasts}}},
		{name: "a Prep Session replaced by one alike, its Portion in no Slot", before: current, claimed: []int64{101},
			after: domain.Plan{PrepSessions: []domain.PrepSession{skyrs(21, 21, 100), breasts}}},
		{name: "another alike Portion taken, as many carrying over", before: eating(102), after: eating(101), claimed: []int64{101}, want: true},
		{name: "an alike Portion in no Slot taken, as many carrying over", before: eating(102), after: eating(101)},
		{name: "a Planned Portion taken", before: current, after: eating(domain.PlannedID(2)), claimed: []int64{domain.PlannedID(2)}, want: true},
		{name: "an upcoming Cycle without a Plan", before: current, after: eating(101), unplanned: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.CarryOverChanges(kitchen(tt.before, tt.unplanned, tt.claimed), kitchen(tt.after, tt.unplanned, tt.claimed), 2); got != tt.want {
				t.Errorf("CarryOverChanges = %t, want %t", got, tt.want)
			}
		})
	}
}

// A Portion the upcoming Plan puts in a Slot by PlannedID is the one the Kitchen Ledger
// holds once prepared: a replan taking that one, by its own id, changes what carries
// over, and one leaving it doesn't.
func TestAPlannedPortionCarriesOverAsThePortionItWasPreparedAs(t *testing.T) {
	dinner, saturday := slot(6, domain.Dinner), slot(7, domain.Dinner)
	prepared := domain.Movement{At: at(6, "13:00"), StockKey: domain.StockKey{Location: domain.Fridge}, PortionIDs: []int64{101, 102}, Change: grams(2), Cause: domain.Prepared}
	kitchen := func(eatenID int64) domain.KitchenNow {
		current, upcoming := plannedCycle(1, 5, 18, 20, 6, domain.Arrived, at(6, "22:00")), plannedCycle(2, 6, 21, 22, 8, domain.Tentative, time.Time{})
		current.HasPlan, upcoming.HasPlan = true, true
		current.Plan.UnslottedPortions = []domain.UnslottedPortion{{PortionID: eatenID, Slot: dinner}}
		upcoming.Plan.UnslottedPortions = []domain.UnslottedPortion{{PortionID: domain.PlannedID(2), Slot: saturday}}
		return domain.KitchenNow{
			Ledger: domain.NewLedger([]domain.Movement{prepared}), BroughtUpTo: at(6, "14:00"), Times: domain.DefaultSlotTimes,
			PortionIDByPlannedID: map[int64]int64{1: 101, 2: 102},
			Portions:             []domain.Portion{{ID: 101, Name: "Rice bowl"}, {ID: 102, Name: "Rice bowl"}},
			Cycles:               []domain.PlannedCycle{current, upcoming},
		}
	}
	if !domain.CarryOverChanges(kitchen(101), kitchen(102), 2) {
		t.Error("taking the Portion it was prepared as changes nothing")
	}
	if domain.CarryOverChanges(kitchen(101), kitchen(101), 2) {
		t.Error("leaving the Portion it was prepared as changes what carries over")
	}
}

// A discard changes what carries over when it takes the Portion the upcoming Plan puts in
// a Slot, even with as many alike carrying over, or leaves fewer of a Recipe; one of a
// spare Portion, with as many alike carrying over, changes nothing. Here 101 and 102 are
// lasagne, the upcoming Plan puts 101 in a Slot, and 103 is chili.
func TestADiscardChangesWhatCarriesOver(t *testing.T) {
	saturday := slot(7, domain.Dinner)
	fridge := domain.StockKey{Location: domain.Fridge}
	added := domain.Movement{At: at(1, "10:00"), StockKey: fridge, PortionIDs: []int64{101, 102, 103}, Change: grams(3), Cause: domain.Added}
	// another lasagne, 104, added alongside the discard, so as many alike carry over
	another := domain.Movement{At: at(6, "11:00"), StockKey: fridge, PortionIDs: []int64{104}, Change: grams(1), Cause: domain.Added}
	kitchen := func(more []domain.Movement, discarded ...int64) domain.KitchenNow {
		current, upcoming := plannedCycle(1, 5, 18, 20, 6, domain.Arrived, at(6, "22:00")), plannedCycle(2, 6, 21, 22, 8, domain.Tentative, time.Time{})
		current.HasPlan, upcoming.HasPlan = true, true
		upcoming.Plan.UnslottedPortions = []domain.UnslottedPortion{{PortionID: 101, Slot: saturday}}
		movements := append([]domain.Movement{added}, more...)
		k := domain.KitchenNow{
			BroughtUpTo: at(6, "14:00"), Times: domain.DefaultSlotTimes,
			Portions: []domain.Portion{{ID: 101, Name: "lasagne"}, {ID: 102, Name: "lasagne"}, {ID: 103, Name: "Chili"}, {ID: 104, Name: "lasagne"}},
			Cycles:   []domain.PlannedCycle{current, upcoming},
		}
		if len(discarded) > 0 {
			movements = append(movements, domain.Movement{At: at(6, "12:00"), StockKey: fridge, PortionIDs: discarded, Change: -grams(float64(len(discarded))), Cause: domain.PortionDiscarded, DeviationID: 5})
			k.Deviations = []domain.Deviation{{ID: 5, Kind: domain.Discarded, DiscardedPortionIDs: discarded}}
		}
		k.Ledger = domain.NewLedger(movements)
		return k
	}
	tests := []struct {
		name      string
		discarded int64
		want      bool
	}{
		{"the Portion the upcoming Plan puts in a Slot, as many alike carrying over", 101, true},
		{"a spare Portion, as many alike carrying over", 102, false},
		{"a Portion of a Recipe, leaving fewer of it", 103, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			more := []domain.Movement{another}
			if tt.discarded == 103 {
				more = nil
			}
			if got := domain.CarryOverChanges(kitchen(nil), kitchen(more, tt.discarded), 2); got != tt.want {
				t.Errorf("CarryOverChanges = %t, want %t", got, tt.want)
			}
		})
	}
}
