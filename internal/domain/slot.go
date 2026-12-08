package domain

import (
	"slices"
	"time"
)

// SlotKind is the kind of eating occasion a Slot is.
type SlotKind string

const (
	Breakfast SlotKind = "breakfast"
	Lunch     SlotKind = "lunch"
	Snack     SlotKind = "snack"
	Dinner    SlotKind = "dinner"
)

// SlotKinds lists every SlotKind in the order of a day.
var SlotKinds = []SlotKind{Breakfast, Lunch, Snack, Dinner}

// Before is the kind before `k` in the day; breakfast has none, "".
func (k SlotKind) Before() SlotKind {
	if i := slices.Index(SlotKinds, k); i > 0 {
		return SlotKinds[i-1]
	}
	return ""
}

// SlotTimes is the Profile's time of day of each SlotKind, the same every day.
type SlotTimes map[SlotKind]TimeOfDay

// On is `times` on any day.
func (times SlotTimes) On(time.Time) SlotTimes { return times }

// SlotTimesByDay is the time of day of each SlotKind on a day, `day` at midnight in the
// clock's zone: SlotTimes, the same every day, or a SlotTimesChange.
type SlotTimesByDay interface {
	On(day time.Time) SlotTimes
}

// SlotTimesChange is the Profile's times of day across a change of them: Before until the
// day From, the one after the day of the change, and After from it on. A change takes
// effect from the next day so that a Slot that has passed stays passed. From is zero when
// there's no change to wait for.
type SlotTimesChange struct {
	Before, After SlotTimes
	From          time.Time
}

// On is the times of day in force on `day`, From and `day` each read as a date in its
// own zone.
func (c SlotTimesChange) On(day time.Time) SlotTimes {
	if DateOf(day).Before(DateOf(c.From)) {
		return c.Before
	}
	return c.After
}

// DateOf is the date of `t` in its zone, as midnight UTC: dates from different zones
// compare as dates.
func DateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// DefaultSlotTimes are the times of day of a Profile the User hasn't changed.
var DefaultSlotTimes = SlotTimes{Breakfast: 8 * 60, Lunch: 13 * 60, Snack: 17 * 60, Dinner: 20 * 60}

// NotAfterTheOneBefore is a kind's time of day not after the one before it in the day.
const NotAfterTheOneBefore Problem = "not after the one before"

// ParseSlotTimes reads SlotTimes as `typed`, by SlotKind, with a problem per field
// refused: a kind's time not after the one before's is refused on the later kind, and a
// field that isn't a time skips the order check against it.
func ParseSlotTimes(typed map[string]string) (SlotTimes, map[string]Problem) {
	times, problems := SlotTimes{}, map[string]Problem{}
	for _, k := range SlotKinds {
		t, problem := ParseTimeOfDay(typed[string(k)])
		if problem != "" {
			problems[string(k)] = problem
			continue
		}
		times[k] = t
		if before, ok := times[k.Before()]; ok && t <= before {
			problems[string(k)] = NotAfterTheOneBefore
		}
	}
	return times, problems
}

// Slot is one eating occasion: a SlotKind on a day, at midnight in the clock's zone.
type Slot struct {
	On   time.Time
	Kind SlotKind
}

// At is when `s` is, by `times`, on the wall clock of its day.
func (s Slot) At(times SlotTimesByDay) time.Time {
	y, m, d := s.On.Date()
	t := s.TimeOfDay(times)
	return time.Date(y, m, d, int(t/60), int(t%60), 0, 0, s.On.Location())
}

// ThawSlot is the Slot the frozen food `day`'s Slots need is thawed at: the dinner of the
// day before.
func ThawSlot(day time.Time) Slot { return Slot{On: day.AddDate(0, 0, -1), Kind: Dinner} }

// TimeOfDay is `s`'s time of day by `times`, those in force on its day.
func (s Slot) TimeOfDay(times SlotTimesByDay) TimeOfDay { return times.On(s.On)[s.Kind] }

// SlotNowFor is how long a Slot is now after its time of day, its last minute included.
const SlotNowFor = time.Hour

// DaySlots is the day's Slots as Today shows them at a moment.
type DaySlots struct {
	// First is the Slot now, or the next one when none is: FirstHasStarted tells which.
	First           Slot
	FirstHasStarted bool
	// Later are the day's Slots after First.
	Later []Slot
}

// DaySlotsAt is the day's Slots at `now`, by `times`. A Slot is now from its time of day
// up to and including SlotNowFor after, to the minute; the latest such is First.
// Otherwise First is the next Slot, tomorrow's breakfast once dinner's hour is past, and
// a dinner whose hour runs past midnight is still now after it.
func DaySlotsAt(now time.Time, times SlotTimesByDay) DaySlots {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	var slots []Slot
	for _, day := range []time.Time{today.AddDate(0, 0, -1), today, today.AddDate(0, 0, 1)} {
		for _, k := range SlotKinds {
			slots = append(slots, Slot{On: day, Kind: k})
		}
	}
	minute := now.Truncate(time.Minute)
	first, started := -1, false
	for i, s := range slots {
		if start := s.At(times); !now.Before(start) && !minute.After(start.Add(SlotNowFor)) {
			first, started = i, true
		}
	}
	if !started {
		for i, s := range slots {
			if s.At(times).After(now) {
				first = i
				break
			}
		}
	}
	ds := DaySlots{First: slots[first], FirstHasStarted: started}
	for _, s := range slots[first+1:] {
		if s.On.Equal(today) {
			ds.Later = append(ds.Later, s)
		}
	}
	return ds
}

// SlotPassesBetween reports whether the time of day of some Slot, by `times`, falls after
// `from` and by `to`, its days those of `to`'s zone, the clock's.
func SlotPassesBetween(times SlotTimesByDay, from, to time.Time) bool {
	y, m, d := from.In(to.Location()).Date()
	for day := time.Date(y, m, d, 0, 0, 0, 0, to.Location()); !day.After(to); day = day.AddDate(0, 0, 1) {
		for _, k := range SlotKinds {
			if t := (Slot{On: day, Kind: k}).At(times); t.After(from) && !t.After(to) {
				return true
			}
		}
	}
	return false
}

// Before reports whether `s` comes earlier than `o`.
func (s Slot) Before(o Slot) bool {
	if !s.On.Equal(o.On) {
		return s.On.Before(o.On)
	}
	return slices.Index(SlotKinds, s.Kind) < slices.Index(SlotKinds, o.Kind)
}

// next is the Slot after `s`: the next kind of its day, or the next day's first.
func (s Slot) next() Slot {
	if i := slices.Index(SlotKinds, s.Kind); i+1 < len(SlotKinds) {
		return Slot{On: s.On, Kind: SlotKinds[i+1]}
	}
	return Slot{On: s.On.AddDate(0, 0, 1), Kind: SlotKinds[0]}
}

// String is `s` as the planner reads it: "dinner on Thu 5 Nov".
func (s Slot) String() string { return string(s.Kind) + " on " + s.On.Format(PlannerDayLayout) }

// key is `s` as a map key: Slots on the same day in different zones are the same Slot.
func (s Slot) key() string { return s.On.Format(time.DateOnly) + " " + string(s.Kind) }

// Equal reports whether `s` and `o` are the same Slot: the same kind on the same day, in
// whatever zone each is.
func (s Slot) Equal(o Slot) bool { return s.key() == o.key() }
