package planning

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// The planning Run: checkTurn, saveProposal, decide and endPendingProposal (in the store)
// and cancelGoingRun are the only ways a Plan Proposal's status changes or a planning Run
// is cancelled.

// ErrBusy is planning while a planning Run is going or a Plan Proposal pending for any of
// the User's Cycles.
var ErrBusy = errors.New("another planning Run is going or a Plan Proposal is pending")

var (
	ErrPlanned = errors.New("the Cycle already has a Plan")
	ErrNoPlan  = errors.New("the Cycle has no Plan")
	// ErrNoNote isn't returned while a reported change awaits a Plan Proposal.
	ErrNoNote         = errors.New("asking for changes needs a Planning Note")
	ErrNothingLeft    = errors.New("no Slot of the Cycle is left to plan")
	ErrNotToPlanAgain = errors.New("the Cycle's last planning Run didn't fail, and its Plan needs no new Plan Proposal")
)

// planAsk is what a planning Run asks of its Cycle's Plan.
type planAsk int

const (
	// eitherWay plans whether or not the Cycle has a Plan: again after a rejection with a
	// Planning Note or a failure, or when its Plan needs a new Plan Proposal.
	eitherWay planAsk = iota
	firstPlan
	planChanges
)

// checkTurn locks planning, so two Runs can't both find it their turn. It is ErrPlanned
// for a first Plan of a Cycle with one, ErrNoPlan for changes to one with none, and
// ErrBusy while a Run is going or a Plan Proposal pending for any Cycle.
func checkTurn(ctx context.Context, tx pgx.Tx, cycleID, runID int64, wants planAsk) error {
	if err := lockPlanning(ctx, tx); err != nil {
		return err
	}
	planned, err := hasPlan(ctx, tx, cycleID)
	if err != nil {
		return err
	}
	switch {
	case wants == firstPlan && planned:
		return ErrPlanned
	case wants == planChanges && !planned:
		return ErrNoPlan
	}
	busy, err := planningBusy(ctx, tx, runID)
	if err != nil {
		return err
	}
	if busy {
		return ErrBusy
	}
	return nil
}

// endCause is stored with a Plan Proposal ended, or a planning Run cancelled, by
// something other than the User.
type endCause struct {
	ClosedBy *domain.Delivery `json:"closed_by,omitempty"`
	Dropped  bool             `json:"dropped,omitempty"`
	Reported *reportedChange  `json:"reported,omitempty"`
}

// reportedChange is a change to what Dandori takes to happen that the User reported,
// ending a Plan Proposal or a planning Run: a Deviation of Kind logged on Slot, or a
// discard of PortionName, or Removed; or, for no Kind, a Movement of Cause domain.Counted
// or domain.Moved recorded On a day: a Count of PortionName at Location, or a move of it
// to Location.
type reportedChange struct {
	Kind    domain.DeviationKind `json:"kind"`
	Slot    domain.Slot          `json:"slot"`
	Removed bool                 `json:"removed,omitempty"`
	// PortionName is the name of the Portions discarded, on no Slot, or of those of the
	// Prep Session logged not prepared, at Slot, or of those counted or moved.
	PortionName string                 `json:"portion_name,omitempty"`
	Cause       domain.Cause           `json:"cause,omitempty"`
	On          time.Time              `json:"on,omitzero"`
	Location    domain.StorageLocation `json:"location,omitempty"`
}

// cancelGoingRun's `stop` stops the Run: call it only once `tx` has committed. A Run
// cancelled stays cancelled.
func (s *Service) cancelGoingRun(ctx context.Context, tx pgx.Tx, cycleID int64, why endCause) (stop func(context.Context), err error) {
	doc, err := json.Marshal(why)
	if err != nil {
		return nil, err
	}
	runID, err := goingRunID(ctx, tx, cycleID)
	if err != nil || runID == 0 {
		return func(context.Context) {}, err
	}
	return s.runs.CancelIn(ctx, tx, runID, doc)
}

// StartPlanning plans from the Cycle's first Slot still to come, told what the kitchen
// holds `now`. It is ErrNoCycle unless the Cycle is upcoming or current, ErrPlanned for
// one with a Plan, ErrNothingLeft when all its Slots have passed, and ErrBusy while
// another planning Run is going or a Plan Proposal pending.
func (s *Service) StartPlanning(ctx context.Context, cycleID int64, now time.Time) (int64, error) {
	c, err := s.FindOpen(ctx, cycleID, now)
	if err != nil {
		return 0, err
	}
	return s.start(ctx, c, planningFrom(c), now, "", firstPlan, nil)
}

// planningFrom is never after `c`'s first Slot.
func planningFrom(c domain.Cycle) domain.Slot {
	return domain.Slot{On: c.Delivery.On, Kind: domain.Breakfast}
}

// start plans `c` from `from`, or from the first Slot still to come once that has passed,
// replacing its Plan from there on. `before` runs in the Run's transaction before
// checkTurn: an error from it starts nothing.
func (s *Service) start(ctx context.Context, c domain.Cycle, from domain.Slot, now time.Time, note string, wants planAsk, before func(tx pgx.Tx) error) (int64, error) {
	p, err := s.profile.Profile(ctx)
	if err != nil {
		return 0, err
	}
	var slots []domain.Slot
	for _, sl := range c.Slots(p.SlotTimes) {
		if !sl.Before(from) && sl.At(p.SlotTimes).After(now) {
			slots = append(slots, sl)
		}
	}
	if len(slots) == 0 {
		return 0, ErrNothingLeft
	}
	brief, err := s.profile.PlanningBrief(ctx)
	if err != nil {
		return 0, err
	}
	k, err := s.kitchenAt(ctx, c, slots[0], now)
	if err != nil {
		return 0, err
	}
	var notes []string
	var rejected domain.Plan
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if notes, err = loadNotes(ctx, tx, c.ID); err != nil {
			return err
		}
		rejected, err = loadRejectedPlan(ctx, tx, c.ID, k.resolver, p.Language, now.Location())
		return err
	})
	if err != nil {
		return 0, err
	}
	library, ingredients, portions, cyclePlan := k.library, k.ingredients, k.portions, k.cyclePlan
	earlier := k.approved.SlotNutrition(portions)
	if note != "" {
		notes = append([]string{note}, notes...)
	}
	pr := planningRun{
		cycle: c, from: slots[0], profile: p, cyclePlan: cyclePlan, deviations: k.deviations, lots: k.lots, stock: k.stock, earlier: earlier, now: s.clock.Now,
		library: library, ingredients: ingredients, checks: s.checks, zone: now.Location(),
		leave: func(ctx context.Context, plan domain.Plan, v domain.PlanVerdict, summary string, recipeDrafts []*recipes.ProposalRecipeDraft) {
			runID := runs.IDFrom(ctx)
			s.runs.LeaveOnSuccess(ctx, func(ctx context.Context, tx pgx.Tx) error {
				return saveProposal(ctx, tx, runID, slots[len(slots)-1], plan, p.Targets, v, summary, recipeDrafts)
			})
		},
	}
	told := k
	_, told.lots = cyclePlan.KeptAndFreed(slots[0], slots[len(slots)-1], k.lots)
	rejected.UnslottedPortions = k.unslottedPortionsNow(rejected.UnslottedPortions, told.lots)
	prompt := planPrompt(c, p, slots, brief, notes, now, told, rejected)
	asked, _, _ := strings.Cut(prompt, "\n")
	return s.runs.Start(ctx, planningKind, asked, pr.brief(p.Language, stablePrompt(p, library, ingredients), prompt), func(tx pgx.Tx, runID int64) error {
		// The planning lock first, as in Drop, so a reject and a drop never deadlock.
		if err := lockPlanning(ctx, tx); err != nil {
			return err
		}
		// A Plan Proposal approved since `c` was read changed what carries over, so the
		// kitchen the Run is told is the one before.
		if latest, err := findOpen(ctx, tx, c.ID, now); err != nil {
			return err
		} else if !latest.NeedsProposalSince.Equal(c.NeedsProposalSince) {
			return ErrBusy
		}
		// So did a Deviation logged, changed or removed since the kitchen was read.
		if latest, err := LoadDeviations(ctx, tx, now.Location()); err != nil {
			return err
		} else if !slices.EqualFunc(latest, k.deviations, func(a, b domain.Deviation) bool { return a.ID == b.ID }) {
			return ErrBusy
		}
		if before != nil {
			if err := before(tx); err != nil {
				return err
			}
		}
		if err := checkTurn(ctx, tx, c.ID, runID, wants); err != nil {
			return err
		}
		return saveCycleRun(ctx, tx, runID, c.ID, slots[0])
	})
}

// PlanAgain plans from the Cycle's first Slot when its Plan needs a new Plan Proposal, or
// else from where its last, failed, planning Run did. A Planning Note is kept on the
// Cycle and told to the Run; a blank one is none. Otherwise it is ErrNotToPlanAgain: the
// Kitchen Check, or asking for changes, plans then.
func (s *Service) PlanAgain(ctx context.Context, cycleID int64, note string, now time.Time) (int64, error) {
	note = strings.TrimSpace(note)
	c, err := s.FindOpen(ctx, cycleID, now)
	if err != nil {
		return 0, err
	}
	var last lastRun
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		last, err = loadLastRun(ctx, tx, cycleID, now.Location())
		return err
	})
	if err != nil {
		return 0, err
	}
	from := last.first
	switch {
	case c.NeedsProposal():
		from = planningFrom(c)
	case last.status != runs.Failed:
		return 0, ErrNotToPlanAgain
	}
	if note == "" {
		return s.start(ctx, c, from, now, "", eitherWay, nil)
	}
	return s.start(ctx, c, from, now, note, eitherWay, func(tx pgx.Tx) error {
		return saveNote(ctx, tx, cycleID, note, now, nil)
	})
}

// AskForChanges keeps the Plan as it is until the Run's Plan Proposal is approved. A
// blank `note` is ErrNoNote, unless a reported change awaits a Plan Proposal. It is
// ErrNoCycle unless the Cycle is upcoming or current, ErrNoPlan for one with no Plan, and
// ErrNothingLeft or ErrBusy as StartPlanning is.
func (s *Service) AskForChanges(ctx context.Context, cycleID int64, note string, now time.Time) (int64, error) {
	note = strings.TrimSpace(note)
	c, err := s.FindOpen(ctx, cycleID, now)
	if err != nil {
		return 0, err
	}
	if note == "" {
		if c.AwaitingChanges == 0 {
			return 0, ErrNoNote
		}
		return s.start(ctx, c, planningFrom(c), now, "", planChanges, nil)
	}
	return s.start(ctx, c, planningFrom(c), now, note, planChanges, func(tx pgx.Tx) error {
		return saveNote(ctx, tx, cycleID, note, now, nil)
	})
}

// CycleOfRun's `latest` is whether `runID` is its Cycle's latest planning Run, and
// `notes` are the Cycle's, newest first. It is ErrNoCycle once the Cycle has closed or
// been dropped.
func (s *Service) CycleOfRun(ctx context.Context, runID int64, now time.Time) (c domain.Cycle, latest bool, notes []string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		cycleID, err := cycleOfRun(ctx, tx, runID)
		if err != nil {
			return err
		}
		if c, err = findOpen(ctx, tx, cycleID, now); err != nil {
			return err
		}
		last, err := loadLastRun(ctx, tx, cycleID, now.Location())
		if err != nil {
			return err
		}
		latest = last.id == runID
		notes, err = loadNotes(ctx, tx, cycleID)
		return err
	})
	return c, latest, notes, err
}

type RunOutputs struct {
	RunID int64
	Cycle domain.Cycle
	// ProposalStatus is "" when the Run stored no Plan Proposal.
	ProposalStatus domain.PlanProposalStatus
	// replacedBy is nil when no reported change replaced the Plan Proposal.
	replacedBy *reportedChange
	// RecipeDrafts have their ID only while the Plan Proposal is pending: once it is
	// decided, they are gone.
	RecipeDrafts []PreparedRecipeDraft
}

type PreparedRecipeDraft struct {
	ID   int64
	Name string
}

// RunOutputsOf leaves out a Run whose Cycle was dropped.
func (s *Service) RunOutputsOf(ctx context.Context, runIDs []int64, zone *time.Location) (outputs []RunOutputs, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		cycles, err := loadCycles(ctx, tx, zone)
		if err != nil {
			return err
		}
		stored, err := loadRunOutputs(ctx, tx, runIDs)
		if err != nil {
			return err
		}
		for _, m := range stored {
			i := slices.IndexFunc(cycles, func(c domain.Cycle) bool { return c.ID == m.cycleID })
			if i < 0 {
				continue
			}
			rm := RunOutputs{RunID: m.runID, Cycle: cycles[i], ProposalStatus: m.proposalStatus}
			if m.endedBy != nil {
				rm.replacedBy = m.endedBy.Reported
			}
			for j, name := range m.draftNames {
				d := PreparedRecipeDraft{Name: name}
				if j < len(m.pendingDraftIDs) {
					d.ID = m.pendingDraftIDs[j]
				}
				rm.RecipeDrafts = append(rm.RecipeDrafts, d)
			}
			outputs = append(outputs, rm)
		}
		return nil
	})
	return outputs, err
}
