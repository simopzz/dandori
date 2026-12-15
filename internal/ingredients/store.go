package ingredients

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// CountIngredients has no WHERE on purpose: run in db.AsUser, row-level security leaves
// only their rows.
func CountIngredients(ctx context.Context, q db.Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM ingredient`).Scan(&n)
	return n, err
}

// saveIngredient adds nothing when the User has an Ingredient of that name: `added` says
// whether it did.
func saveIngredient(ctx context.Context, q db.Querier, ing domain.Ingredient, normalised string) (id int64, added bool, err error) {
	n := ing.Nutrition
	err = q.QueryRow(ctx, `
		INSERT INTO ingredient (name, normalised_name, unit, kcal, protein, carbs, fat, fibre, sugar, storage_location, use_from_frozen, staple)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (user_id, normalised_name) DO NOTHING
		RETURNING id`,
		ing.Name, normalised, string(ing.Unit), n.Kcal.Value, n.Protein.Value, n.Carbs.Value, n.Fat.Value,
		nullable(n.Fibre), nullable(n.Sugar), string(ing.UsualLocation), useFromFrozen(ing), ing.Staple).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

func loadNameOf(ctx context.Context, q db.Querier, normalised string) (string, error) {
	var name string
	err := q.QueryRow(ctx, `SELECT name FROM ingredient WHERE normalised_name = $1`, normalised).Scan(&name)
	return name, err
}

// ingredientColumns are the columns scanIngredient reads, in its order.
const ingredientColumns = `id, name, unit, kcal, protein, carbs, fat, fibre, sugar, storage_location, use_from_frozen, staple`

// LoadIngredients has no WHERE on purpose: run in db.AsUser, row-level security leaves
// only their rows.
func LoadIngredients(ctx context.Context, q db.Querier) ([]domain.Ingredient, error) {
	rows, err := q.Query(ctx, `SELECT `+ingredientColumns+` FROM ingredient ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Ingredient, error) { return scanIngredient(row) })
}

// LoadIngredient is the signed-in User's Ingredient `id`; `ok` is false if they have
// none: row-level security hides another User's.
func LoadIngredient(ctx context.Context, q db.Querier, id int64) (ing domain.Ingredient, ok bool, err error) {
	ing, err = scanIngredient(q.QueryRow(ctx, `SELECT `+ingredientColumns+` FROM ingredient WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Ingredient{}, false, nil
	}
	return ing, err == nil, err
}

func scanIngredient(row pgx.Row) (domain.Ingredient, error) {
	var (
		ing                       domain.Ingredient
		unit, usual               string
		useFromFrozen             *bool
		kcal, protein, carbs, fat float64
		fibre, sugar              *float64
	)
	err := row.Scan(&ing.ID, &ing.Name, &unit, &kcal, &protein, &carbs, &fat, &fibre, &sugar, &usual, &useFromFrozen, &ing.Staple)
	ing.Unit, ing.UsualLocation = domain.Unit(unit), domain.StorageLocation(usual)
	ing.UseFromFrozen = useFromFrozen != nil && *useFromFrozen
	ing.Nutrition = domain.Nutrition{
		Kcal: domain.Known(kcal), Protein: domain.Known(protein), Carbs: domain.Known(carbs), Fat: domain.Known(fat),
		Fibre: amount(fibre), Sugar: amount(sugar),
	}
	return ing, err
}

func nullable(a domain.Amount) *float64 {
	if !a.Known {
		return nil
	}
	return &a.Value
}

func amount(v *float64) domain.Amount {
	if v == nil {
		return domain.Unknown
	}
	return domain.Known(*v)
}

func updateIngredient(ctx context.Context, q db.Querier, id int64, ing domain.Ingredient, normalised string) error {
	n := ing.Nutrition
	_, err := q.Exec(ctx, `
		UPDATE ingredient SET name = $2, normalised_name = $3, unit = $4, kcal = $5, protein = $6, carbs = $7,
			fat = $8, fibre = $9, sugar = $10, storage_location = $11, use_from_frozen = $12, staple = $13
		WHERE id = $1`,
		id, ing.Name, normalised, string(ing.Unit), n.Kcal.Value, n.Protein.Value, n.Carbs.Value, n.Fat.Value,
		nullable(n.Fibre), nullable(n.Sugar), string(ing.UsualLocation), useFromFrozen(ing), ing.Staple)
	return err
}

// useFromFrozen is null unless the Ingredient is usually kept in the freezer.
func useFromFrozen(ing domain.Ingredient) *bool {
	if ing.UsualLocation != domain.Freezer {
		return nil
	}
	return &ing.UseFromFrozen
}

// loadOtherNameOf is "" if there is none.
func loadOtherNameOf(ctx context.Context, q db.Querier, id int64, normalised string) (string, error) {
	var name string
	err := q.QueryRow(ctx, `SELECT name FROM ingredient WHERE normalised_name = $1 AND id <> $2`, normalised, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func deleteIngredient(ctx context.Context, q db.Querier, id int64) error {
	_, err := q.Exec(ctx, `DELETE FROM ingredient WHERE id = $1`, id)
	return err
}
