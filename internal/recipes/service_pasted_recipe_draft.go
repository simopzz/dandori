package recipes

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

var ErrNoRecipeDraft = errors.New("the User has no such Recipe Draft")

// ErrParseGoing is a parse Run started alone while another is going.
var ErrParseGoing = errors.New("another parse Run is going")

// StartParse is the Run's id. With `alone` it is ErrParseGoing while another of the
// User's parse Runs is going.
func (s *Service) StartParse(ctx context.Context, l domain.Language, text string, alone bool) (int64, error) {
	known, err := s.ingredients.List(ctx)
	if err != nil {
		return 0, err
	}
	return s.runs.Start(ctx, parseKind, text, s.parseBrief(l, text, known), func(tx pgx.Tx, _ int64) error {
		if !alone {
			return nil
		}
		if err := lockParsing(ctx, tx); err != nil {
			return err
		}
		// This Run is already recorded as going.
		if going, err := CountParseRunsGoing(ctx, tx); err != nil {
			return err
		} else if going > 1 {
			return ErrParseGoing
		}
		return nil
	})
}

// errRunEnded is a Recipe Draft its Run stores once it is no longer going, say cancelled.
var errRunEnded = errors.New("the Run has ended")

// saveRecipeDraft replaces any earlier one. It stores only while the Run is going,
// locking it, so a cancel lands before or after, never between; otherwise it
// is errRunEnded.
func (s *Service) saveRecipeDraft(ctx context.Context, runID int64, p unresolvedRecipe) error {
	doc, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		going, err := s.runs.LockRunIfGoingIn(ctx, tx, runID)
		if err != nil {
			return err
		}
		if !going {
			return errRunEnded
		}
		return storeRecipeDraft(ctx, tx, runID, doc)
	})
}

// RecipeDraftIDOf is ErrNoRecipeDraft if the Run left none.
func (s *Service) RecipeDraftIDOf(ctx context.Context, runID int64) (int64, error) {
	var id int64
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		id, err = loadRecipeDraftID(ctx, tx, runID)
		return err
	})
	return id, err
}

// FindRecipeDraft resolves each Ingredient by name to the User's. It is ErrNoRecipeDraft
// unless its Run has succeeded, and when there is no such Recipe Draft.
func (s *Service) FindRecipeDraft(ctx context.Context, l domain.Language, id int64) (rec domain.Recipe, pastedText string, err error) {
	var doc []byte
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		doc, pastedText, err = loadRecipeDraft(ctx, tx, id)
		return err
	})
	if err != nil {
		return domain.Recipe{}, "", err
	}
	var p unresolvedRecipe
	if err := json.Unmarshal(doc, &p); err != nil {
		return domain.Recipe{}, "", err
	}
	known, err := s.ingredients.List(ctx)
	if err != nil {
		return domain.Recipe{}, "", err
	}
	rec, _ = p.recipe(l, known)
	return rec, pastedText, nil
}

// PastedText is ErrNoRecipeDraft as FindRecipeDraft is.
func (s *Service) PastedText(ctx context.Context, id int64) (string, error) {
	var pasted string
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		_, pasted, err = loadRecipeDraft(ctx, tx, id)
		return err
	})
	return pasted, err
}

type PastedRecipeDraft struct {
	ID        int64
	Name      string
	StartedAt time.Time
}

// PastedRecipeDrafts are those whose Runs have succeeded, newest first.
func (s *Service) PastedRecipeDrafts(ctx context.Context) ([]PastedRecipeDraft, error) {
	var drafts []PastedRecipeDraft
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		drafts, err = loadPastedRecipeDrafts(ctx, tx)
		return err
	})
	return drafts, err
}

// AcceptRecipeDraft adds `rec`, which has no Problems, as Add does and deletes the Recipe
// Draft, keeping on its Run that it was added as `rec`, all or nothing. A Recipe Draft
// the User hasn't got, or whose Run is going, is ErrNoRecipeDraft.
func (s *Service) AcceptRecipeDraft(ctx context.Context, l domain.Language, id int64, rec domain.Recipe) (recipeID int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		_, runID, err := deleteRecipeDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if recipeID, err = addIn(ctx, tx, l, rec); err != nil {
			return err
		}
		return saveRecipeDraftOutcome(ctx, tx, runID, DraftAdded, rec.Name, recipeID)
	})
	return recipeID, err
}

// DiscardRecipeDraft keeps on the Run that it was discarded. It is ErrNoRecipeDraft
// for none.
func (s *Service) DiscardRecipeDraft(ctx context.Context, id int64) (name string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		var runID int64
		if name, runID, err = deleteRecipeDraft(ctx, tx, id); err != nil {
			return err
		}
		return saveRecipeDraftOutcome(ctx, tx, runID, DraftDiscarded, name, 0)
	})
	return name, err
}

type RecipeDraftOutcome string

const (
	DraftWaiting   RecipeDraftOutcome = "waiting"
	DraftAdded     RecipeDraftOutcome = "added"
	DraftDiscarded RecipeDraftOutcome = "discarded"
)

// Adding or discarding a Recipe Draft deletes it but keeps its outcome on the Run.
type RunRecipeDraft struct {
	Outcome RecipeDraftOutcome
	// ID is the Recipe Draft's while it is DraftWaiting, then 0.
	ID int64
	// Name is the Recipe Draft's while it waits. Once added, it is the Recipe's name now,
	// or the one it was added under once the Recipe is deleted; once discarded, the name
	// it had.
	Name string
	// RecipeID is the Recipe it was added as, or 0: while it waits, once discarded, and
	// once that Recipe is deleted.
	RecipeID int64
}

// RecipeDraftsOfRuns are by their Run's id, of those that succeeded: while each waits,
// and once it has been added or discarded.
func (s *Service) RecipeDraftsOfRuns(ctx context.Context, runIDs []int64) (drafts map[int64]RunRecipeDraft, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		drafts, err = loadRecipeDraftsOfRuns(ctx, tx, runIDs)
		return err
	})
	return drafts, err
}
