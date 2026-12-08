package planning

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/recipes"
)

// Deciding on a Plan Proposal: the User approves or rejects it, through the ways
// service_run.go names.

var (
	// ErrNoProposal is deciding on a Plan Proposal the User has none pending of.
	ErrNoProposal = errors.New("no such pending Plan Proposal")
	// ErrStartsInThePast is approving a Plan Proposal whose first Slot to fill
	// has passed.
	ErrStartsInThePast = errors.New("the Plan Proposal's first Slot to fill has passed")
)

// Approve makes the signed-in User's pending Plan Proposal `proposalID` their Cycle's
// Plan at `now`, accepting its Recipe Drafts into their Recipe Library, unless a rule
// blocking approval refuses it: ErrStartsInThePast once its first Slot without a
// Deviation has passed, and a *recipes.UnfitRecipeDraftError for a Recipe Draft that no
// longer fits the Recipe Library. It is ErrNoProposal when it isn't pending. When it
// changes what carries over into the upcoming Cycle, that one's Plan then needs a new
// Plan Proposal.
func (s *Service) Approve(ctx context.Context, proposalID int64, now time.Time) error {
	p, err := s.profile.Profile(ctx)
	if err != nil {
		return err
	}
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		// No Cycle is opened or dropped, nor the kitchen brought up to now, between the
		// two timelines approve compares.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		cycleID, first, last, err := cycleOfPending(ctx, tx, proposalID, now.Location())
		if err != nil {
			return err
		}
		deviations, err := loadDeviations(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		for _, v := range domain.StartsInThePast(first, last, deviations, p.SlotTimes, now) {
			if v.Rule.BlocksApproval() {
				return ErrStartsInThePast
			}
		}
		stored, err := deleteRecipeDrafts(ctx, tx, proposalID) // their Prep Sessions' deferred key waits for prepareAccepted
		if err != nil {
			return err
		}
		allIngredients, err := ingredients.LoadIngredients(ctx, tx)
		if err != nil {
			return err
		}
		recipeDrafts, err := readRecipeDrafts(p.Language, allIngredients, stored)
		if err != nil {
			return err
		}
		accepted, err := recipes.AcceptProposalRecipeDrafts(ctx, tx, p.Language, recipeDrafts)
		if err != nil {
			return err
		}
		for draftID, recipeID := range accepted {
			if err := prepareAccepted(ctx, tx, draftID, recipeID); err != nil {
				return err
			}
		}
		return approve(ctx, tx, proposalID, cycleID, now)
	})
}

// approve approves, in `tx` at `now`, the pending Plan Proposal `proposalID` of the Cycle
// `cycleID`, whose Plan needs no new one then, nor any reported change awaits one, and
// marks the upcoming Cycle, when that is another, if what its Plan counts on carrying
// over changes.
func approve(ctx context.Context, tx pgx.Tx, proposalID, cycleID int64, now time.Time) error {
	if err := clearNeedsProposal(ctx, tx, proposalID); err != nil {
		return err
	}
	if err := clearAwaiting(ctx, tx, proposalID); err != nil {
		return err
	}
	_, upcoming, err := loadOpenCycles(ctx, tx, now)
	if err != nil {
		return err
	}
	if upcoming == nil || upcoming.ID == cycleID {
		return decide(ctx, tx, proposalID, domain.Approved, now)
	}
	before, err := loadTimeline(ctx, tx, now)
	if err != nil {
		return err
	}
	if err := decide(ctx, tx, proposalID, domain.Approved, now); err != nil {
		return err
	}
	after, err := loadTimeline(ctx, tx, now)
	if err != nil || !domain.CarryOverChanges(before.kitchen, after.kitchen, upcoming.ID) {
		return err
	}
	return markNeedsProposal(ctx, tx, upcoming.ID, now)
}

// Reject rejects the signed-in User's pending Plan Proposal `proposalID` at `now`. With a
// Planning Note it starts a planning Run of its Cycle, with no Kitchen Check, from its
// first Slot, or the first still to come once that has passed, and is the Run's id; the
// rejection, the `note` and the Run commit together. It is ErrNoProposal when it
// isn't pending.
func (s *Service) Reject(ctx context.Context, proposalID int64, note string, now time.Time) (runID int64, err error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return 0, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return decide(ctx, tx, proposalID, domain.Rejected, now) })
	}
	var cycleID int64
	var first domain.Slot
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		cycleID, first, _, err = cycleOfPending(ctx, tx, proposalID, now.Location())
		return err
	})
	if err != nil {
		return 0, err
	}
	c, err := s.FindOpen(ctx, cycleID, now)
	if err != nil {
		return 0, err
	}
	return s.start(ctx, c, first, now, note, eitherWay, func(tx pgx.Tx) error {
		if err := decide(ctx, tx, proposalID, domain.Rejected, now); err != nil {
			return err
		}
		return saveNote(ctx, tx, cycleID, note, now, &proposalID)
	})
}

// CycleOfProposal is the id of the Cycle the signed-in User's Plan Proposal `id`,
// whatever its status, plans, and ErrNoProposal when they have no such Plan Proposal.
func (s *Service) CycleOfProposal(ctx context.Context, id int64) (cycleID int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		cycleID, err = cycleOfProposal(ctx, tx, id)
		return err
	})
	return cycleID, err
}
