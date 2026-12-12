package planning

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
	"github.com/simopzz/dandori/internal/profile"
)

// BringUpToNow is the step that brings the signed-in User's kitchen up to `now`
// (ADR-0021): in one transaction, under the planning lock and then the kitchen lock, it
// records how far the kitchen has reached, takes every Delivery whose window has ended by
// `now` as arrived, and records what the Plan assumed happened since the kitchen was last
// brought up to now. A Cycle a Delivery closes has its pending Plan Proposal rejected and
// its planning Run cancelled, naming the Delivery, and each Delivery is put away at its
// arrival, its Grocery List, fixed then if it wasn't ordered, becoming Stock Items where
// the Plan's freezer splits say (domain.PutAway). Each Cycle's Plan, as far as it lasts,
// has its Prep Sessions use up stock and prepare their Portions, and the Portion filling
// each Slot eaten, at their Slots' times, interleaved with the arrivals: the Kitchen
// Forecast walked through `now` (domain.KitchenForecast.Through), so a Delivery never
// ordered brings its Grocery List as it stood when it arrived, whenever this runs. A
// Cycle with no Plan brings nothing. Run again for a moment it has reached, it changes
// nothing. Every request runs it, as the beat does.
func (s *Service) BringUpToNow(ctx context.Context, now time.Time) error {
	return s.upToNow(ctx, now, false)
}

// upToNow is BringUpToNow, which records the scheduler's beat at `now` too when `beat`.
func (s *Service) upToNow(ctx context.Context, now time.Time, beat bool) error {
	var stops []func(context.Context)
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		// Read before the kitchen records reaching `now`, so the timeline reaches back as
		// far as the kitchen had. Only this step moves it, under the planning lock.
		from, err := ledger.LoadBroughtUpTo(ctx, tx, now)
		if err != nil {
			return err
		}
		cycles, err := loadCycles(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		due := slices.ContainsFunc(cycles, func(c domain.Cycle) bool {
			return c.Delivery.State != domain.Arrived && c.Delivery.ArrivedBy(now) // not put away yet
		})
		// A User without a Cycle may have no Profile.
		passed := false
		if len(cycles) > 0 {
			times, err := profile.LoadSlotTimesChange(ctx, tx)
			if err != nil {
				return err
			}
			passed = domain.SlotPassesBetween(times, from, now)
		}
		var t timeline
		if due || passed {
			if t, err = loadTimeline(ctx, tx, now); err != nil {
				return err
			}
		}
		if _, err := ledger.SaveBroughtUpTo(ctx, tx, now, beat); err != nil {
			return err
		}
		if due || passed {
			err := ledger.Write(ctx, tx, t.units(), now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
				k := t.kitchen
				k.Ledger = l
				w := domain.Forecast(k).Through(now)
				for _, a := range w.Arrivals {
					if _, err := putAway(ctx, tx, a.CycleID, now, a.Lines); err != nil {
						return nil, err
					}
				}
				return w.Written, ledger.SavePreparedPortions(ctx, tx, w.Prepared, w.Written)
			})
			if err != nil {
				return err
			}
		}
		busy, err := busyCycles(ctx, tx)
		if err != nil || len(busy) == 0 {
			return err
		}
		for i, status := range domain.CycleStatuses(cycles, now) {
			c := cycles[i]
			if status != domain.Closed || !slices.Contains(busy, c.ID) {
				continue
			}
			next := cycles[i+1].Delivery // closed: the next Cycle's Delivery has arrived
			why := endCause{ClosedBy: &next}
			if _, err := endPendingProposal(ctx, tx, c.ID, domain.Rejected, why, now); err != nil {
				return err
			}
			stop, err := s.cancelGoingRun(ctx, tx, c.ID, why)
			if err != nil {
				return err
			}
			stops = append(stops, stop)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, stop := range stops {
		stop(ctx)
	}
	return nil
}

// Beat brings every User's kitchen up to `at`, the scheduler's beat, and records the beat
// for each. One User's failure is logged and doesn't stop the others.
func (s *Service) Beat(ctx context.Context, at time.Time, log *slog.Logger) {
	users, err := db.UserIDs(ctx, s.pool)
	if err != nil {
		log.ErrorContext(ctx, "kitchen beat: list the Users", "err", err)
		return
	}
	for _, id := range users {
		if err := s.upToNow(db.WithUser(ctx, id), at, true); err != nil {
			log.ErrorContext(ctx, "kitchen beat", "user", id, "err", err)
		}
	}
}
