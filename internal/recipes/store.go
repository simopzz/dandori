package recipes

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/runs"
)

// CountRecipes is how many Recipes the signed-in User has, for the Profile's Food Terms.
// It has no WHERE on purpose: run in db.AsUser, row-level security leaves their rows.
func CountRecipes(ctx context.Context, q db.Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM recipe`).Scan(&n)
	return n, err
}

// RecipesUsing is the `first` by name of the signed-in User's Recipes that list the
// Ingredient `id`, or "" if none does, and how many `others` do, which ingredients is
// given by app since this feature depends on it.
func RecipesUsing(ctx context.Context, q db.Querier, id int64) (first string, others int, err error) {
	err = q.QueryRow(ctx, `
		SELECT r.name, count(*) OVER () - 1
		FROM recipe_ingredient ri JOIN recipe r ON r.id = ri.recipe_id
		WHERE ri.ingredient_id = $1
		ORDER BY r.normalised_name LIMIT 1`, id).Scan(&first, &others)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil
	}
	return first, others, err
}

// kindsIn is the kinds of `all` whose codes are in `codes`, in `all`'s order, each once.
func kindsIn[K ~string](all []K, codes []string) []K {
	var in []K
	for _, k := range all {
		if slices.Contains(codes, string(k)) {
			in = append(in, k)
		}
	}
	return in
}

// saveRecipe adds `rec` for the signed-in User under its normalised name, unless they
// have a Recipe of that name, and is its `id`; `added` says whether it did.
func saveRecipe(ctx context.Context, q db.Querier, rec domain.Recipe, normalised string) (id int64, added bool, err error) {
	err = q.QueryRow(ctx, `
		INSERT INTO recipe (name, normalised_name, portions, active_minutes, total_minutes, slot_kinds, appliances, steps)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id, normalised_name) DO NOTHING
		RETURNING id`,
		rec.Name, normalised, rec.PortionsAsWritten, rec.ActiveMinutes, rec.TotalMinutes, domain.Codes(rec.SlotKinds), domain.Codes(rec.Appliances), rec.Steps).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// updateRecipe sets the signed-in User's Recipe `id` to `rec` under its normalised name,
// or is ErrNoRecipe.
func updateRecipe(ctx context.Context, q db.Querier, id int64, rec domain.Recipe, normalised string) error {
	tag, err := q.Exec(ctx, `
		UPDATE recipe SET name = $2, normalised_name = $3, portions = $4, active_minutes = $5, total_minutes = $6,
			slot_kinds = $7, appliances = $8, steps = $9
		WHERE id = $1`,
		id, rec.Name, normalised, rec.PortionsAsWritten, rec.ActiveMinutes, rec.TotalMinutes, domain.Codes(rec.SlotKinds), domain.Codes(rec.Appliances), rec.Steps)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNoRecipe
	}
	return err
}

// deleteRecipeIngredients takes every Ingredient off the Recipe `id`.
func deleteRecipeIngredients(ctx context.Context, q db.Querier, id int64) error {
	_, err := q.Exec(ctx, `DELETE FROM recipe_ingredient WHERE recipe_id = $1`, id)
	return err
}

// deleteRecipe deletes the signed-in User's Recipe `id` and is its `name`,
// or ErrNoRecipe.
func deleteRecipe(ctx context.Context, q db.Querier, id int64) (name string, err error) {
	err = q.QueryRow(ctx, `DELETE FROM recipe WHERE id = $1 RETURNING name`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNoRecipe
	}
	return name, err
}

// saveRecipeIngredients lists `rec`'s Ingredients, every one saved, on the Recipe `id`.
func saveRecipeIngredients(ctx context.Context, q db.Querier, id int64, rec domain.Recipe) error {
	for i, ri := range rec.Ingredients {
		if _, err := q.Exec(ctx, `
			INSERT INTO recipe_ingredient (recipe_id, position, ingredient_id, quantity) VALUES ($1, $2, $3, $4)`,
			id, i, ri.Ingredient.ID, ri.Quantity.Number()); err != nil {
			return err
		}
	}
	return nil
}

// loadRecipeNamed is the `id` and `name` of the signed-in User's Recipe under the key
// `normalised`, other than the one `exceptID`, or 0 if there is none.
func loadRecipeNamed(ctx context.Context, q db.Querier, normalised string, exceptID int64) (id int64, name string, err error) {
	err = q.QueryRow(ctx, `SELECT id, name FROM recipe WHERE normalised_name = $1 AND id <> $2`, normalised, exceptID).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return id, name, err
}

// LoadLibrary is the signed-in User's Recipe Library, read in `q`: their Recipes by name
// with their Ingredients.
func LoadLibrary(ctx context.Context, q db.Querier) ([]domain.Recipe, error) {
	return loadRecipes(ctx, q, nil)
}

// loadRecipes is the signed-in User's Recipes by name with their Ingredients, or only the
// one with the id `onlyID`, if that isn't nil.
func loadRecipes(ctx context.Context, q db.Querier, onlyID *int64) ([]domain.Recipe, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, portions, active_minutes, total_minutes, slot_kinds, appliances, steps FROM recipe
		WHERE $1::bigint IS NULL OR id = $1
		ORDER BY normalised_name`, onlyID)
	if err != nil {
		return nil, err
	}
	recipes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Recipe, error) {
		var r domain.Recipe
		var kinds, appliances []string
		err := row.Scan(&r.ID, &r.Name, &r.PortionsAsWritten, &r.ActiveMinutes, &r.TotalMinutes, &kinds, &appliances, &r.Steps)
		r.SlotKinds, r.Appliances = kindsIn(domain.SlotKinds, kinds), kindsIn(domain.ApplianceKinds, appliances)
		return r, err
	})
	if err != nil || len(recipes) == 0 {
		return recipes, err
	}
	known, err := ingredients.LoadIngredients(ctx, q)
	if err != nil {
		return nil, err
	}
	byID := map[int64]domain.Ingredient{}
	for _, ing := range known {
		byID[ing.ID] = ing
	}
	at := map[int64]int{}
	for i, r := range recipes {
		at[r.ID] = i
	}
	rows, err = q.Query(ctx, `
		SELECT recipe_id, ingredient_id, quantity FROM recipe_ingredient
		WHERE $1::bigint IS NULL OR recipe_id = $1
		ORDER BY recipe_id, position`, onlyID)
	if err != nil {
		return nil, err
	}
	var recipeID, ingredientID int64
	var quantity float64
	_, err = pgx.ForEachRow(rows, []any{&recipeID, &ingredientID, &quantity}, func() error {
		if i, ok := at[recipeID]; ok {
			recipes[i].Ingredients = append(recipes[i].Ingredients, domain.RecipeIngredient{
				Ingredient: byID[ingredientID], Quantity: domain.QuantityOf(quantity),
			})
		}
		return nil
	})
	return recipes, err
}

// errRunEnded is a Recipe Draft its Run stores once it is no longer going, say cancelled.
var errRunEnded = errors.New("the Run has ended")

// storeRecipeDraft stores `doc` as the Recipe Draft of the Run `runID`, replacing any
// earlier one, while the Run is going: locking it, so a cancel lands before or after,
// never between.
func storeRecipeDraft(ctx context.Context, q db.Querier, runID int64, doc []byte) error {
	tag, err := q.Exec(ctx, `
		INSERT INTO recipe_draft (run_id, document)
		SELECT id, $2 FROM run WHERE id = $1 AND status = $3 FOR UPDATE
		ON CONFLICT (run_id) DO UPDATE SET document = excluded.document`, runID, doc, runs.Going)
	if err == nil && tag.RowsAffected() == 0 {
		return errRunEnded
	}
	return err
}

// loadRecipeDraftID is the `id` of the Recipe Draft the Run `runID` left,
// or ErrNoRecipeDraft.
func loadRecipeDraftID(ctx context.Context, q db.Querier, runID int64) (id int64, err error) {
	err = q.QueryRow(ctx, `SELECT id FROM recipe_draft WHERE run_id = $1`, runID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoRecipeDraft
	}
	return id, err
}

// loadRecipeDraft is the document of the Recipe Draft `id` and the text its Run read, or
// ErrNoRecipeDraft unless its Run has succeeded: while it goes the model may still change
// it, and a failed or cancelled Run's is never checked.
func loadRecipeDraft(ctx context.Context, q db.Querier, id int64) (doc []byte, pasted string, err error) {
	err = q.QueryRow(ctx, `
		SELECT d.document, r.asked FROM recipe_draft d JOIN run r ON r.id = d.run_id
		WHERE d.id = $1 AND r.status = $2`, id, runs.Succeeded).Scan(&doc, &pasted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNoRecipeDraft
	}
	return doc, pasted, err
}

// CountPastedRecipeDrafts is how many pasted Recipe Drafts the signed-in User has or may
// yet have, their Runs going or succeeded, for the Profile's Food Terms. Like
// CountRecipes, row-level security leaves their rows.
func CountPastedRecipeDrafts(ctx context.Context, q db.Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM recipe_draft d JOIN run r ON r.id = d.run_id
		WHERE r.status IN ($1, $2)`, runs.Going, runs.Succeeded).Scan(&n)
	return n, err
}

// CountParseRunsGoing is how many parse Runs the signed-in User has going, which hold
// their Language. Like CountRecipes, row-level security leaves their rows.
func CountParseRunsGoing(ctx context.Context, q db.Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM run WHERE kind = $1 AND status = $2`, parseKind, runs.Going).Scan(&n)
	return n, err
}

// loadPastedRecipeDrafts are the Recipe Drafts whose Runs have succeeded, newest first.
func loadPastedRecipeDrafts(ctx context.Context, q db.Querier) ([]PastedRecipeDraft, error) {
	rows, err := q.Query(ctx, `
		SELECT d.id, d.document->>'name', r.started_at FROM recipe_draft d JOIN run r ON r.id = d.run_id
		WHERE r.status = $1
		ORDER BY r.started_at DESC, d.id DESC`, runs.Succeeded)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (d PastedRecipeDraft, err error) {
		return d, row.Scan(&d.ID, &d.Name, &d.StartedAt)
	})
}

// deleteRecipeDraft deletes the Recipe Draft `id` and is its `name` and the Run that left
// it, `runID`, or ErrNoRecipeDraft unless its Run has succeeded, as loadRecipeDraft
// has it.
func deleteRecipeDraft(ctx context.Context, q db.Querier, id int64) (name string, runID int64, err error) {
	err = q.QueryRow(ctx, `
		DELETE FROM recipe_draft d USING run r
		WHERE d.id = $1 AND r.id = d.run_id AND r.status = $2
		RETURNING d.document->>'name', d.run_id`, id, runs.Succeeded).Scan(&name, &runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNoRecipeDraft
	}
	return name, runID, err
}

// saveRecipeDraftOutcome keeps what became of the Recipe Draft the Run `runID` left once
// the User added or discarded it, `outcome`, under `name`: added as the Recipe
// `recipeID`, 0 for one discarded.
func saveRecipeDraftOutcome(ctx context.Context, q db.Querier, runID int64, outcome RecipeDraftOutcome, name string, recipeID int64) error {
	_, err := q.Exec(ctx, `
		INSERT INTO recipe_draft_outcome (run_id, outcome, name, recipe_id) VALUES ($1, $2, $3, nullif($4, 0))`,
		runID, outcome, name, recipeID)
	return err
}

// loadRecipeDraftsOfRuns are the Recipe Drafts the Runs among `runIDs` left, by their
// Run's id: those of succeeded Runs still waiting, and those added or discarded since.
func loadRecipeDraftsOfRuns(ctx context.Context, q db.Querier, runIDs []int64) (map[int64]RunRecipeDraft, error) {
	rows, _ := q.Query(ctx, `
		SELECT d.run_id, $3, d.id, d.document->>'name', 0 FROM recipe_draft d JOIN run r ON r.id = d.run_id
		WHERE r.status = $1 AND d.run_id = ANY($2)
		UNION ALL
		SELECT o.run_id, o.outcome, 0, coalesce(rec.name, o.name), coalesce(rec.id, 0)
		FROM recipe_draft_outcome o LEFT JOIN recipe rec ON rec.id = o.recipe_id
		WHERE o.run_id = ANY($2)`, runs.Succeeded, runIDs, DraftWaiting)
	drafts := map[int64]RunRecipeDraft{}
	var runID int64
	var d RunRecipeDraft
	_, err := pgx.ForEachRow(rows, []any{&runID, &d.Outcome, &d.ID, &d.Name, &d.RecipeID}, func() error {
		drafts[runID] = d
		return nil
	})
	return drafts, err
}
