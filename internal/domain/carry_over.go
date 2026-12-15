package domain

import (
	"maps"
	"slices"
)

// CarryOverChanges reports whether a change changes what the Plan of the upcoming Cycle
// `upcomingID` counts on: how many of each Recipe's Portions its first Slot finds, or a
// Portion it puts in a Slot, no longer held. A Cycle without a Plan counts on nothing.
func CarryOverChanges(before, after KitchenNow, upcomingID int64) bool {
	f := Forecast(before)
	i := slices.IndexFunc(f.k.Cycles, func(c PlannedCycle) bool { return c.Cycle.ID == upcomingID })
	if i < 0 || !f.k.Cycles[i].HasPlan {
		return false
	}
	first := f.k.Cycles[i].Cycle.Slots(before.Times)[0]
	heldBefore, countsBefore := f.portionsAt(first)
	heldAfter, countsAfter := Forecast(after).portionsAt(first)
	if !maps.Equal(countsBefore, countsAfter) {
		return true
	}
	return slices.ContainsFunc(f.k.Cycles[i].Plan.UnslottedPortions, func(up UnslottedPortion) bool {
		return heldBefore[before.heldID(up.PortionID)] && !heldAfter[after.heldID(up.PortionID)]
	})
}

// portionsAt is the Portions `f` holds as `s` comes: `held` by id, as AtSlot names them,
// and how many share each name.
func (f KitchenForecast) portionsAt(s Slot) (held map[int64]bool, countByName map[string]int) {
	held, countByName = map[int64]bool{}, map[string]int{}
	_, lots := f.AtSlot(s)
	for _, lot := range lots {
		countByName[portionName(lot.Name)] += lot.Count()
		for _, id := range lot.IDs {
			held[id] = true
		}
	}
	return held, countByName
}

// heldID is the id `k`'s Kitchen holds `portionID` by: for a PlannedID, that of the
// Portion it was prepared as, once it was.
func (k KitchenNow) heldID(portionID int64) int64 {
	if id, ok := k.PortionIDByPlannedID[PlannedID(portionID)]; ok && portionID < 0 {
		return id
	}
	return portionID
}
