package domain_test

import (
	"reflect"
	"testing"

	"github.com/simopzz/dandori/internal/domain"
)

// What Dandori assumed is grouped by day, oldest first, a row per Slot in the day's
// order, and the evening's thaws in a row of their own after its dinner, under the day
// before the Slots they are for. A Slot with a Deviation, here Friday's lunch, keeps its
// row, without what was eaten at it. A Movement with no Slot, a Delivery's or one
// reported, isn't listed.
func TestAssumedMovementsAreGroupedByDayAndSlot(t *testing.T) {
	fridge := domain.StockKey{Location: domain.Fridge}
	usedUp := domain.Movement{At: at(5, "13:00"), StockKey: domain.StockKey{IngredientID: plainRice.ID, Location: domain.Pantry}, Change: -375, Cause: domain.UsedUp, PrepSessionID: 1, Slot: slot(5, domain.Lunch)}
	prepared := domain.Movement{At: at(5, "13:00"), StockKey: fridge, PortionIDs: []int64{7, 8}, Cause: domain.Prepared, PrepSessionID: 1, Slot: slot(5, domain.Lunch)}
	eatenAtLunch := domain.Movement{At: at(5, "13:00"), StockKey: fridge, PortionIDs: []int64{7}, Cause: domain.PortionEaten, Slot: slot(5, domain.Lunch)}
	breakfast := domain.Movement{At: at(5, "08:00"), StockKey: fridge, PortionIDs: []int64{6}, Cause: domain.PortionEaten, Slot: slot(5, domain.Breakfast)}
	thawed := domain.Movement{At: at(5, "20:00"), StockKey: domain.StockKey{Location: domain.Freezer}, To: domain.Fridge, PortionIDs: []int64{3}, Cause: domain.Thawed, Slot: slot(6, domain.Snack)}
	dinner := domain.Movement{At: at(5, "20:00"), StockKey: fridge, PortionIDs: []int64{8}, Cause: domain.PortionEaten, Slot: slot(5, domain.Dinner)}
	nextLunch := domain.Movement{At: at(6, "13:00"), StockKey: fridge, PortionIDs: []int64{9}, Cause: domain.PortionEaten, Slot: slot(6, domain.Lunch)}
	delivered := domain.Movement{At: at(5, "19:00"), StockKey: domain.StockKey{IngredientID: plainRice.ID, Location: domain.Pantry}, Change: 500, Cause: domain.Delivered}

	got := domain.AssumedMovementsByDay([]domain.Movement{breakfast, usedUp, prepared, eatenAtLunch, delivered, dinner, thawed, nextLunch}, skips(slot(6, domain.Lunch)))
	want := []domain.AssumedMovementsDay{
		{On: day(5), Rows: []domain.AssumedMovementsAtSlot{
			{Slot: slot(5, domain.Breakfast), Movements: []domain.Movement{breakfast}},
			{Slot: slot(5, domain.Lunch), Movements: []domain.Movement{usedUp, prepared, eatenAtLunch}},
			{Slot: slot(5, domain.Dinner), Movements: []domain.Movement{dinner}},
			{Slot: slot(5, domain.Dinner), AreThaws: true, Movements: []domain.Movement{thawed}},
		}},
		{On: day(6), Rows: []domain.AssumedMovementsAtSlot{{Slot: slot(6, domain.Lunch), Deviation: &skips(slot(6, domain.Lunch))[0]}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("grouped as %+v, want %+v", got, want)
	}
	if got := domain.AssumedMovementsByDay(nil, nil); len(got) != 0 {
		t.Errorf("nothing assumed is grouped as %+v", got)
	}
}

// A Slot's row is summed up per Prep Session, by its id, how many Portions it prepared
// and how many of those the Slot ate, then each Portion it ate from earlier on its own.
func TestAnAssumedSlotIsSummedUpPerPrepSession(t *testing.T) {
	fridge := domain.StockKey{Location: domain.Fridge}
	row := domain.AssumedMovementsAtSlot{Slot: slot(5, domain.Dinner), Movements: []domain.Movement{
		{StockKey: domain.StockKey{IngredientID: plainRice.ID, Location: domain.Pantry}, Change: -375, Cause: domain.UsedUp, PrepSessionID: 1},
		{StockKey: fridge, PortionIDs: []int64{7, 8}, Cause: domain.Prepared, PrepSessionID: 1},
		{StockKey: domain.StockKey{Location: domain.Freezer}, PortionIDs: []int64{9}, Cause: domain.Prepared, PrepSessionID: 1},
		{StockKey: fridge, PortionIDs: []int64{10}, Cause: domain.Prepared, PrepSessionID: 2},
		{StockKey: fridge, PortionIDs: []int64{7}, Cause: domain.PortionEaten},
		{StockKey: fridge, PortionIDs: []int64{3}, Cause: domain.PortionEaten},
	}}
	want := []domain.AssumedPortions{{PortionID: 7, PrepSessionID: 1, PreparedCount: 3, EatenCount: 1}, {PortionID: 10, PrepSessionID: 2, PreparedCount: 1}, {PortionID: 3, EatenCount: 1}}
	if got := row.Portions(); !reflect.DeepEqual(got, want) {
		t.Errorf("summed up as %+v, want %+v", got, want)
	}
}
