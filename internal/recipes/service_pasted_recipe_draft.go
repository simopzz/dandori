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

// ErrNoRecipeDraft is a Recipe Draft the signed-in User hasn't got.
var ErrNoRecipeDraft = errors.New("the User has no such Recipe Draft")

// StartParse starts a parse Run reading `text`, pasted by the signed-in User speaking
// `l`, into a Recipe Draft, and is the Run's id.
func (s *Service) StartParse(ctx context.Context, l domain.Language, text string) (int64, error) {
	known, err := s.ingredients.List(ctx)
	if err != nil {
		return 0, err
	}
	return s.runs.Start(ctx, parseKind, text, s.parseBrief(l, text, known), nil)
}

// errRunEnded is a Recipe Draft its Run stores once it is no longer going, say cancelled.
var errRunEnded = errors.New("the Run has ended")

// saveRecipeDraft stores `p` as the Recipe Draft of the Run `runID`, replacing any
// earlier one, while the Run is going: locking it, so a cancel lands before or after,
// never between.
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

// RecipeDraftIDOf is the id of the Recipe Draft the signed-in User's parse Run `runID`
// left. It is ErrNoRecipeDraft if the Run left none.
func (s *Service) RecipeDraftIDOf(ctx context.Context, runID int64) (int64, error) {
	var id int64
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		id, err = loadRecipeDraftID(ctx, tx, runID)
		return err
	})
	return id, err
}

// FindRecipeDraft is the signed-in User's Recipe Draft `id`, for them speaking `l`, each
// Ingredient resolved by name to theirs, with the text its Run read, as `pastedText`. It
// is ErrNoRecipeDraft unless its Run has succeeded, and when there is no such
// Recipe Draft.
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

// PastedText is the text the Run of the signed-in User's Recipe Draft `id` read, to check
// the Recipe Draft against, or ErrNoRecipeDraft as FindRecipeDraft is.
func (s *Service) PastedText(ctx context.Context, id int64) (string, error) {
	var pasted string
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		_, pasted, err = loadRecipeDraft(ctx, tx, id)
		return err
	})
	return pasted, err
}

// PastedRecipeDraft is a pasted Recipe Draft awaiting the User's check: its name, and
// when its Run started.
type PastedRecipeDraft struct {
	ID        int64
	Name      string
	StartedAt time.Time
}

// PastedRecipeDrafts are the signed-in User's pasted Recipe Drafts whose Runs have
// succeeded, newest first.
func (s *Service) PastedRecipeDrafts(ctx context.Context) ([]PastedRecipeDraft, error) {
	var drafts []PastedRecipeDraft
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		drafts, err = loadPastedRecipeDrafts(ctx, tx)
		return err
	})
	return drafts, err
}

// AcceptRecipeDraft adds `rec`, which has no Problems and is what the User made of their
// Recipe Draft `id`, as Add does, and deletes the Recipe Draft, keeping on its Run that
// it was added as `rec`, all or nothing. A Recipe Draft they haven't got, or whose Run is
// going, is ErrNoRecipeDraft.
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

// DiscardRecipeDraft deletes the signed-in User's Recipe Draft `id`, keeping on its Run
// that it was discarded, and is its `name`, or ErrNoRecipeDraft.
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

// RecipeDraftOutcome is what became of a pasted Recipe Draft.
type RecipeDraftOutcome string

const (
	// DraftWaiting is a Recipe Draft waiting for the User to add or discard it.
	DraftWaiting RecipeDraftOutcome = "waiting"
	// DraftAdded is a Recipe Draft the User added to the Recipe Library.
	DraftAdded RecipeDraftOutcome = "added"
	// DraftDiscarded is a Recipe Draft the User discarded.
	DraftDiscarded RecipeDraftOutcome = "discarded"
)

// RunRecipeDraft is the Recipe Draft a parse Run left, and what became of it. Adding or
// discarding it deletes the Recipe Draft but keeps its outcome on the Run.
type RunRecipeDraft struct {
	// Outcome is DraftWaiting until the User adds or discards it.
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

// RecipeDraftsOfRuns are the Recipe Drafts the signed-in User's parse Runs `runIDs` left,
// by their Run's id: of those that succeeded, while each waits, and once it has been
// added or discarded.
func (s *Service) RecipeDraftsOfRuns(ctx context.Context, runIDs []int64) (drafts map[int64]RunRecipeDraft, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		drafts, err = loadRecipeDraftsOfRuns(ctx, tx, runIDs)
		return err
	})
	return drafts, err
}
