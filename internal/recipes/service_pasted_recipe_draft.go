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

// saveRecipeDraft stores `p` as the Recipe Draft of the Run `runID`, replacing any
// earlier one.
func (s *Service) saveRecipeDraft(ctx context.Context, runID int64, p unresolvedRecipe) error {
	doc, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return storeRecipeDraft(ctx, tx, runID, doc) })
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
		return saveCheckedRecipeDraft(ctx, tx, runID, rec.Name, recipeID)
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
		return saveCheckedRecipeDraft(ctx, tx, runID, name, 0)
	})
	return name, err
}

// RunRecipeDraft is the Recipe Draft a parse Run left: ID while it waits to be checked,
// with the name it has; once Checked, 0, named as it was added or discarded, Added or
// not, and RecipeID the Recipe it was added as, named as that is now, or 0 once deleted.
type RunRecipeDraft struct {
	ID       int64
	Name     string
	Checked  bool
	Added    bool
	RecipeID int64
}

// RecipeDraftsOfRuns are the Recipe Drafts the signed-in User's parse Runs `runIDs` left,
// by their Run's id: of those that succeeded, while each waits to be checked, and once it
// has been.
func (s *Service) RecipeDraftsOfRuns(ctx context.Context, runIDs []int64) (drafts map[int64]RunRecipeDraft, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		drafts, err = loadRecipeDraftsOfRuns(ctx, tx, runIDs)
		return err
	})
	return drafts, err
}
