package planning

import (
	"context"
	"slices"
	"time"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
)

// TodayDay's PassedSlots are its Slots before Slots.First, and FilledSlots are
// Slots.First then each of Slots.Later.
type TodayDay struct {
	Slots                    domain.DaySlots
	SlotTimes                domain.SlotTimesByDay
	PassedSlots, FilledSlots []FilledSlot
	Thaws                    []domain.Thaw
}

// AssumedMovements are since the User's visit to Today before, or since the start of the
// day if that is earlier.
type AssumedMovements struct {
	Days []domain.AssumedMovementsDay
	// Since is since when, zero for the start of the day: reporting a change keeps it.
	Since time.Time
	kitchen.MovementNames
	Deviations []domain.Deviation
}

// slotMovements is nil with none assumed at `slot`, as once its Deviation left its only
// Portion uneaten; a thaw that evening isn't one.
func (a AssumedMovements) slotMovements(slot domain.Slot) *domain.AssumedMovementsAtSlot {
	for _, day := range a.Days {
		for i, r := range day.Rows {
			if !r.AreThaws && len(r.Movements) > 0 && r.Slot.Equal(slot) {
				return &day.Rows[i]
			}
		}
	}
	return nil
}

// EarlierDaysAndThaws are those the board of `now`'s day doesn't show.
func (a AssumedMovements) EarlierDaysAndThaws(now time.Time) AssumedMovements {
	var days []domain.AssumedMovementsDay
	for _, day := range a.Days {
		if sameDay(day.On, now) {
			day.Rows = slices.DeleteFunc(slices.Clone(day.Rows), func(r domain.AssumedMovementsAtSlot) bool { return !r.AreThaws })
		}
		if len(day.Rows) > 0 {
			days = append(days, day)
		}
	}
	a.Days = days
	return a
}

type FilledSlot struct {
	Slot domain.Slot
	// A Deviation standing empties the Slot.
	DeviationStatus
	// PortionName is "" when no Plan holds the Slot, or a Deviation emptied it.
	PortionName string
	// PortionPrepSession is nil for a Portion already in the kitchen. StorageLocation is
	// where the kitchen holds it, once it does.
	PortionPrepSession *domain.PrepSession
	StorageLocation    domain.StorageLocation
	// NotInKitchen is whether the kitchen doesn't hold the Portion, prepared or kept, nor
	// has eaten it there.
	NotInKitchen bool
	// PortionEaten is whether the Kitchen Ledger records the Portion eaten there, as the
	// scheduler assumes once its Slot's time has passed.
	PortionEaten bool
	PrepSessions []TodayPrepSession
}

// cookedThen is whether a Prep Session of a Recipe at the Slot itself prepares
// its Portion.
func (f FilledSlot) cookedThen() bool {
	ps := f.PortionPrepSession
	return ps != nil && ps.Recipe != nil && ps.Slot.Equal(f.Slot)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

type TodayPrepSession struct {
	domain.PrepSession
	// LoggedNotPrepared is whether it was logged not prepared, and CanLogNotPrepared
	// whether it can be, false once it was.
	LoggedNotPrepared, CanLogNotPrepared bool
}

func (ps TodayPrepSession) OpensNotPrepared() bool {
	return ps.LoggedNotPrepared || ps.CanLogNotPrepared
}

// prepSessionsAt lists those logged not prepared last, as the Deviations laid over `plan`
// took them out.
func (t timeline) prepSessionsAt(slot domain.Slot, plan domain.Plan, now time.Time) []TodayPrepSession {
	k := t.kitchen
	var sessions []TodayPrepSession
	for _, ps := range plan.PrepSessions {
		if !ps.Slot.Equal(slot) {
			continue
		}
		sessions = append(sessions, TodayPrepSession{PrepSession: ps, CanLogNotPrepared: canLogNotPrepared(k.Ledger, ps, now)})
	}
	for _, c := range k.Cycles {
		for _, ps := range c.Plan.PrepSessions {
			if ps.Slot.Equal(slot) && domain.NotPreparedOf(k.Deviations, ps.ID) != nil {
				sessions = append(sessions, TodayPrepSession{PrepSession: ps, LoggedNotPrepared: true})
			}
		}
	}
	return sessions
}

type Today struct {
	// Current and Upcoming are nil when the User has none, and DeliveryDue is the
	// upcoming Cycle on its Delivery's day until the Delivery arrives, nil otherwise.
	Current, Upcoming, DeliveryDue *domain.Cycle
	// Filled are the Slots asked for, in their order. Thaws are what the kitchen recorded
	// tonight, or else the Kitchen Forecast's walked through tonight.
	Filled []FilledSlot
	Thaws  []domain.Thaw
	// HasPlan is whether the current or upcoming Cycle has a Plan, or one fills any of
	// the Slots asked for or thaws anything tonight.
	HasPlan bool
	// Reminders are the current and upcoming Cycles still to plan, in that order; a Cycle
	// with a Plan needing no new Plan Proposal, and nothing pending or going, has none.
	Reminders []Reminder
	// CycleToOrder is the upcoming Cycle while its Delivery waits to be ordered: it is
	// planned, its Plan needing no new Plan Proposal, with nothing pending or going, and
	// its Delivery tentative and not due; nil when none is.
	CycleToOrder *domain.Cycle
	// DeliveryPutAway is nil while Today shows none.
	DeliveryPutAway *DeliveryPutAway
}

// A Cycle whose Plan needs a new Plan Proposal and has reported changes awaiting one is
// reminded of twice, the need first.
type Reminder struct {
	CycleID        int64
	Upcoming       bool
	DeliveryOn     time.Time
	PlanningStatus PlanningStatus
	// AwaitingChanges is more than 0 only while PlanningStatus is ChangesAwaiting.
	AwaitingChanges int
	// CanPlan is whether Today offers to plan the Cycle again, or around its reported
	// changes: its Plan needs a new Plan Proposal, or they await one, and no other Cycle
	// is being planned or has one pending. A Cycle with both is planned around them.
	CanPlan bool
}

func (s *Service) TodayAt(ctx context.Context, now time.Time, slots []domain.Slot) (Today, error) {
	t, err := s.timeline(ctx, now)
	if err != nil {
		return Today{}, err
	}
	d := Today{Current: t.current, Upcoming: t.upcoming, DeliveryPutAway: t.deliveryPutAway(now)}
	if u := t.upcoming; u != nil && !now.Before(u.Delivery.On) && !u.Delivery.ArrivedBy(now) {
		d.DeliveryDue = u
	}
	d.Filled, d.Thaws = t.filledSlotsAt(now, slots)
	d.HasPlan = len(d.Thaws) > 0 || slices.ContainsFunc(d.Filled, func(f FilledSlot) bool { return f.PortionName != "" || len(f.PrepSessions) > 0 })
	for _, c := range []*domain.Cycle{t.current, t.upcoming} {
		if c == nil {
			continue
		}
		st := t.status[c.ID]
		d.HasPlan = d.HasPlan || st == Planned || st == PlanNeedsProposal || st == ChangesAwaiting
		r := Reminder{CycleID: c.ID, Upcoming: c == t.upcoming, DeliveryOn: c.Delivery.On, PlanningStatus: st}
		switch {
		case st == ChangesAwaiting:
			if c.NeedsProposal() { // a Slot is to come, or no change would await
				d.Reminders = append(d.Reminders, Reminder{CycleID: c.ID, Upcoming: r.Upcoming, DeliveryOn: r.DeliveryOn, PlanningStatus: PlanNeedsProposal})
			}
			r.AwaitingChanges = c.AwaitingChanges
			d.Reminders = append(d.Reminders, r)
		case st != Planned:
			d.Reminders = append(d.Reminders, r)
		case c.Delivery.State == domain.Tentative && !c.Delivery.ArrivedBy(now) && d.DeliveryDue == nil: // a Delivery due links its list itself
			d.CycleToOrder = c
		}
	}
	for i, r := range d.Reminders {
		d.Reminders[i].CanPlan = (r.PlanningStatus == PlanNeedsProposal || r.PlanningStatus == ChangesAwaiting) &&
			!slices.ContainsFunc(d.Reminders, func(o Reminder) bool {
				return o.PlanningStatus == BeingPlanned || o.PlanningStatus == ProposalWaiting ||
					o.PlanningStatus == ChangesAwaiting && r.PlanningStatus == PlanNeedsProposal && o.CycleID == r.CycleID
			})
	}
	return d, nil
}

func (t timeline) filledSlotsAt(now time.Time, slots []domain.Slot) (filled []FilledSlot, thaws []domain.Thaw) {
	filled = make([]FilledSlot, len(slots))
	for i, slot := range slots {
		filled[i].Slot = slot
	}
	if len(t.cycles) == 0 {
		return filled, nil
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	k := t.kitchen
	through := domain.Slot{On: today, Kind: domain.Dinner}.At(k.Times)
	for _, slot := range slots {
		if at := slot.At(k.Times); at.After(through) {
			through = at
		}
	}
	forecast := t.forecast()
	plan, w := forecast.Plan(), forecast.Through(through)
	held := k.Ledger.PortionLocationsAt(now)
	for i := range filled {
		f := &filled[i]
		f.DeviationStatus = deviationStatusOf(f.Slot, k.Deviations, t.cycles, k.Times, now)
		fill(f, plan, k.Portions)
		f.PrepSessions = t.prepSessionsAt(f.Slot, plan, now)
		id, ok := plan.FillingPortionID(f.Slot, k.PortionIDByPlannedID)
		if !ok {
			continue // nothing fills it, or not prepared yet
		}
		at, isHeld := held[id]
		if isHeld {
			f.StorageLocation = at
		}
		f.PortionEaten = k.Ledger.EatenPortionIDs(f.Slot)[id]
		f.NotInKitchen = !isHeld && !f.PortionEaten
	}
	return filled, w.Thaws(today)
}

func fill(f *FilledSlot, p domain.Plan, portions []domain.Portion) {
	for _, slot := range p.PlannedSlots() {
		switch {
		case !slot.Slot.Equal(f.Slot):
		case slot.PrepSession != nil:
			f.PortionName, f.PortionPrepSession, f.StorageLocation = slot.PrepSession.Name(), slot.PrepSession, slot.PlannedPortion.Location
			return
		case slot.PlannedPortion != nil: // another Cycle's Plan prepares it
			return
		default:
			if i := slices.IndexFunc(portions, func(p domain.Portion) bool { return p.ID == slot.PortionID }); i >= 0 {
				f.PortionName = portions[i].Name
			}
			return
		}
	}
}
