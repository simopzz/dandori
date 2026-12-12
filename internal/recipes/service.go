// Package recipes is the Recipe Library: the Recipes a User writes by hand or pastes, the
// Recipe Drafts parse Runs read pasted text into, and the one form every Recipe is
// written with.
package recipes

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/runs"
)

// NameTakenError is a Recipe refused because the User has one of that name already, the
// Recipe `RecipeID`, named `RecipeName`.
type NameTakenError struct {
	RecipeID   int64
	RecipeName string
}

func (e *NameTakenError) Error() string {
	return fmt.Sprintf("the User already has the Recipe %q", e.RecipeName)
}

// ErrNoRecipe is a Recipe the signed-in User hasn't got.
var ErrNoRecipe = errors.New("the User has no such Recipe")

// ErrInPlan is deleting a Recipe a Plan or a Plan Proposal prepares.
var ErrInPlan = errors.New("a Plan or a Plan Proposal prepares the Recipe")

// Service is the signed-in User's Recipes.
type Service struct {
	pool        *pgxpool.Pool
	ingredients *ingredients.Service
	runs        *runs.Engine
}

// New creates the Service, its parse Runs going through `engine`.
func New(pool *pgxpool.Pool, ings *ingredients.Service, engine *runs.Engine) *Service {
	return &Service{pool: pool, ingredients: ings, runs: engine}
}

// Add adds `rec`, which has no Problems, for the signed-in User, whose Language is `l`,
// and its new Ingredients, all or nothing, and is its `id`. A name another of theirs has
// is a *NameTakenError. A new Ingredient the User has added since the form was read comes
// back as the *ingredients.NameTakenError it is.
func (s *Service) Add(ctx context.Context, l domain.Language, rec domain.Recipe) (id int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		id, err = addIn(ctx, tx, l, rec)
		return err
	})
	return id, err
}

// addIn is Add in the caller's transaction.
func addIn(ctx context.Context, q db.Querier, l domain.Language, rec domain.Recipe) (int64, error) {
	normalised := domain.NormaliseRecipeName(rec.Name)
	id, added, err := saveRecipe(ctx, q, rec, normalised)
	if err != nil {
		return 0, err
	}
	if !added {
		taken, existing, err := loadRecipeNamed(ctx, q, normalised, 0)
		if err != nil {
			return 0, err
		}
		return 0, &NameTakenError{RecipeID: taken, RecipeName: existing}
	}
	return id, saveIngredients(ctx, q, l, id, rec)
}

// Edit sets the signed-in User's Recipe `id`, whose Language is `l`, to `rec`, which has
// no Problems, adding its new Ingredients, all or nothing. Only the Recipe changes: what
// is already recorded keeps its own name and values. A name another of theirs has is a
// *NameTakenError, a new Ingredient added since the form was read an
// *ingredients.NameTakenError, and one they haven't got is ErrNoRecipe.
func (s *Service) Edit(ctx context.Context, l domain.Language, id int64, rec domain.Recipe) error {
	normalised := domain.NormaliseRecipeName(rec.Name)
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		taken, existing, err := loadRecipeNamed(ctx, tx, normalised, id)
		if err != nil {
			return err
		}
		if taken != 0 {
			return &NameTakenError{RecipeID: taken, RecipeName: existing}
		}
		if err := updateRecipe(ctx, tx, id, rec, normalised); err != nil {
			return err
		}
		if err := deleteRecipeIngredients(ctx, tx, id); err != nil {
			return err
		}
		return saveIngredients(ctx, tx, l, id, rec)
	})
}

// Delete deletes the signed-in User's Recipe `id` with its own rows, freeing its
// Ingredients, and is its `name`, or ErrNoRecipe. One a Plan or a Plan Proposal prepares,
// which the database refuses at commit, is ErrInPlan, with its `name`.
func (s *Service) Delete(ctx context.Context, id int64) (name string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		name, err = deleteRecipe(ctx, tx, id)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation && refusals[pgErr.ConstraintName] != nil {
		return name, refusals[pgErr.ConstraintName]
	}
	return name, err
}

// refusals are the refusals of a Recipe's delete, by the name of the foreign key into
// recipe the commit violates, each named in its migration:
// 00052_prep_session_recipe_fkey. A test holds that every foreign key that can refuse
// is here.
var refusals = map[string]error{"prep_session_recipe_fkey": ErrInPlan}

// foreignKeyViolation is Postgres's code for a row deleted while another refers to it.
const foreignKeyViolation = "23503"

// saveIngredients adds `rec`'s new Ingredients for a User speaking `l`, in the caller's
// transaction, and lists all of them on the Recipe `id`.
func saveIngredients(ctx context.Context, q db.Querier, l domain.Language, id int64, rec domain.Recipe) (err error) {
	for i, ri := range rec.Ingredients {
		if !ri.Ingredient.IsNew() {
			continue
		}
		if rec.Ingredients[i].Ingredient.ID, err = ingredients.AddIn(ctx, q, l, ri.Ingredient); err != nil {
			return err
		}
	}
	return saveRecipeIngredients(ctx, q, id, rec)
}

// LibrarySearch is what the Recipe Library is searched for: the Recipes whose names Query
// finds, among those listing Ingredient, unless it is nil.
type LibrarySearch struct {
	Query      string
	Ingredient *domain.Ingredient
}

// Search is the signed-in User's Recipes whose names a search for `search.Query` finds,
// most alike first, or all of them by name for a blank one, among those listing
// `search.Ingredient`, unless it is nil.
func (s *Service) Search(ctx context.Context, search LibrarySearch) ([]domain.Recipe, error) {
	var recipes []domain.Recipe
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		recipes, err = loadRecipes(ctx, tx, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	if ing := search.Ingredient; ing != nil {
		recipes = slices.DeleteFunc(recipes, func(r domain.Recipe) bool {
			return !slices.ContainsFunc(r.Ingredients, func(ri domain.RecipeIngredient) bool { return ri.Ingredient.ID == ing.ID })
		})
	}
	names := make([]string, len(recipes))
	for i, rec := range recipes {
		names[i] = rec.Name
	}
	found := []domain.Recipe{}
	for _, i := range domain.SearchNames(search.Query, names) {
		found = append(found, recipes[i])
	}
	return found, nil
}

// FindIngredient is the signed-in User's Ingredient `id`, or nil if they have none of
// that id, 0 included.
func (s *Service) FindIngredient(ctx context.Context, id int64) (*domain.Ingredient, error) {
	if id == 0 {
		return nil, nil
	}
	var (
		ing domain.Ingredient
		ok  bool
	)
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		ing, ok, err = ingredients.LoadIngredient(ctx, tx, id)
		return err
	})
	if err != nil || !ok {
		return nil, err
	}
	return &ing, nil
}

// Find is the signed-in User's Recipe `id`, or ErrNoRecipe.
func (s *Service) Find(ctx context.Context, id int64) (domain.Recipe, error) {
	var recipes []domain.Recipe
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		recipes, err = loadRecipes(ctx, tx, &id)
		return err
	})
	if err != nil {
		return domain.Recipe{}, err
	}
	if len(recipes) == 0 {
		return domain.Recipe{}, ErrNoRecipe
	}
	return recipes[0], nil
}

// KnownIngredients is the signed-in User's Ingredients, which the form resolves names to.
func (s *Service) KnownIngredients(ctx context.Context) ([]domain.Ingredient, error) {
	return s.ingredients.List(ctx)
}
