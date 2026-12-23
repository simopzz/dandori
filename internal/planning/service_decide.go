package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	ErrNoProposal = errors.New("no such pending Plan Proposal")
)

// BrokenRulesError's Violations are in domain.Judge's order.
type BrokenRulesError struct{ Violations []domain.Violation }

func (e *BrokenRulesError) Error() string {
	return fmt.Sprintf("the Plan Proposal breaks hard rules now: %v", e.Violations)
}

// Approve accepts the Plan Proposal's Recipe Drafts. It is a *BrokenRulesError when it
// breaks a hard rule on the kitchen as it is `now`, and a *recipes.UnfitRecipeDraftError
// for a Recipe Draft that no longer fits. Changing what carries over, it leaves the
// upcoming Plan needing a new Plan Proposal.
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
		if err := brokenRulesNow(ctx, tx, p, cycleID, first, last, now); err != nil {
			return err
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

func brokenRulesNow(ctx context.Context, tx pgx.Tx, p domain.Profile, cycleID int64, first, last domain.Slot, now time.Time) error {
	c, err := findOpen(ctx, tx, cycleID, now)
	if err != nil {
		return err
	}
	k, err := kitchenIn(ctx, tx, c, first, now)
	if err != nil {
		return err
	}
	pending, _, err := loadPendingProposal(ctx, tx, cycleID, k.resolver, p.Language, now.Location())
	if err != nil {
		return err
	}
	plan := pending.Plan
	_, free := k.cyclePlan.KeptAndFreed(first, last, k.lots)
	plan.UnslottedPortions = k.unslottedPortionsNow(plan.UnslottedPortions, free)
	v := domain.Judge(plan, c, first, p, k.cyclePlan, k.deviations, k.lots, k.stock, k.approved.SlotNutrition(k.portions), now)
	if len(v.Violations) > 0 {
		return &BrokenRulesError{Violations: v.Violations}
	}
	return nil
}

// unslottedPortionsNow names each Portion as the kitchen holds it now: one named by
// PlannedID, of another Cycle's Plan, may have been prepared since, and has its own id.
// The Cycle's own Plan frees its Portions, `free`, by PlannedID still.
func (k cycleKitchen) unslottedPortionsNow(unslotted []domain.UnslottedPortion, free []domain.PortionLot) []domain.UnslottedPortion {
	unslotted = slices.Clone(unslotted)
	for i, u := range unslotted {
		freed := slices.ContainsFunc(free, func(l domain.PortionLot) bool { return slices.Contains(l.IDs, u.PortionID) })
		if id, ok := k.portionIDByPlannedID[domain.PlannedID(u.PortionID)]; ok && u.PortionID < 0 && !freed {
			unslotted[i].PortionID = id
		}
	}
	return unslotted
}

// approve clears the Cycle's need for a new Plan Proposal and its reported changes
// awaiting one, and marks the upcoming Cycle, when that is another, if what its Plan
// counts on carrying over changes.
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

// With a Planning Note, Reject starts a planning Run of the Cycle, with no Kitchen Check,
// from its first Slot still to come: the rejection, the `note` and the Run
// commit together.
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

// CycleOfProposal finds a Plan Proposal whatever its status.
func (s *Service) CycleOfProposal(ctx context.Context, id int64) (cycleID int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		cycleID, err = cycleOfProposal(ctx, tx, id)
		return err
	})
	return cycleID, err
}
