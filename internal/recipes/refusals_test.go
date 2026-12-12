package recipes_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/recipes"
)

// Every foreign key into recipe that refuses a delete has a refusal, by its name; one
// that sets null or cascades refuses nothing.
func TestEveryForeignKeyIntoRecipeHasARefusal(t *testing.T) {
	h := apptest.Start(t)
	var names []string
	h.Scan(t, &names, `
		SELECT coalesce(array_agg(conname::text ORDER BY conname), '{}') FROM pg_constraint
		WHERE contype = 'f' AND confrelid = 'recipe'::regclass AND confdeltype IN ('a', 'r')`)
	if len(names) == 0 {
		t.Fatal("no foreign key into recipe refuses a delete")
	}
	for _, name := range names {
		if recipes.Refusals[name] == nil {
			t.Errorf("the foreign key %s into recipe has no refusal in recipes' refusals", name)
		}
	}
}
