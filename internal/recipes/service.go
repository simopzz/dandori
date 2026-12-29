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

var ErrNoRecipe = errors.New("the User has no such Recipe")

var ErrInPlan = errors.New("a Plan or a Plan Proposal prepares the Recipe")

type Service struct {
	pool        *pgxpool.Pool
	ingredients *ingredients.Service
	runs        *runs.Engine
}

func New(pool *pgxpool.Pool, ings *ingredients.Service, engine *runs.Engine) *Service {
	return &Service{pool: pool, ingredients: ings, runs: engine}
}

// Add adds `rec`, which has no Problems, with its new Ingredients, all or nothing. A name
// another of the User's Recipes has is a *NameTakenError. A new Ingredient the User has
// added since the form was read comes back as the *ingredients.NameTakenError it is.
func (s *Service) Add(ctx context.Context, l domain.Language, rec domain.Recipe) (id int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		id, err = addIn(ctx, tx, l, rec)
		return err
	})
	return id, err
}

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
	if err := saveIngredients(ctx, q, l, id, rec); err != nil {
		return 0, err
	}
	return id, nil
}

// Edit expects `rec` to have no Problems, and adds its new Ingredients, all or nothing.
// Only the Recipe changes: what is already recorded keeps its own name and values. A name
// another of the User's Recipes has is a *NameTakenError, a new Ingredient added since
// the form was read an *ingredients.NameTakenError, and one they haven't got
// is ErrNoRecipe.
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

// Delete frees the Recipe's Ingredients. It is ErrNoRecipe for none, and ErrInPlan, with
// its `name`, for one a Plan or a Plan Proposal prepares, which the database refuses
// at commit.
func (s *Service) Delete(ctx context.Context, id int64) (name string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		name, err = deleteRecipe(ctx, tx, id)
		return err
	})
	if refusal := db.RefusalOf(err, refusals); refusal != nil {
		return name, refusal
	}
	return name, err
}

// refusals are the refusals of a Recipe's delete, by the name of the foreign key into
// recipe the commit violates, each named in its migration. A test holds that every
// foreign key that can refuse is here.
var refusals = map[string]error{"prep_session_recipe_fkey": ErrInPlan}

// saveIngredients lists all of `rec`'s Ingredients on the Recipe, adding the new ones.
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

// LibrarySearch's Ingredient filters nothing when nil.
type LibrarySearch struct {
	Query      string
	Ingredient *domain.Ingredient
}

// Search finds by name, most alike first, or all of them by name for a blank Query.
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

// FindIngredient is nil if the User has none of that id, 0 included.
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

// Find is ErrNoRecipe for none.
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

// KnownIngredients are what the form resolves names to.
func (s *Service) KnownIngredients(ctx context.Context) ([]domain.Ingredient, error) {
	return s.ingredients.List(ctx)
}
