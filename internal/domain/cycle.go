package domain

import (
	"slices"
	"time"
)

// The lengths of a Cycle in days after its Delivery's date: its end date unless the User
// types one, and the longest a planning Run plans in one go.
const (
	DefaultCycleDays = 10
	MaxCycleDays     = 14
)

// The fields of opening a Cycle, as typed.
const (
	CycleDelivery = "delivery"
	CycleFrom     = "from"
	CycleTo       = "to"
	CycleEnds     = "ends"
)

// Why opening a Cycle is refused on a field.
const (
	// NotAfterFrom is a Delivery window ending before it starts, or as it starts.
	NotAfterFrom Problem = "not after from"
	// AlreadyEnded is a Delivery window that has already ended, on its date when that was
	// before today.
	AlreadyEnded Problem = "already ended"
	// NotAfterDelivery is an end date on or before the Delivery's date.
	NotAfterDelivery Problem = "not after the delivery"
	// TooLong is an end date more than MaxCycleDays after the Delivery's date.
	TooLong Problem = "too long"
)

// Delivery is one supermarket delivery: its day, at midnight in the clock's zone, its
// time window on that day, and where it is.
type Delivery struct {
	On       time.Time
	From, To TimeOfDay
	// State is never stored with the Delivery a planning Run names: it had arrived.
	// Whether it has arrived is ArrivedBy, by the clock: Arrived only records it
	// put away.
	State DeliveryState `json:"-"`
	// OrderedAt is when the User marked it ordered: zero while it never was.
	OrderedAt time.Time `json:"-"`
}

// NeverOrdered reports whether `d` has arrived by `now` without the User marking it
// ordered: its Grocery List is fixed at arrival.
func (d Delivery) NeverOrdered(now time.Time) bool { return d.ArrivedBy(now) && d.OrderedAt.IsZero() }

// ArrivedBy reports whether `d` has arrived by `now`: its window has ended. It may not be
// put away yet, its State not Arrived, until the kitchen is brought up to now.
func (d Delivery) ArrivedBy(now time.Time) bool { return !d.Arrives().After(now) }

// SetsSplits reports whether a Plan of `d`'s Cycle decided at `decided` sets the freezer
// splits `d` is put away by: one decided before `d` arrives does. One decided after keeps
// the splits of the Plan as it stood when `d` arrived.
func (d Delivery) SetsSplits(decided time.Time) bool { return !d.ArrivedBy(decided) }

// DeliveryState is where a Delivery is: tentative until the User marks it ordered, which
// they can undo, and arrived, neither, once it is put away.
type DeliveryState string

const (
	Tentative DeliveryState = "tentative"
	Ordered   DeliveryState = "ordered"
	Arrived   DeliveryState = "arrived"
)

// Starts is when `d`'s window starts.
func (d Delivery) Starts() time.Time { return d.at(d.From) }

// Arrives is when `d` is taken to have arrived: the end of its window.
func (d Delivery) Arrives() time.Time { return d.at(d.To) }

// PutAwayEnds is when Today stops showing where `d`'s lines go: the end of the day after
// its day, so a Delivery unpacked the next morning still has them.
func (d Delivery) PutAwayEnds() time.Time { return d.On.AddDate(0, 0, 2) }

// at is `t` on `d`'s day.
func (d Delivery) at(t TimeOfDay) time.Time {
	y, m, day := d.On.Date()
	return time.Date(y, m, day, int(t/60), int(t%60), 0, 0, d.On.Location())
}

// Cycle is the stretch one Delivery has to last, to its end date: a day at midnight in
// the clock's zone.
type Cycle struct {
	// ID is the Cycle's id, 0 for one not stored yet.
	ID       int64
	Delivery Delivery
	Ends     time.Time
	// Until is when the next Cycle's Delivery arrives, zero while none is opened: the
	// Slots after it are the next Cycle's.
	Until time.Time
	// NeedsProposalSince is when what its Plan counts on carrying over last changed,
	// leaving it needing a new Plan Proposal; zero while it doesn't.
	NeedsProposalSince time.Time
	// AwaitingChanges is how many reported changes, Deviations and removals of one its
	// Plan relied on, await a Plan Proposal of it.
	AwaitingChanges int
}

// NeedsProposal reports whether `c`'s Plan needs a new Plan Proposal.
func (c Cycle) NeedsProposal() bool { return !c.NeedsProposalSince.IsZero() }

// NeedsProposalAt reports whether `c`'s Plan needs a new Plan Proposal at `now`, with a
// Slot by `times` still to come for one to plan.
func (c Cycle) NeedsProposalAt(now time.Time, times SlotTimesByDay) bool {
	return c.NeedsProposal() && c.hasSlotToCome(now, times)
}

// AwaitingChangesAt is `c`'s AwaitingChanges at `now`, 0 with no Slot by `times` still to
// come for a Plan Proposal to plan.
func (c Cycle) AwaitingChangesAt(now time.Time, times SlotTimesByDay) int {
	if !c.hasSlotToCome(now, times) {
		return 0
	}
	return c.AwaitingChanges
}

// hasSlotToCome reports whether a Slot of `c` by `times` is still to come at `now`.
func (c Cycle) hasSlotToCome(now time.Time, times SlotTimesByDay) bool {
	return slices.ContainsFunc(c.Slots(times), func(s Slot) bool { return s.At(times).After(now) })
}

// CycleStatus is where a Cycle is in its life.
type CycleStatus string

const (
	Upcoming CycleStatus = "upcoming"
	Current  CycleStatus = "current"
	Closed   CycleStatus = "closed"
)

// ParseCycle reads a Cycle opened at `now` as `typed`, by field, in `l`'s order of day
// and month, with a problem per field refused. A blank end date is DefaultCycleDays after
// the Delivery's date.
func ParseCycle(l Language, typed map[string]string, now time.Time) (Cycle, map[string]Problem) {
	problems := map[string]Problem{}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	date := func(field string) time.Time {
		t, problem := ParseDate(l, typed[field])
		if problem != "" {
			problems[field] = problem
			return time.Time{}
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	}
	clock := func(field string) TimeOfDay {
		t, problem := ParseTimeOfDay(typed[field])
		if problem != "" {
			problems[field] = problem
		}
		return t
	}
	var c Cycle
	c.Delivery.On, c.Delivery.From, c.Delivery.To = date(CycleDelivery), clock(CycleFrom), clock(CycleTo)
	dated := problems[CycleDelivery] == ""
	if dated && c.Delivery.On.Before(today) {
		problems[CycleDelivery] = AlreadyEnded
	}
	switch {
	case problems[CycleTo] != "":
	case problems[CycleFrom] == "" && c.Delivery.To <= c.Delivery.From:
		problems[CycleTo] = NotAfterFrom
	case problems[CycleDelivery] == "" && c.Delivery.ArrivedBy(now):
		problems[CycleTo] = AlreadyEnded
	}
	if typed[CycleEnds] == "" {
		if dated {
			c.Ends = c.Delivery.On.AddDate(0, 0, DefaultCycleDays)
		}
	} else if c.Ends = date(CycleEnds); dated && problems[CycleEnds] == "" {
		switch {
		case !c.Ends.After(c.Delivery.On):
			problems[CycleEnds] = NotAfterDelivery
		case c.Ends.After(c.Delivery.On.AddDate(0, 0, MaxCycleDays)):
			problems[CycleEnds] = TooLong
		}
	}
	if len(problems) > 0 {
		return Cycle{}, problems
	}
	return c, nil
}

// CycleStatuses are the status at `now` of each of `cycles`, in the order of their
// Deliveries: upcoming until its Delivery arrives, current until the next one's does,
// then closed.
func CycleStatuses(cycles []Cycle, now time.Time) []CycleStatus {
	statuses := make([]CycleStatus, len(cycles))
	for i, c := range cycles {
		switch {
		case !c.Delivery.ArrivedBy(now):
			statuses[i] = Upcoming
		case i+1 < len(cycles) && cycles[i+1].Delivery.ArrivedBy(now):
			statuses[i] = Closed
		default:
			statuses[i] = Current
		}
	}
	return statuses
}

// Slots are `c`'s Slots by `times`, from the first after its Delivery arrives to the last
// of its end date, or the last before Until, every kind every day.
func (c Cycle) Slots(times SlotTimesByDay) []Slot {
	var slots []Slot
	for on := c.Delivery.On; !on.After(c.Ends); on = on.AddDate(0, 0, 1) {
		for _, k := range SlotKinds {
			s := Slot{On: on, Kind: k}
			if at := s.At(times); at.After(c.Delivery.Arrives()) && (c.Until.IsZero() || !at.After(c.Until)) {
				slots = append(slots, s)
			}
		}
	}
	return slots
}
