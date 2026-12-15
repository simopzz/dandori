package domain

import (
	"cmp"
	"slices"
	"time"
)

// AssumedMovementsDay has a row per Slot in the day's order, the evening's thaws after
// its dinner.
type AssumedMovementsDay struct {
	On   time.Time
	Rows []AssumedMovementsAtSlot
}

// AssumedMovementsAtSlot is the Movements assumed at Slot, or, when AreThaws, the thaws
// of that evening, for the next day's Slots. What its Deviation says wasn't eaten isn't
// among Movements.
type AssumedMovementsAtSlot struct {
	Slot      Slot
	AreThaws  bool
	Movements []Movement
	Deviation *Deviation
}

// AssumedMovementsByDay groups those of `ms` that are assumed by day, oldest first. One
// with no Slot, as a Delivery's, isn't listed.
func AssumedMovementsByDay(ms []Movement, deviations []Deviation) []AssumedMovementsDay {
	var rows []AssumedMovementsAtSlot
	for _, m := range ms {
		if m.Slot.On.IsZero() || !m.Assumed() {
			continue
		}
		key := AssumedMovementsAtSlot{Slot: m.Slot, AreThaws: m.Cause == Thawed}
		if key.AreThaws {
			key.Slot = ThawSlot(m.Slot.On)
		} else {
			key.Deviation = DeviationAt(deviations, m.Slot)
		}
		i := slices.IndexFunc(rows, func(r AssumedMovementsAtSlot) bool { return r.Slot.Equal(key.Slot) && r.AreThaws == key.AreThaws })
		if i < 0 {
			rows, i = append(rows, key), len(rows)
		}
		if key.Deviation == nil || m.Cause != PortionEaten {
			rows[i].Movements = append(rows[i].Movements, m)
		}
	}
	slices.SortStableFunc(rows, func(a, b AssumedMovementsAtSlot) int {
		return cmp.Or(a.Slot.On.Compare(b.Slot.On),
			cmp.Compare(slices.Index(SlotKinds, a.Slot.Kind), slices.Index(SlotKinds, b.Slot.Kind)),
			cmp.Compare(boolInt(a.AreThaws), boolInt(b.AreThaws)))
	})
	var days []AssumedMovementsDay
	for _, r := range rows {
		if len(days) == 0 || !days[len(days)-1].On.Equal(r.Slot.On) {
			days = append(days, AssumedMovementsDay{On: r.Slot.On})
		}
		days[len(days)-1].Rows = append(days[len(days)-1].Rows, r)
	}
	return days
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// AssumedPortions is one Prep Session's Portions at a Slot, named by one of them,
// PortionID. With none prepared there, it is one Portion from earlier, and its
// PrepSessionID is 0.
type AssumedPortions struct {
	PortionID, PrepSessionID  int64
	PreparedCount, EatenCount int
}

// Portions are those `r` prepared, a Prep Session at a time, then each it ate
// from earlier.
func (r AssumedMovementsAtSlot) Portions() []AssumedPortions {
	var portions []AssumedPortions
	sessions := map[int64]int{}   // index in portions by Prep Session
	preparedBy := map[int64]int{} // index in portions by Portion prepared
	for _, m := range r.Movements {
		if m.Cause != Prepared {
			continue
		}
		i, ok := sessions[m.PrepSessionID]
		if !ok {
			i, sessions[m.PrepSessionID] = len(portions), len(portions)
			portions = append(portions, AssumedPortions{PortionID: m.PortionIDs[0], PrepSessionID: m.PrepSessionID})
		}
		portions[i].PreparedCount += len(m.PortionIDs)
		for _, id := range m.PortionIDs {
			preparedBy[id] = i
		}
	}
	for _, m := range r.Movements {
		if m.Cause != PortionEaten {
			continue
		}
		if i, ok := preparedBy[m.PortionIDs[0]]; ok {
			portions[i].EatenCount++
		} else {
			portions = append(portions, AssumedPortions{PortionID: m.PortionIDs[0], EatenCount: 1})
		}
	}
	return portions
}
