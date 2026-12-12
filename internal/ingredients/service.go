// Package ingredients is the User's Ingredients: adding them by hand, listing, editing
// and deleting them, in the side sheet any page can open. Each food is one Ingredient,
// identified by its name as domain.NormaliseIngredientName reduces it in the Language of
// its User.
package ingredients

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ledger"
)

// NameTakenError is an Ingredient refused because the User has one of that food already,
// named Existing.
type NameTakenError struct{ Existing string }

func (e *NameTakenError) Error() string {
	return fmt.Sprintf("the User already has the Ingredient %q", e.Existing)
}

// CloseNameError is an Ingredient not added because its name is close to the name of one
// the User has, Closest, which they may have meant.
type CloseNameError struct{ Closest string }

func (e *CloseNameError) Error() string {
	return fmt.Sprintf("the User may have meant the Ingredient %q", e.Closest)
}

// UnitFixedError is an Ingredient's unit not changed because Movements of it are recorded
// in its unit, Unit, which they keep however it is counted afterwards.
type UnitFixedError struct{ Unit domain.Unit }

func (e *UnitFixedError) Error() string {
	return fmt.Sprintf("the Ingredient's Movements are recorded in %s", e.Unit)
}

// InRecipeError is an Ingredient not deleted, or its unit not changed, because Recipes
// list it in quantities of its unit: Recipe, the first of them by name, and Others more.
type InRecipeError struct {
	Recipe string
	Others int
}

func (e *InRecipeError) Error() string {
	return fmt.Sprintf("the Recipe %q and %d more list the Ingredient", e.Recipe, e.Others)
}

// ErrHasMovements is an Ingredient not deleted because Movements refer to it: deleting it
// would take part of the Kitchen Ledger's history with it.
var ErrHasMovements = errors.New("movements refer to the Ingredient")

// ErrInPlan is an Ingredient not deleted, or whose unit stays, because a Plan or a Plan
// Proposal uses it.
var ErrInPlan = errors.New("a Plan or a Plan Proposal uses the Ingredient")

// ErrNoIngredient is an Ingredient the signed-in User hasn't got.
var ErrNoIngredient = errors.New("the User has no such Ingredient")

// RecipesUsing is the first by name of the signed-in User's Recipes that list the
// Ingredient id, or "" if none does, and how many others do. The recipes feature, which
// depends on this one, reads it, and app wires it.
type RecipesUsing func(ctx context.Context, q db.Querier, id int64) (first string, others int, err error)

// CycleUses reports whether a Plan or a Plan Proposal of the signed-in User's uses the
// Ingredient `ingredientID`. The planning feature, which depends on this one, reads it,
// and app wires it.
type CycleUses func(ctx context.Context, q db.Querier, ingredientID int64) (bool, error)

// Service is the signed-in User's Ingredients.
type Service struct {
	pool         *pgxpool.Pool
	recipesUsing RecipesUsing
	cycleUses    CycleUses
}

// New creates the Service.
func New(pool *pgxpool.Pool, recipesUsing RecipesUsing, cycleUses CycleUses) *Service {
	return &Service{pool: pool, recipesUsing: recipesUsing, cycleUses: cycleUses}
}

// checkNotInPlan is ErrInPlan if a Plan or a Plan Proposal uses the Ingredient `id`.
func (s *Service) checkNotInPlan(ctx context.Context, q db.Querier, id int64) error {
	planned, err := s.cycleUses(ctx, q, id)
	if err == nil && planned {
		return ErrInPlan
	}
	return err
}

// checkNotInRecipe is an *InRecipeError if a Recipe lists the Ingredient `id`.
func (s *Service) checkNotInRecipe(ctx context.Context, q db.Querier, id int64) error {
	first, others, err := s.recipesUsing(ctx, q, id)
	if err != nil {
		return err
	}
	if first != "" {
		return &InRecipeError{Recipe: first, Others: others}
	}
	return nil
}

// Add adds `ing`, which has no Problems, for the signed-in User, whose Language is `l`,
// and is its `id`. One whose name normalises as another's is a *NameTakenError. One whose
// name is only close to another's is a *CloseNameError, unless `confirmed` says the User
// meant the name typed.
func (s *Service) Add(ctx context.Context, l domain.Language, ing domain.Ingredient, confirmed bool) (id int64, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		if !confirmed {
			known, err := LoadIngredients(ctx, tx)
			if err != nil {
				return err
			}
			if closest := closeTo(l, ing.Name, known); closest != "" {
				return &CloseNameError{Closest: closest}
			}
		}
		id, err = AddIn(ctx, tx, l, ing)
		return err
	})
	return id, err
}

// AddIn adds `ing`, which has no Problems, for the signed-in User, whose Language is `l`,
// in the caller's transaction, and is its id: for a feature creating Ingredients with
// what it saves. One whose name normalises as another's is a *NameTakenError.
func AddIn(ctx context.Context, q db.Querier, l domain.Language, ing domain.Ingredient) (int64, error) {
	normalised := domain.NormaliseIngredientName(l, ing.Name)
	id, added, err := saveIngredient(ctx, q, ing, normalised)
	if err != nil || added {
		return id, err
	}
	existing, err := loadNameOf(ctx, q, normalised)
	if err != nil {
		return 0, err
	}
	return 0, &NameTakenError{Existing: existing}
}

// Edit sets the signed-in User's Ingredient `id`, whose Language is `l`, to `ing`, which
// has no Problems, at `now`. Marking it a Staple counts its stock to nothing in the same
// transaction, and `counted` is the Movement of each Stock Item that held some; unmarking
// it starts it from nothing. A name that normalises as another's is a *NameTakenError. A
// new name only close to another's is a *CloseNameError, unless `confirmed` says the User
// meant the name typed. A unit changed once a Recipe lists the Ingredient is an
// *InRecipeError, once a Plan or a Plan Proposal uses it ErrInPlan, and otherwise, once
// Movements refer to it, which the database refuses at commit, a *UnitFixedError; one
// they haven't got is ErrNoIngredient.
func (s *Service) Edit(ctx context.Context, l domain.Language, now time.Time, id int64, ing domain.Ingredient, confirmed bool) (counted []domain.Movement, err error) {
	var wasUnit domain.Unit
	normalised := domain.NormaliseIngredientName(l, ing.Name)
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		current, ok, err := LoadIngredient(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoIngredient
		}
		taken, err := loadOtherNameOf(ctx, tx, id, normalised)
		if err != nil {
			return err
		}
		if taken != "" {
			return &NameTakenError{Existing: taken}
		}
		if !confirmed && domain.NormaliseIngredientName(l, current.Name) != normalised {
			known, err := LoadIngredients(ctx, tx)
			if err != nil {
				return err
			}
			others := slices.DeleteFunc(known, func(k domain.Ingredient) bool { return k.ID == id })
			if closest := closeTo(l, ing.Name, others); closest != "" {
				return &CloseNameError{Closest: closest}
			}
		}
		wasUnit = current.Unit
		if ing.Unit != current.Unit {
			if err := s.checkNotInRecipe(ctx, tx, id); err != nil {
				return err
			}
			if err := s.checkNotInPlan(ctx, tx, id); err != nil {
				return err
			}
		}
		if ing.Staple && !current.Staple {
			if counted, err = ledger.CountToNothing(ctx, tx, now, id, current.Unit); err != nil {
				return err
			}
		}
		return updateIngredient(ctx, tx, id, ing, normalised)
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == movementIngredientFkey {
		return nil, &UnitFixedError{Unit: wasUnit}
	}
	if err != nil {
		return nil, err
	}
	return counted, nil
}

// Delete deletes the signed-in User's Ingredient `id`, and is its name. One a Recipe
// lists is an *InRecipeError, one a Plan or a Plan Proposal uses ErrInPlan, which the
// database also holds to, and otherwise one that Movements refer to, which the database
// refuses at commit, ErrHasMovements; one they haven't got is ErrNoIngredient.
func (s *Service) Delete(ctx context.Context, id int64) (string, error) {
	name, err := s.delete(ctx, id)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation && deleteRefusals[pgErr.ConstraintName] == nil {
		name, err = s.delete(ctx, id) // a Recipe or a Plan came to refer to it meanwhile: now a check finds it
	}
	if refusal := deleteRefusal(err); refusal != nil {
		return "", refusal
	}
	return name, err
}

// movementIngredientFkey is the foreign key of a Movement into its Ingredient and unit,
// named in migration 00050_movement_unit.
const movementIngredientFkey = "movement_ingredient_fkey"

// deleteRefusals are the refusals of an Ingredient's delete, by the name of the foreign
// key the commit violates.
var deleteRefusals = map[string]error{movementIngredientFkey: ErrHasMovements}

// deleteRefusal is the refusal of a delete that `err`, the commit's foreign-key
// violation, stands for, or nil if it stands for none.
func deleteRefusal(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation {
		return deleteRefusals[pgErr.ConstraintName]
	}
	return nil
}

// delete is Delete without the retry: a row that refers to the Ingredient, or comes to
// while it runs, is the commit's foreign-key violation, returned as it is.
func (s *Service) delete(ctx context.Context, id int64) (name string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ing, ok, err := LoadIngredient(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoIngredient
		}
		if err := s.checkNotInRecipe(ctx, tx, id); err != nil {
			return err
		}
		if err := s.checkNotInPlan(ctx, tx, id); err != nil {
			return err
		}
		name = ing.Name
		return deleteIngredient(ctx, tx, id)
	})
	return name, err
}

// foreignKeyViolation is Postgres's code for a row deleted while another refers to it.
const foreignKeyViolation = "23503"

// Suggest is the name of the signed-in User's Ingredient that `name` is close to, which
// they may have meant, or "" if there is none.
func (s *Service) Suggest(ctx context.Context, l domain.Language, name string) (string, error) {
	known, err := s.List(ctx)
	if err != nil {
		return "", err
	}
	return closeTo(l, name, known), nil
}

// closeTo is the name of the one of `known` that `name` is close to without being the
// same food, or "" if there is none.
func closeTo(l domain.Language, name string, known []domain.Ingredient) string {
	closest, ok := domain.ClosestIngredientName(l, name, names(known))
	if !ok || domain.NormaliseIngredientName(l, closest) == domain.NormaliseIngredientName(l, name) {
		return ""
	}
	return closest
}

// List is the signed-in User's Ingredients by name.
func (s *Service) List(ctx context.Context) (ings []domain.Ingredient, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ings, err = LoadIngredients(ctx, tx)
		return err
	})
	return ings, err
}

// Find is the signed-in User's Ingredient `id`; `ok` is false if they have none.
func (s *Service) Find(ctx context.Context, id int64) (ing domain.Ingredient, ok bool, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ing, ok, err = LoadIngredient(ctx, tx, id)
		return err
	})
	return ing, ok, err
}

// Search is the signed-in User's Ingredients a search for `query` finds by spelling, the
// most alike first, so a typo still finds the Ingredient: every one, by name, for a blank
// `query`. Every feature that finds an Ingredient as the User types searches here.
func (s *Service) Search(ctx context.Context, query string) ([]domain.Ingredient, error) {
	ings, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	return search(query, ings), nil
}

// FindWithMovements is the signed-in User's Ingredient `id`, and whether some Movement
// refers to it, read together, for its sheet; `ok` is false if they have none.
func (s *Service) FindWithMovements(ctx context.Context, id int64) (ing domain.Ingredient, hasMovements, ok bool, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ing, ok, err = LoadIngredient(ctx, tx, id)
		if err != nil || !ok {
			return err
		}
		hasMovements, err = ledger.ReadHasMovements(ctx, tx, id)
		return err
	})
	return ing, hasMovements, ok, err
}

// search is the ones of `ings` a search for `query` finds by spelling, the most
// alike first.
func search(query string, ings []domain.Ingredient) []domain.Ingredient {
	var found []domain.Ingredient
	for _, i := range domain.SearchNames(query, names(ings)) {
		found = append(found, ings[i])
	}
	return found
}

// names are `ings`' names, in their order.
func names(ings []domain.Ingredient) []string {
	ns := make([]string, len(ings))
	for i, ing := range ings {
		ns[i] = ing.Name
	}
	return ns
}
