package planning

import (
	"context"
	"time"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/ledger"
)

// LoadAssumedMovements reads what Dandori assumed from `since` to `now`, by day, with the
// Deviations standing and what it touched by id, these only when it assumed anything.
// Since is left zero, for the caller to set.
func LoadAssumedMovements(ctx context.Context, q db.Querier, since, now time.Time) (a AssumedMovements, err error) {
	movements, err := ledger.LoadAssumedMovements(ctx, q, since, now)
	if err != nil {
		return a, err
	}
	deviations, err := LoadDeviations(ctx, q, now.Location())
	if err != nil {
		return a, err
	}
	if a.Days = domain.AssumedMovementsByDay(movements, deviations); len(a.Days) == 0 {
		return a, nil
	}
	a.Deviations = deviations
	ings, err := ingredients.LoadIngredients(ctx, q)
	if err != nil {
		return a, err
	}
	portions, err := ledger.LoadPortions(ctx, q)
	if err != nil {
		return a, err
	}
	a.Ingredients, a.PortionNames = make(map[int64]domain.Ingredient, len(ings)), make(map[int64]string, len(portions))
	for _, ing := range ings {
		a.Ingredients[ing.ID] = ing
	}
	for _, p := range portions {
		a.PortionNames[p.ID] = p.Name
	}
	return a, nil
}
