package planning

import (
	"context"
	"slices"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// TodayDay is the day TodayPlan shows: its Slots by the Profile's times of day, those
// before Slots.First as the Plan fills them, PassedSlots, then Slots.First and each of
// Slots.Later, FilledSlots, and what tonight takes out of the freezer.
type TodayDay struct {
	Slots                    domain.DaySlots
	SlotTimes                domain.SlotTimesByDay
	PassedSlots, FilledSlots []FilledSlot
	Thaws                    []domain.Thaw
}

// AssumedMovements is what Dandori assumed since the User's visit to Today before, or
// since the start of the day if that is earlier, with what it touched by id.
type AssumedMovements struct {
	Days []domain.AssumedMovementsDay
	// Since is since when, zero for the start of the day: reporting a change keeps it.
	Since        time.Time
	Ingredients  map[int64]domain.Ingredient
	PortionNames map[int64]string
	// Deviations are those standing.
	Deviations []domain.Deviation
}

// LoggedNotPrepared is whether the Prep Session `prepSessionID` stands logged not
// prepared in `a`.
func (a AssumedMovements) LoggedNotPrepared(prepSessionID int64) bool {
	return domain.NotPreparedOf(a.Deviations, prepSessionID) != nil
}

// FilledSlot is a Slot as the Plan fills it, for Today.
type FilledSlot struct {
	Slot domain.Slot
	// DeviationStatus is how the Slot stands for a Deviation. One standing empties it.
	DeviationStatus
	// PortionName is the name of the Portion filling the Slot, "" when none does: no Plan
	// holds the Slot, or a Deviation emptied it.
	PortionName string
	// PortionPrepSession is the Prep Session the Portion comes from, nil for one already
	// in the kitchen, and StorageLocation where it is kept: where the kitchen holds it,
	// once it does.
	PortionPrepSession *domain.PrepSession
	StorageLocation    domain.StorageLocation
	// NotInKitchen is whether the kitchen doesn't hold the Portion, prepared or kept, nor
	// has eaten it there.
	NotInKitchen bool
	// PortionEaten is whether the Kitchen Ledger records the Portion eaten there, as the
	// scheduler assumes once its Slot's time has passed.
	PortionEaten bool
	// PrepSessions are the Prep Sessions at the Slot.
	PrepSessions []TodayPrepSession
}

// TodayPrepSession is a Prep Session at a Slot Today shows, with where each of its
// Ingredients would be taken from, by Ingredient id (domain.Walk.TakesFrom): nil once its
// Slot's time has passed, as it took them.
type TodayPrepSession struct {
	domain.PrepSession
	TakesFrom map[int64][]domain.StorageLocation
	// LoggedNotPrepared is whether it was logged not prepared, and CanLogNotPrepared
	// whether it can be (canLogNotPrepared).
	LoggedNotPrepared, CanLogNotPrepared bool
}

// OpensNotPrepared is whether `ps` opens its not-prepared sheet: it can be logged not
// prepared, or was.
func (ps TodayPrepSession) OpensNotPrepared() bool {
	return ps.LoggedNotPrepared || ps.CanLogNotPrepared
}

// prepSessionsAt are the Prep Sessions of `t` at `slot` at `now`, as Today shows them:
// those of `plan`, `t`'s with its Deviations laid over, with where each would take its
// Ingredients from by `w` while still to come, then those logged not prepared, which the
// overlay took out.
func (t timeline) prepSessionsAt(slot domain.Slot, plan domain.Plan, w domain.Walk, now time.Time) []TodayPrepSession {
	k := t.kitchen
	var sessions []TodayPrepSession
	for _, ps := range plan.PrepSessions {
		if !ps.Slot.Equal(slot) {
			continue
		}
		session := TodayPrepSession{PrepSession: ps, CanLogNotPrepared: canLogNotPrepared(k.Ledger, ps, now)}
		if slot.At(k.Times).After(now) {
			session.TakesFrom = w.TakesFrom(ps)
		}
		sessions = append(sessions, session)
	}
	for _, c := range k.Cycles {
		for _, ps := range c.Plan.PrepSessions {
			if ps.Slot.Equal(slot) && domain.NotPreparedOf(k.Deviations, ps.ID) != nil {
				sessions = append(sessions, TodayPrepSession{PrepSession: ps, LoggedNotPrepared: true, CanLogNotPrepared: canLogNotPrepared(k.Ledger, ps, now)})
			}
		}
	}
	return sessions
}

// Today is what Today shows the signed-in User of their planning at a moment.
type Today struct {
	// Current and Upcoming are their current and upcoming Cycles, each nil when they have
	// none, and DeliveryDue the upcoming one on its Delivery's day until the Delivery
	// arrives, nil otherwise.
	Current, Upcoming, DeliveryDue *domain.Cycle
	// Filled are the Slots asked for, in their order, as the Plans fill them, and Thaws
	// what tonight takes out of the freezer: those the kitchen recorded, or the Kitchen
	// Forecast's walked through tonight. A User without a Cycle has none filled and
	// no Thaws.
	Filled []FilledSlot
	Thaws  []domain.Thaw
	// HasPlan is whether the current or upcoming Cycle has a Plan, or one fills any of
	// the Slots asked for or thaws anything tonight.
	HasPlan bool
	// Reminders are the current and upcoming Cycles still to plan, in that order; a Cycle
	// with a Plan needing no new Plan Proposal, and nothing pending or going, has none.
	Reminders []Reminder
	// CycleToOrderID is the id of the upcoming Cycle while its Delivery waits to be
	// ordered: it is planned, its Plan needing no new Plan Proposal, with nothing pending
	// or going, and its Delivery tentative and not due; 0 when none is.
	CycleToOrderID int64
	// DeliveryPutAway is where a Delivery's lines go, while Today shows them, and
	// nil otherwise.
	DeliveryPutAway *DeliveryPutAway
}

// Reminder is a Cycle Today reminds the User of planning: its id, whether it is the
// upcoming Cycle or the current one, how planning it stands, and how many reported
// changes await a Plan Proposal of it. A Cycle whose Plan needs a new Plan Proposal and
// has reported changes awaiting one is reminded of twice, the need first.
type Reminder struct {
	CycleID        int64
	Upcoming       bool
	PlanningStatus PlanningStatus
	// AwaitingChanges is more than 0 only while PlanningStatus is ChangesAwaiting.
	AwaitingChanges int
	// CanPlan is whether Today offers to plan the Cycle again, or around its reported
	// changes: its Plan needs a new Plan Proposal, or they await one, and no other Cycle
	// is being planned or has one pending. A Cycle with both is planned around them.
	CanPlan bool
}

// TodayAt is what Today shows the signed-in User of their planning at `now`,
// `slots` filled.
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
		r := Reminder{CycleID: c.ID, Upcoming: c == t.upcoming, PlanningStatus: st}
		switch {
		case st == ChangesAwaiting:
			if c.NeedsProposal() { // a Slot is to come, or no change would await
				d.Reminders = append(d.Reminders, Reminder{CycleID: c.ID, Upcoming: r.Upcoming, PlanningStatus: PlanNeedsProposal})
			}
			r.AwaitingChanges = c.AwaitingChanges
			d.Reminders = append(d.Reminders, r)
		case st != Planned:
			d.Reminders = append(d.Reminders, r)
		case c.Delivery.State == domain.Tentative && !c.Delivery.ArrivedBy(now) && d.DeliveryDue == nil: // a Delivery due links its list itself
			d.CycleToOrderID = c.ID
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

// filledSlotsAt is each of `slots` as `t`'s Plans fill them at `now`, in the same order,
// as `filled`, and the Thaws of its kitchen on the evening of `now`'s day, as `thaws`.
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
		f.PrepSessions = t.prepSessionsAt(f.Slot, plan, w, now)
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

// fill gives `f` the name of the Portion `p` puts in its Slot, the Prep Session it comes
// from and where it is kept, `portions` naming one already in the kitchen.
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
