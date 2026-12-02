// Package today is Today, the page a User opens Dandori on: the day's Slot now or next by
// the Profile's times of day, the day's later ones, each with what fills it and when to
// start preparing it, a Delivery due that day, where a Delivery's lines go, what Dandori
// assumed since the User last looked, how up to date the kitchen is, and an offer to open
// a Cycle while there's none.
package today

import (
	"context"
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

// Day is what Today shows at a moment.
type Day struct {
	Slots domain.DaySlots
	Times domain.SlotTimesByDay
	// Filled are Slots.First, then each of Slots.Later, as the Plan fills them.
	Filled []planning.FilledSlot
	// Beat is when the scheduler last brought the kitchen up to now; Beaten is false
	// until it first has.
	Beat   time.Time
	Beaten bool
	// Reminders are the User's current and upcoming Cycles still to plan, in that order,
	// each as Today reminds them of it; a Cycle with a Plan, and nothing pending or
	// going, has none.
	Reminders []Reminder
	// OrderNext is the id of the upcoming Cycle while its Delivery waits to be ordered:
	// it is planned, with nothing pending or going, and its Delivery tentative and not
	// Due; 0 when none is.
	OrderNext int64
	// Offer is what Today offers about opening a Cycle.
	Offer Offer
	// PutAway is where a Delivery's lines go, while Today shows them, and nil otherwise.
	PutAway *PutAway
	// Thaws are what tonight takes out of the freezer, the evening before the next
	// day's Slots.
	Thaws []domain.Thaw
	// Due is the upcoming Cycle on its Delivery's day until the Delivery arrives, and
	// nil otherwise.
	Due *domain.Cycle
	// Assumed is what Dandori assumed since the User last looked.
	Assumed Assumed
}

// Assumed is what Dandori assumed since the User's visit to Today before, or since the
// start of the day if that is earlier, with what it touched by id.
type Assumed struct {
	Days         []domain.AssumedMovementsDay
	Ingredients  map[int64]domain.Ingredient
	PortionNames map[int64]string
}

// assumed records the signed-in User's visit to Today at `now`, and is what Dandori
// assumed since the visit before, and at least since the start of `now`'s day.
func (s *Service) assumed(ctx context.Context, now time.Time) (a Assumed, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		before, ok, err := visit(ctx, tx, now)
		if err != nil {
			return err
		}
		y, m, d := now.Date()
		since := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
		if ok && before.Before(since) {
			since = before
		}
		movements, err := ledger.LoadAssumed(ctx, tx, since, now)
		if err != nil {
			return err
		}
		if a.Days = domain.AssumedMovementsByDay(movements); len(a.Days) == 0 {
			return nil
		}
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

// PutAway is where a Delivery's lines go, and, once it has arrived, what the kitchen
// holds: a line's Stock Item holding nothing can't be moved.
type PutAway struct {
	planning.DeliveryPutAway
	Kitchen kitchen.Contents
}

// PutAwayAt is the PutAway Today shows at `now`, nil while it shows none.
func (s *Service) PutAwayAt(ctx context.Context, now time.Time) (*PutAway, error) {
	p, err := s.planning.DeliveryPutAwayAt(ctx, now)
	if err != nil || p == nil {
		return nil, err
	}
	shown := &PutAway{DeliveryPutAway: *p}
	if p.Arrived {
		shown.Kitchen, err = s.kitchen.Contents(ctx, now)
	}
	return shown, err
}

// Reminder is a Cycle Today reminds the User of planning: its id, whether it is the next
// Cycle, upcoming, or the current one, and how planning it stands.
type Reminder struct {
	CycleID  int64
	Next     bool
	Standing planning.PlanningStatus
}

// Offer is what Today offers about opening a Cycle.
type Offer int

const (
	// NoOffer is offering nothing: a Cycle is upcoming, or the current one ends later
	// than openNextDays from now.
	NoOffer Offer = iota
	// OpenFirst is offering to open a Cycle, while the User has none current or upcoming.
	OpenFirst
	// OpenNext is offering to open the next Cycle, from openNextDays before the current
	// one's end date.
	OpenNext
	// TargetsFirst is pointing to the Profile instead, while the Targets aren't set:
	// opening would be refused.
	TargetsFirst
)

// openNextDays is how many days before the current Cycle's end date Today says to open
// the next, so it is planned and ordered in time.
const openNextDays = 3

// offer is what Today offers at `now` about opening a Cycle, with the User's `current`
// and `upcoming` Cycles, each nil when they have none.
func offer(current, upcoming *domain.Cycle, now time.Time) Offer {
	switch {
	case upcoming != nil:
		return NoOffer
	case current == nil:
		return OpenFirst
	case !now.Before(current.Ends.AddDate(0, 0, -openNextDays)):
		return OpenNext
	}
	return NoOffer
}

// At is what Today shows the signed-in User at `now`, which it records as their visit.
func (s *Service) At(ctx context.Context, now time.Time) (Day, error) {
	times, err := s.profile.SlotTimes(ctx)
	if err != nil {
		return Day{}, err
	}
	beat, beaten, err := s.ledger.LastBeat(ctx)
	if err != nil {
		return Day{}, err
	}
	current, upcoming, err := s.planning.OpenCycles(ctx, now)
	if err != nil {
		return Day{}, err
	}
	d := Day{
		Slots: domain.DaySlotsAt(now, times), Times: times, Beat: beat, Beaten: beaten,
		Offer: offer(current, upcoming, now),
	}
	if upcoming != nil && !now.Before(upcoming.Delivery.On) && !upcoming.Delivery.ArrivedBy(now) {
		d.Due = upcoming
	}
	if d.Offer != NoOffer {
		targets, err := s.profile.Targets(ctx)
		if err != nil {
			return Day{}, err
		}
		if !targets.Saved() {
			d.Offer = TargetsFirst
		}
	}
	if d.PutAway, err = s.PutAwayAt(ctx, now); err != nil {
		return Day{}, err
	}
	if d.Filled, d.Thaws, err = s.planning.FilledSlotsAt(ctx, now, append([]domain.Slot{d.Slots.First}, d.Slots.Later...)); err != nil {
		return Day{}, err
	}
	for _, c := range []*domain.Cycle{current, upcoming} {
		if c == nil {
			continue
		}
		st, err := s.planning.PlanningStatusOf(ctx, c.ID)
		if err != nil {
			return Day{}, err
		}
		switch {
		case st != planning.Planned:
			d.Reminders = append(d.Reminders, Reminder{CycleID: c.ID, Next: c == upcoming, Standing: st})
		case c.Delivery.State == domain.Tentative && !c.Delivery.ArrivedBy(now) && d.Due == nil: // a Delivery due links its list itself
			d.OrderNext = c.ID
		}
	}
	// Last, so a visit is recorded only once everything else Today shows has loaded.
	if d.Assumed, err = s.assumed(ctx, now); err != nil {
		return Day{}, err
	}
	return d, nil
}
