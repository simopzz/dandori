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

// ErrInRecipe is an Ingredient not deleted, or whose unit stays, because Recipes list it
// in quantities of its unit.
var ErrInRecipe = errors.New("recipes list the Ingredient")

// ErrHasMovements is an Ingredient not deleted because Movements refer to it: deleting it
// would take part of the Kitchen Ledger's history with it.
var ErrHasMovements = errors.New("movements refer to the Ingredient")

// ErrInPlan is an Ingredient not deleted, or whose unit stays, because a Plan or a Plan
// Proposal uses it.
var ErrInPlan = errors.New("a Plan or a Plan Proposal uses the Ingredient")

// ErrNoIngredient is an Ingredient the signed-in User hasn't got.
var ErrNoIngredient = errors.New("the User has no such Ingredient")

// Service is the signed-in User's Ingredients.
type Service struct{ pool *pgxpool.Pool }

// New creates the Service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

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
// meant the name typed. A unit changed once a Recipe lists the Ingredient is ErrInRecipe,
// once a Plan or a Plan Proposal uses it ErrInPlan, and once Movements refer to it a
// *UnitFixedError, all refused by the database at commit; one they haven't got
// is ErrNoIngredient.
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
		if ing.Staple && !current.Staple {
			if counted, err = ledger.CountToNothing(ctx, tx, now, id, current.Unit); err != nil {
				return err
			}
		}
		return updateIngredient(ctx, tx, id, ing, normalised)
	})
	if refusal := refusalOf(err); errors.Is(refusal, ErrHasMovements) {
		return nil, &UnitFixedError{Unit: wasUnit}
	} else if refusal != nil {
		return nil, refusal
	}
	if err != nil {
		return nil, err
	}
	return counted, nil
}

// Delete deletes the signed-in User's Ingredient `id`, and is its name. One a Recipe
// lists is ErrInRecipe, one a Plan or a Plan Proposal uses ErrInPlan and one Movements
// refer to ErrHasMovements, all refused by the database at commit; one they haven't got
// is ErrNoIngredient.
func (s *Service) Delete(ctx context.Context, id int64) (name string, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ing, ok, err := LoadIngredient(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoIngredient
		}
		name = ing.Name
		return deleteIngredient(ctx, tx, id)
	})
	if refusal := refusalOf(err); refusal != nil {
		return "", refusal
	}
	if err != nil {
		return "", err
	}
	return name, nil
}

// refusals are the refusals of an Ingredient's delete or change of unit, by the name of
// the foreign key into ingredient the commit violates, each named in its migration:
// 00050_movement_unit and 00051_ingredient_use_unit. A test holds that every foreign key
// that can refuse is here.
var refusals = map[string]error{
	"recipe_ingredient_ingredient_fkey": ErrInRecipe,
	"prep_session_ingredient_fkey":      ErrInPlan,
	"freezer_split_ingredient_fkey":     ErrInPlan,
	"grocery_line_ingredient_fkey":      ErrInPlan,
	"movement_ingredient_fkey":          ErrHasMovements,
}

// refusalOf is the refusal `err`, the commit's foreign-key violation, stands for, or nil
// if it stands for none.
func refusalOf(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation {
		return refusals[pgErr.ConstraintName]
	}
	return nil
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
