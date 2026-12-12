package ingredients_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/ingredients"
)

// Every foreign key into ingredient that refuses a delete, and with it a change of unit,
// has a refusal, by its name; one that sets null or cascades refuses nothing.
func TestEveryForeignKeyIntoIngredientHasARefusal(t *testing.T) {
	h := apptest.Start(t)
	var names []string
	h.Scan(t, &names, `
		SELECT coalesce(array_agg(conname::text ORDER BY conname), '{}') FROM pg_constraint
		WHERE contype = 'f' AND confrelid = 'ingredient'::regclass AND confdeltype IN ('a', 'r')`)
	if len(names) == 0 {
		t.Fatal("no foreign key into ingredient refuses a delete")
	}
	for _, name := range names {
		if ingredients.Refusals[name] == nil {
			t.Errorf("the foreign key %s into ingredient has no refusal in ingredients' refusals", name)
		}
	}
}
