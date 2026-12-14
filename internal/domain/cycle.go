package domain

import (
	"slices"
	"time"
)

// In days after the Delivery's date: a Cycle's end unless the User types one, and the
// longest a planning Run plans in one go.
const (
	DefaultCycleDays = 10
	MaxCycleDays     = 14
)

// The fields of opening a Cycle.
const (
	CycleDelivery = "delivery"
	CycleFrom     = "from"
	CycleTo       = "to"
	CycleEnds     = "ends"
)

// Why opening a Cycle is refused on a field.
const (
	NotAfterFrom Problem = "not after from"
	// AlreadyEnded is of the Delivery's window, refused on its date when that is
	// before today.
	AlreadyEnded     Problem = "already ended"
	NotAfterDelivery Problem = "not after the delivery"
	TooLong          Problem = "too long"
)

// Delivery's On is its day, at midnight in the clock's zone.
type Delivery struct {
	On       time.Time
	From, To TimeOfDay
	// State is Arrived once it is put away: whether it has arrived is ArrivedBy, by the
	// clock. The Delivery a planning Run names is stored without it: it had arrived.
	State DeliveryState `json:"-"`
	// OrderedAt is zero while the User never marked it ordered.
	OrderedAt time.Time `json:"-"`
}

func (d Delivery) NeverOrdered(now time.Time) bool { return d.ArrivedBy(now) && d.OrderedAt.IsZero() }

// ArrivedBy goes by the clock: `d` may not be put away yet, its State not Arrived, until
// the kitchen is brought up to now.
func (d Delivery) ArrivedBy(now time.Time) bool { return !d.Arrives().After(now) }

// SetsSplits reports whether a Plan decided at `decided` sets the freezer splits `d` is
// put away by. One decided once `d` has arrived keeps those of the Plan as it stood then.
func (d Delivery) SetsSplits(decided time.Time) bool { return !d.ArrivedBy(decided) }

// DeliveryState is Tentative until the User marks it ordered, which they can undo, and
// Arrived for good once it is put away.
type DeliveryState string

const (
	Tentative DeliveryState = "tentative"
	Ordered   DeliveryState = "ordered"
	Arrived   DeliveryState = "arrived"
)

func (d Delivery) Starts() time.Time { return d.at(d.From) }

// Arrives is when `d` is taken to have arrived: the end of its window.
func (d Delivery) Arrives() time.Time { return d.at(d.To) }

// PutAwayEnds is when Today stops showing where `d`'s lines go: the end of the next day,
// so a Delivery unpacked the next morning still has them.
func (d Delivery) PutAwayEnds() time.Time { return d.On.AddDate(0, 0, 2) }

func (d Delivery) at(t TimeOfDay) time.Time {
	y, m, day := d.On.Date()
	return time.Date(y, m, day, int(t/60), int(t%60), 0, 0, d.On.Location())
}

// Cycle's Ends is its last day, at midnight in the clock's zone.
type Cycle struct {
	// ID is 0 for one not stored yet.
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

func (c Cycle) NeedsProposal() bool { return !c.NeedsProposalSince.IsZero() }

// NeedsProposalAt is false once no Slot is still to come for a Plan Proposal to plan.
func (c Cycle) NeedsProposalAt(now time.Time, times SlotTimesByDay) bool {
	return c.NeedsProposal() && c.hasSlotToCome(now, times)
}

// AwaitingChangesAt is 0 once no Slot is still to come for a Plan Proposal to plan.
func (c Cycle) AwaitingChangesAt(now time.Time, times SlotTimesByDay) int {
	if !c.hasSlotToCome(now, times) {
		return 0
	}
	return c.AwaitingChanges
}

func (c Cycle) hasSlotToCome(now time.Time, times SlotTimesByDay) bool {
	return slices.ContainsFunc(c.Slots(times), func(s Slot) bool { return s.At(times).After(now) })
}

type CycleStatus string

const (
	Upcoming CycleStatus = "upcoming"
	Current  CycleStatus = "current"
	Closed   CycleStatus = "closed"
)

// ParseCycle gives a problem per field refused. A blank end date is DefaultCycleDays
// after the Delivery's.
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

// CycleStatuses takes `cycles` in the order of their Deliveries: each is Current from its
// Delivery's arrival until the next one's.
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

// Slots are from the first after the Delivery arrives to the last of the end date, or of
// those not after Until.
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
