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
	// the Slots Today shows or thaws anything tonight (planning.Today).
	HasPlan bool
	// LastBeat is when the scheduler last brought the kitchen up to now; EverBeaten is
	// false until it first has.
	LastBeat   time.Time
	EverBeaten bool
	// PlanningReminders and CycleToOrderID are planning's (planning.Today).
	PlanningReminders []planning.Reminder
	CycleToOrderID    int64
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
	return s.shownPutAway(ctx, *p, now)
}

// shownPutAway is `p` as Today shows it at `now`.
func (s *Service) shownPutAway(ctx context.Context, p planning.DeliveryPutAway, now time.Time) (shown *DeliveryPutAway, err error) {
	shown = &DeliveryPutAway{DeliveryPutAway: p}
	if p.Arrived {
		shown.Kitchen, err = s.kitchen.Contents(ctx, now)
	}
	return shown, err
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
	slots := domain.DaySlotsAt(now, times)
	passed := passedSlots(now, slots.First)
	p, err := s.planning.TodayAt(ctx, now, slices.Concat(passed, []domain.Slot{slots.First}, slots.Later))
	if err != nil {
		return DayView{}, err
	}
	d := DayView{
		Slots: slots, SlotTimes: times, LastBeat: beat, EverBeaten: beaten,
		PassedSlots: p.Filled[:len(passed)], FilledSlots: p.Filled[len(passed):], Thaws: p.Thaws, HasPlan: p.HasPlan,
		PlanningReminders: p.Reminders, CycleToOrderID: p.CycleToOrderID, DeliveryDueCycle: p.DeliveryDue,
		OpenCycleOffer: openCycleOffer(p.Current, p.Upcoming, now),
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
	if p.DeliveryPutAway != nil {
		if d.DeliveryPutAway, err = s.shownPutAway(ctx, *p.DeliveryPutAway, now); err != nil {
			return DayView{}, err
		}
	}
	// Last, so a visit is recorded only once everything else Today shows has loaded.
	if d.AssumedMovements, err = s.recordVisitAndAssumedMovements(ctx, assumedSince, now); err != nil {
		return DayView{}, err
	}
	return d, nil
}
