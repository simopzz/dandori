// Package today is Today, the page a User opens Dandori on: the day's Slot now or next by
// the Profile's times of day, set large, and all the day's Slots, each with what fills it
// and when to start preparing it, a Delivery due that day, where a Delivery's lines go,
// what Dandori assumed since the User last looked, how up to date the kitchen is, and an
// offer to open a Cycle while there's none.
package today

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/planning"
	"github.com/simopzz/dandori/internal/profile"
)

// Service is what Today shows the signed-in User.
type Service struct {
	pool     *pgxpool.Pool
	profile  *profile.Service
	ledger   *ledger.Service
	planning *planning.Service
	kitchen  *kitchen.Service
}

// New creates the Service.
func New(pool *pgxpool.Pool, profile *profile.Service, ledger *ledger.Service, planning *planning.Service, kitchen *kitchen.Service) *Service {
	return &Service{pool: pool, profile: profile, ledger: ledger, planning: planning, kitchen: kitchen}
}

// DayView is what Today shows at a moment.
type DayView struct {
	Slots     domain.DaySlots
	SlotTimes domain.SlotTimesByDay
	// FilledSlots are Slots.First, then each of Slots.Later, as the Plan fills them;
	// PassedSlots are the day's Slots before Slots.First, as it filled them.
	FilledSlots []planning.FilledSlot
	PassedSlots []planning.FilledSlot
	// HasPlan is whether the current or upcoming Cycle has a Plan, or one fills any of
	// the Slots Today shows or thaws anything tonight.
	HasPlan bool
	// LastBeat is when the scheduler last brought the kitchen up to now; EverBeaten is
	// false until it first has.
	LastBeat   time.Time
	EverBeaten bool
	// PlanningReminders are the User's current and upcoming Cycles still to plan, in that
	// order, each as Today reminds them of it; a Cycle with a Plan needing no new Plan
	// Proposal, and nothing pending or going, has none.
	PlanningReminders []PlanningReminder
	// CycleToOrderID is the id of the upcoming Cycle while its Delivery waits to be
	// ordered: it is planned, its Plan needing no new Plan Proposal, with nothing pending
	// or going, and its Delivery tentative and not due; 0 when none is.
	CycleToOrderID int64
	// OpenCycleOffer is what Today offers about opening a Cycle.
	OpenCycleOffer OpenCycleOffer
	// DeliveryPutAway is where a Delivery's lines go, while Today shows them, and
	// nil otherwise.
	DeliveryPutAway *DeliveryPutAway
	// Thaws are what tonight takes out of the freezer, the evening before the next
	// day's Slots.
	Thaws []domain.Thaw
	// DeliveryDueCycle is the upcoming Cycle on its Delivery's day until the Delivery
	// arrives, and nil otherwise.
	DeliveryDueCycle *domain.Cycle
	// AssumedMovements is what Dandori assumed since the User last looked.
	AssumedMovements AssumedMovements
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

// recordVisitAndAssumedMovements records the signed-in User's visit to Today at `now`,
// and is what Dandori assumed since the visit before, or `assumedSince` if that is
// earlier and not zero, and at least since the start of `now`'s day.
func (s *Service) recordVisitAndAssumedMovements(ctx context.Context, assumedSince, now time.Time) (a AssumedMovements, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		previousVisit, ok, err := recordVisit(ctx, tx, now)
		if err != nil {
			return err
		}
		y, m, d := now.Date()
		since := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
		if ok && previousVisit.Before(since) {
			since, a.Since = previousVisit, previousVisit
		}
		if !assumedSince.IsZero() && assumedSince.Before(since) {
			since, a.Since = assumedSince, assumedSince
		}
		movements, err := ledger.LoadAssumedMovements(ctx, tx, since, now)
		if err != nil {
			return err
		}
		deviations, err := planning.LoadDeviations(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		if a.Days = domain.AssumedMovementsByDay(movements, deviations); len(a.Days) == 0 {
			return nil
		}
		a.Deviations = deviations
		ings, err := ingredients.LoadIngredients(ctx, tx)
		if err != nil {
			return err
		}
		portions, err := ledger.LoadPortions(ctx, tx)
		if err != nil {
			return err
		}
		a.Ingredients, a.PortionNames = make(map[int64]domain.Ingredient, len(ings)), make(map[int64]string, len(portions))
		for _, ing := range ings {
			a.Ingredients[ing.ID] = ing
		}
		for _, p := range portions {
			a.PortionNames[p.ID] = p.Name
		}
		return nil
	})
	return a, err
}

// passedSlots are the Slots of `now`'s day before `first`, the Slot now or next: all of
// them once `first` is tomorrow's, none while it is still yesterday's dinner.
func passedSlots(now time.Time, first domain.Slot) []domain.Slot {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	var passed []domain.Slot
	for _, k := range domain.SlotKinds {
		s := domain.Slot{On: today, Kind: k}
		if s.Equal(first) || first.On.Before(today) {
			break
		}
		passed = append(passed, s)
	}
	return passed
}

// DeliveryPutAway is where a Delivery's lines go, and, once it has arrived, what the
// kitchen holds: a line's Stock Item holding nothing can't be moved.
type DeliveryPutAway struct {
	planning.DeliveryPutAway
	Kitchen kitchen.Contents
}

// DeliveryPutAwayAt is the DeliveryPutAway Today shows at `now`, nil while it shows none.
func (s *Service) DeliveryPutAwayAt(ctx context.Context, now time.Time) (*DeliveryPutAway, error) {
	p, err := s.planning.DeliveryPutAwayAt(ctx, now)
	if err != nil || p == nil {
		return nil, err
	}
	shown := &DeliveryPutAway{DeliveryPutAway: *p}
	if p.Arrived {
		shown.Kitchen, err = s.kitchen.Contents(ctx, now)
	}
	return shown, err
}

// PlanningReminder is a Cycle Today reminds the User of planning: its id, whether it is
// the upcoming Cycle or the current one, how planning it stands, and how many reported
// changes await a Plan Proposal of it.
type PlanningReminder struct {
	CycleID        int64
	Upcoming       bool
	PlanningStatus planning.PlanningStatus
	// AwaitingChanges is 0 unless PlanningStatus is ChangesAwaiting.
	AwaitingChanges int
}

// canPlan reports whether Today offers to plan `r`'s Cycle again, or around its reported
// changes: its Plan needs a new Plan Proposal, or they await one, and no other Cycle of
// `d` is being planned or has one pending. A Cycle with both is planned around them.
func (d DayView) canPlan(r PlanningReminder) bool {
	if r.PlanningStatus != planning.PlanNeedsProposal && r.PlanningStatus != planning.ChangesAwaiting {
		return false
	}
	return !slices.ContainsFunc(d.PlanningReminders, func(o PlanningReminder) bool {
		return o.PlanningStatus == planning.BeingPlanned || o.PlanningStatus == planning.ProposalWaiting ||
			o.PlanningStatus == planning.ChangesAwaiting && r.PlanningStatus == planning.PlanNeedsProposal && o.CycleID == r.CycleID
	})
}

// OpenCycleOffer is what Today offers about opening a Cycle.
type OpenCycleOffer int

const (
	// NoOffer is offering nothing: a Cycle is upcoming, or the current one ends later
	// than openUpcomingDays from now.
	NoOffer OpenCycleOffer = iota
	// OpenFirst is offering to open a Cycle, while the User has none current or upcoming.
	OpenFirst
	// OpenUpcoming is offering to open the upcoming Cycle, from openUpcomingDays before
	// the current one's end date.
	OpenUpcoming
	// TargetsFirst is pointing to the Profile instead, while the Targets aren't set:
	// opening would be refused.
	TargetsFirst
)

// openUpcomingDays is how many days before the current Cycle's end date Today says to
// open the upcoming one, so it is planned and ordered in time.
const openUpcomingDays = 3

// openCycleOffer is what Today offers at `now` about opening a Cycle, with the User's
// `current` and `upcoming` Cycles, each nil when they have none.
func openCycleOffer(current, upcoming *domain.Cycle, now time.Time) OpenCycleOffer {
	switch {
	case upcoming != nil:
		return NoOffer
	case current == nil:
		return OpenFirst
	case !now.Before(current.Ends.AddDate(0, 0, -openUpcomingDays)):
		return OpenUpcoming
	}
	return NoOffer
}

// DayViewAt is what Today shows the signed-in User at `now`, which it records as their
// visit, what it assumed listed from `assumedSince` on, if that is earlier and not zero.
func (s *Service) DayViewAt(ctx context.Context, assumedSince, now time.Time) (DayView, error) {
	times, err := s.profile.SlotTimesChange(ctx)
	if err != nil {
		return DayView{}, err
	}
	beat, beaten, err := s.ledger.LastBeat(ctx)
	if err != nil {
		return DayView{}, err
	}
	current, upcoming, err := s.planning.OpenCycles(ctx, now)
	if err != nil {
		return DayView{}, err
	}
	d := DayView{
		Slots: domain.DaySlotsAt(now, times), SlotTimes: times, LastBeat: beat, EverBeaten: beaten,
		OpenCycleOffer: openCycleOffer(current, upcoming, now),
	}
	if upcoming != nil && !now.Before(upcoming.Delivery.On) && !upcoming.Delivery.ArrivedBy(now) {
		d.DeliveryDueCycle = upcoming
	}
	if d.OpenCycleOffer != NoOffer {
		targets, err := s.profile.Targets(ctx)
		if err != nil {
			return DayView{}, err
		}
		if !targets.Saved() {
			d.OpenCycleOffer = TargetsFirst
		}
	}
	if d.DeliveryPutAway, err = s.DeliveryPutAwayAt(ctx, now); err != nil {
		return DayView{}, err
	}
	passed := passedSlots(now, d.Slots.First)
	filled, thaws, err := s.planning.FilledSlotsAt(ctx, now, slices.Concat(passed, []domain.Slot{d.Slots.First}, d.Slots.Later))
	if err != nil {
		return DayView{}, err
	}
	d.PassedSlots, d.FilledSlots, d.Thaws = filled[:len(passed)], filled[len(passed):], thaws
	d.HasPlan = len(thaws) > 0 || slices.ContainsFunc(filled, func(f planning.FilledSlot) bool { return f.PortionName != "" || len(f.PrepSessions) > 0 })
	for _, c := range []*domain.Cycle{current, upcoming} {
		if c == nil {
			continue
		}
		st, err := s.planning.PlanningStatusOf(ctx, *c, now)
		if err != nil {
			return DayView{}, err
		}
		d.HasPlan = d.HasPlan || st == planning.Planned || st == planning.PlanNeedsProposal || st == planning.ChangesAwaiting
		switch {
		case st == planning.ChangesAwaiting:
			if c.NeedsProposal() {
				d.PlanningReminders = append(d.PlanningReminders, PlanningReminder{CycleID: c.ID, Upcoming: c == upcoming, PlanningStatus: planning.PlanNeedsProposal})
			}
			d.PlanningReminders = append(d.PlanningReminders, PlanningReminder{CycleID: c.ID, Upcoming: c == upcoming, PlanningStatus: st, AwaitingChanges: c.AwaitingChanges})
		case st != planning.Planned:
			d.PlanningReminders = append(d.PlanningReminders, PlanningReminder{CycleID: c.ID, Upcoming: c == upcoming, PlanningStatus: st})
		case c.Delivery.State == domain.Tentative && !c.Delivery.ArrivedBy(now) && d.DeliveryDueCycle == nil: // a Delivery due links its list itself
			d.CycleToOrderID = c.ID
		}
	}
	// Last, so a visit is recorded only once everything else Today shows has loaded.
	if d.AssumedMovements, err = s.recordVisitAndAssumedMovements(ctx, assumedSince, now); err != nil {
		return DayView{}, err
	}
	return d, nil
}
