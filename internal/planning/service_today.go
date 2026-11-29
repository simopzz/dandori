package planning

import (
	"context"
	"slices"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// Filled is a Slot as the Plan fills it, for Today.
type Filled struct {
	Slot domain.Slot
	// Name is the Portion filling the Slot's, "" when none does: no Plan holds the Slot.
	Name string
	// From is the Prep Session the Portion comes from, nil for one already in the
	// kitchen, and Location where it is kept: where the kitchen holds it, once it does.
	From     *domain.PrepSession
	Location domain.StorageLocation
	// Missing is whether the kitchen doesn't hold the Portion, prepared or kept, nor has
	// eaten it.
	Missing bool
	// Sessions are the Prep Sessions at the Slot.
	Sessions []Session
}

// Session is a Prep Session at a Slot Today shows, with where each of its Ingredients
// would be taken from, by Ingredient id (domain.Walked.TakesFrom): nil once its Slot's
// time has passed, as it took them.
type Session struct {
	domain.PrepSession
	TakesFrom map[int64][]domain.StorageLocation
}

// PlanAt is each of `slots` as the signed-in User's Plans fill them at `now`, in the same
// order, and the thaws of their kitchen on the evening of `now`'s day: those it recorded,
// or the Kitchen Forecast's walked through tonight. A User without a Cycle has none
// filled and no thaws.
func (s *Service) PlanAt(ctx context.Context, now time.Time, slots []domain.Slot) ([]Filled, []domain.Thaw, error) {
	out := make([]Filled, len(slots))
	for i, slot := range slots {
		out[i].Slot = slot
	}
	t, err := s.timeline(ctx, now)
	if err != nil || len(t.cycles) == 0 {
		return out, nil, err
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
	held, eaten := k.Ledger.PortionsAt(now), map[int64]bool{}
	for _, m := range t.movements {
		if m.Cause == domain.PortionEaten {
			for _, id := range m.Portions {
				eaten[id] = true
			}
		}
	}
	for i := range out {
		f := &out[i]
		fill(f, plan, k.Portions)
		for _, ps := range plan.PrepSessions {
			if !ps.At.Equal(f.Slot) {
				continue
			}
			session := Session{PrepSession: ps}
			if f.Slot.At(k.Times).After(now) {
				session.TakesFrom = w.TakesFrom(ps)
			}
			f.Sessions = append(f.Sessions, session)
		}
		id, ok := plan.Filling(f.Slot, k.MadeFrom)
		if !ok {
			continue // nothing fills it, or not prepared yet
		}
		at, isHeld := held[id]
		if isHeld {
			f.Location = at
		}
		f.Missing = !isHeld && !eaten[id]
	}
	return out, w.Thaws(today), nil
}

// fill gives `f` the name of the Portion `p` puts in its Slot, the Prep Session it comes
// from and where it is kept, `portions` naming one already in the kitchen.
func fill(f *Filled, p domain.Plan, portions []domain.Portion) {
	for _, slot := range p.PlannedSlots() {
		switch {
		case !slot.At.Equal(f.Slot):
		case slot.From != nil:
			f.Name, f.From, f.Location = slot.From.Name(), slot.From, slot.Planned.Location
			return
		case slot.Planned != nil: // another Cycle's Plan prepares it
			return
		default:
			if i := slices.IndexFunc(portions, func(p domain.Portion) bool { return p.ID == slot.Portion }); i >= 0 {
				f.Name = portions[i].Name
			}
			return
		}
	}
}
