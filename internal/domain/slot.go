package domain

import (
	"cmp"
	"slices"
	"time"
)

type SlotKind string

const (
	Breakfast SlotKind = "breakfast"
	Lunch     SlotKind = "lunch"
	Snack     SlotKind = "snack"
	Dinner    SlotKind = "dinner"
)

// SlotKinds lists every SlotKind in the order of a day.
var SlotKinds = []SlotKind{Breakfast, Lunch, Snack, Dinner}

// Before is "" for breakfast.
func (k SlotKind) Before() SlotKind {
	if i := slices.Index(SlotKinds, k); i > 0 {
		return SlotKinds[i-1]
	}
	return ""
}

type SlotTimes map[SlotKind]TimeOfDay

// On is the same every day.
func (times SlotTimes) On(time.Time) SlotTimes { return times }

// SlotTimesByDay takes a `day` at midnight in the clock's zone.
type SlotTimesByDay interface {
	On(day time.Time) SlotTimes
}

// SlotTimesChange is Before until the day From, and After from it on. From is the day
// after the change, so that a Slot that has passed stays passed, and zero when there's no
// change to wait for.
type SlotTimesChange struct {
	Before, After SlotTimes
	From          time.Time
}

// On reads From and `day` each as a date in its own zone.
func (c SlotTimesChange) On(day time.Time) SlotTimes {
	if DateOf(day).Before(DateOf(c.From)) {
		return c.Before
	}
	return c.After
}

// DateOf is the date of `t` in its zone, as midnight UTC: dates from different zones
// compare as dates.
func DateOf(t time.Time) time.Time { return MidnightIn(t, time.UTC) }

// SameDay reads `a` and `b` each as a date in its own zone.
func SameDay(a, b time.Time) bool { return DateOf(a).Equal(DateOf(b)) }

// MidnightIn starts, in `zone`, the date `t` has in its own zone.
func MidnightIn(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, zone)
}

var DefaultSlotTimes = SlotTimes{Breakfast: 8 * 60, Lunch: 13 * 60, Snack: 17 * 60, Dinner: 20 * 60}

const NotAfterTheOneBefore Problem = "not after the one before"

// ParseSlotTimes refuses a kind's time not after the one before's on the later kind,
// unless the one before isn't a time.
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

// Slot's On is its day, at midnight in the clock's zone.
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

// ThawSlot is when the frozen food `day`'s Slots need is thawed: the dinner of the
// day before.
func ThawSlot(day time.Time) Slot { return Slot{On: day.AddDate(0, 0, -1), Kind: Dinner} }

func (s Slot) TimeOfDay(times SlotTimesByDay) TimeOfDay { return times.On(s.On)[s.Kind] }

// SlotNowFor is how long a Slot is now after its time of day, its last minute included.
const SlotNowFor = time.Hour

type DaySlots struct {
	// First is the Slot now, or the next one when none is: FirstHasStarted tells which.
	First           Slot
	FirstHasStarted bool
	Later           []Slot
}

// DaySlotsAt takes a Slot as now up to and including SlotNowFor after its time, to the
// minute, even past midnight, and the latest such as First. Once dinner's hour is past,
// First is tomorrow's breakfast.
func DaySlotsAt(now time.Time, times SlotTimesByDay) DaySlots {
	today := MidnightIn(now, now.Location())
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

// SlotPassesBetween takes `from` as excluded and `to` as included, the days those of
// `to`'s zone, the clock's.
func SlotPassesBetween(times SlotTimesByDay, from, to time.Time) bool {
	for day := MidnightIn(from.In(to.Location()), to.Location()); !day.After(to); day = day.AddDate(0, 0, 1) {
		for _, k := range SlotKinds {
			if t := (Slot{On: day, Kind: k}).At(times); t.After(from) && !t.After(to) {
				return true
			}
		}
	}
	return false
}

func (s Slot) Compare(o Slot) int {
	return cmp.Or(s.On.Compare(o.On), cmp.Compare(slices.Index(SlotKinds, s.Kind), slices.Index(SlotKinds, o.Kind)))
}

func (s Slot) Before(o Slot) bool { return s.Compare(o) < 0 }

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

// Equal holds whatever zone each is in (key).
func (s Slot) Equal(o Slot) bool { return s.key() == o.key() }
