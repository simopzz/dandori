package planning

import (
	"context"
	"slices"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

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
	// NotPrepared is whether it was logged not prepared, and Preparable whether it can
	// be: the kitchen records it prepared, no more than domain.DeviationDays ago.
	NotPrepared, Preparable bool
}

// OpensNotPrepared is whether `ps` opens its not-prepared sheet: it can be logged not
// prepared, or was.
func (ps TodayPrepSession) OpensNotPrepared() bool { return ps.NotPrepared || ps.Preparable }

// prepSessionsAt are the Prep Sessions of `t` at `slot` at `now`, as Today shows them:
// those of `plan`, `t`'s with its Deviations laid over, with where each would take its
// Ingredients from by `w` while still to come, then those logged not prepared, which the
// overlay took out.
func (t timeline) prepSessionsAt(slot domain.Slot, plan domain.Plan, w domain.Walk, now time.Time) []TodayPrepSession {
	k := t.kitchen
	preparable := func(ps domain.PrepSession) bool {
		_, _, prepared := k.Ledger.Prepared(ps.ID)
		return prepared && !ps.Slot.TooOldForDeviation(now)
	}
	var sessions []TodayPrepSession
	for _, ps := range plan.PrepSessions {
		if !ps.Slot.Equal(slot) {
			continue
		}
		session := TodayPrepSession{PrepSession: ps, Preparable: preparable(ps)}
		if slot.At(k.Times).After(now) {
			session.TakesFrom = w.TakesFrom(ps)
		}
		sessions = append(sessions, session)
	}
	for _, c := range k.Cycles {
		for _, ps := range c.Plan.PrepSessions {
			notPrepared := slices.ContainsFunc(k.Deviations, func(d domain.Deviation) bool {
				return d.Kind == domain.NotPrepared && d.PrepSessionID == ps.ID
			})
			if ps.Slot.Equal(slot) && notPrepared {
				sessions = append(sessions, TodayPrepSession{PrepSession: ps, NotPrepared: true, Preparable: preparable(ps)})
			}
		}
	}
	return sessions
}

// FilledSlotsAt is each of `slots` as the signed-in User's Plans fill them at `now`, in
// the same order, as `filled`, and the Thaws of their kitchen on the evening of `now`'s
// day, as `thaws`: those it recorded, or the Kitchen Forecast's walked through tonight. A
// User without a Cycle has none filled and no Thaws.
func (s *Service) FilledSlotsAt(ctx context.Context, now time.Time, slots []domain.Slot) (filled []FilledSlot, thaws []domain.Thaw, err error) {
	filled = make([]FilledSlot, len(slots))
	for i, slot := range slots {
		filled[i].Slot = slot
	}
	t, err := s.timeline(ctx, now)
	if err != nil || len(t.cycles) == 0 {
		return filled, nil, err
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
	return filled, w.Thaws(today), nil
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
