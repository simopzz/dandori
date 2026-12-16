package planning

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// ErrNoPrepSession is a Prep Session the User has none of, of a Recipe, that a Plan or a
// pending Plan Proposal holds.
var ErrNoPrepSession = errors.New("no such Prep Session")

// PrepSessionView is a Prep Session as its Cycle's page lays it out: of the Plan, logged
// NotPrepared or not, or of the pending Plan Proposal, perhaps of a Recipe Draft.
type PrepSessionView struct {
	domain.PrepSession
	NotPrepared, CanLogNotPrepared bool
}

// PrepSession shows the Recipe as it is at `now`, not as it was when it was prepared.
func (s *Service) PrepSession(ctx context.Context, id int64, now time.Time) (v PrepSessionView, err error) {
	var c domain.Cycle
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		cycleID, err := cycleOfPrepSession(ctx, tx, id)
		if err != nil {
			return err
		}
		cycles, err := loadCycles(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		i := slices.IndexFunc(cycles, func(c domain.Cycle) bool { return c.ID == cycleID })
		if i < 0 {
			return ErrNoPrepSession
		}
		c = cycles[i]
		return nil
	})
	if err != nil {
		return v, err
	}
	p, err := s.PlanningOf(ctx, c, now)
	if err != nil {
		return v, err
	}
	var sessions []domain.PrepSession
	for _, view := range []*PlanProposalView{p.Plan, p.PendingProposal} {
		if view != nil {
			sessions = append(sessions, view.Plan.PrepSessions...)
		}
	}
	is := func(ps domain.PrepSession) bool { return ps.ID == id && ps.Recipe != nil }
	if i := slices.IndexFunc(sessions, is); i >= 0 {
		return PrepSessionView{PrepSession: sessions[i], CanLogNotPrepared: p.CanLogNotPrepared[id]}, nil
	}
	if i := slices.IndexFunc(p.NotPrepared, is); i >= 0 {
		return PrepSessionView{PrepSession: p.NotPrepared[i], NotPrepared: true}, nil
	}
	return v, ErrNoPrepSession
}
