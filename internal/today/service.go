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
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/planning"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/recipes"
)

type Service struct {
	pool     *pgxpool.Pool
	profile  *profile.Service
	ledger   *ledger.Service
	planning *planning.Service
	kitchen  *kitchen.Service
}

func New(pool *pgxpool.Pool, profile *profile.Service, ledger *ledger.Service, planning *planning.Service, kitchen *kitchen.Service) *Service {
	return &Service{pool: pool, profile: profile, ledger: ledger, planning: planning, kitchen: kitchen}
}

type DayView struct {
	Plan planning.TodayDay
	// HasPlan is whether the current or upcoming Cycle has a Plan, or one fills any of
	// the Slots Today shows or thaws anything tonight (planning.Today).
	HasPlan bool
	// LastBeat is when the scheduler last brought the kitchen up to now; EverBeaten is
	// false until it first has.
	LastBeat   time.Time
	EverBeaten bool
	// PlanningReminders and CycleToOrder are planning's (planning.Today).
	PlanningReminders []planning.Reminder
	CycleToOrder      *domain.Cycle
	OpenCycleOffer    OpenCycleOffer
	// SetUpSteps are those still to do while the User has no Plan, nil once they have.
	SetUpSteps []SetUpStep
	// DeliveryPutAway is nil while Today shows none.
	DeliveryPutAway *kitchen.PutAway
	// DeliveryDueCycle is the upcoming Cycle on its Delivery's day until the Delivery
	// arrives, and nil otherwise.
	DeliveryDueCycle *domain.Cycle
	AssumedMovements planning.AssumedMovements
}

// visitAndAssumedMovements is what Dandori assumed since the `visit` before, or
// `assumedSince` if that is earlier and not zero, and at least since the start of `now`'s
// day. Only a `visit` is recorded, and only it reads the one before.
func (s *Service) visitAndAssumedMovements(ctx context.Context, assumedSince, now time.Time, visit bool) (a planning.AssumedMovements, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		var previousVisit time.Time
		var ok bool
		if visit {
			if previousVisit, ok, err = recordVisit(ctx, tx, now); err != nil {
				return err
			}
		}
		y, m, d := now.Date()
		since, kept := time.Date(y, m, d, 0, 0, 0, 0, now.Location()), time.Time{}
		if ok && previousVisit.Before(since) {
			since, kept = previousVisit, previousVisit
		}
		if !assumedSince.IsZero() && assumedSince.Before(since) {
			since, kept = assumedSince, assumedSince
		}
		a, err = planning.LoadAssumedMovements(ctx, tx, since, now)
		a.Since = kept
		return err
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

// DeliveryPutAwayAt is nil while Today shows none.
func (s *Service) DeliveryPutAwayAt(ctx context.Context, now time.Time) (*kitchen.PutAway, error) {
	p, err := s.planning.DeliveryPutAwayAt(ctx, now)
	if err != nil || p == nil {
		return nil, err
	}
	return s.shownPutAway(ctx, *p, now)
}

func (s *Service) shownPutAway(ctx context.Context, p planning.DeliveryPutAway, now time.Time) (shown *kitchen.PutAway, err error) {
	shown = &kitchen.PutAway{Lines: p.Lines, Arrived: p.Arrived}
	if p.Arrived {
		shown.Kitchen, err = s.kitchen.Contents(ctx, now)
	}
	return shown, err
}

// SetUpStep is something planning needs of the User.
type SetUpStep int

const (
	CountKitchen SetUpStep = iota
	AddRecipes
	SetTargets
)

func (s *Service) setUpSteps(ctx context.Context, now time.Time) (steps []SetUpStep, err error) {
	held, err := s.kitchen.Contents(ctx, now)
	if err != nil {
		return nil, err
	}
	if len(held.StockItems) == 0 && len(held.Portions) == 0 {
		steps = append(steps, CountKitchen)
	}
	var recipeCount int
	if err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		recipeCount, err = recipes.CountRecipes(ctx, tx)
		return err
	}); err != nil {
		return nil, err
	}
	if recipeCount == 0 {
		steps = append(steps, AddRecipes)
	}
	targets, err := s.profile.Targets(ctx)
	if err != nil {
		return nil, err
	}
	if !targets.Saved() {
		steps = append(steps, SetTargets)
	}
	return steps, nil
}

type OpenCycleOffer int

const (
	// NoOffer: a Cycle is upcoming, or the current one ends later than openUpcomingDays
	// from now.
	NoOffer OpenCycleOffer = iota
	// OpenFirst is while the User has none current or upcoming.
	OpenFirst
	// OpenUpcoming is from openUpcomingDays before the current one's end date.
	OpenUpcoming
	// TargetsFirst points to the Profile while the Targets aren't set: opening would
	// be refused.
	TargetsFirst
)

// openUpcomingDays are so the upcoming Cycle is planned and ordered in time.
const openUpcomingDays = 3

// openCycleOffer's `current` and `upcoming` are each nil when the User has none.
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

// DayViewAt lists what Dandori assumed from `assumedSince` on, if that is earlier and not
// zero. A `visit` records `now` as the User's: Today refreshing itself is none.
func (s *Service) DayViewAt(ctx context.Context, assumedSince, now time.Time, visit bool) (DayView, error) {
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
		Plan: planning.TodayDay{
			Slots: slots, SlotTimes: times,
			PassedSlots: p.Filled[:len(passed)], FilledSlots: p.Filled[len(passed):], Thaws: p.Thaws,
		},
		LastBeat: beat, EverBeaten: beaten, HasPlan: p.HasPlan,
		PlanningReminders: p.Reminders, CycleToOrder: p.CycleToOrder, DeliveryDueCycle: p.DeliveryDue,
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
	if !d.HasPlan {
		if d.SetUpSteps, err = s.setUpSteps(ctx, now); err != nil {
			return DayView{}, err
		}
	}
	if p.DeliveryPutAway != nil {
		if d.DeliveryPutAway, err = s.shownPutAway(ctx, *p.DeliveryPutAway, now); err != nil {
			return DayView{}, err
		}
	}
	// Last, so a `visit` is recorded only once everything else Today shows has loaded.
	if d.AssumedMovements, err = s.visitAndAssumedMovements(ctx, assumedSince, now, visit); err != nil {
		return DayView{}, err
	}
	return d, nil
}
