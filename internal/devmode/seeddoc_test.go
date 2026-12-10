package devmode_test

import (
	"os"
	"testing"

	"github.com/simopzz/dandori/internal/devmode"
)

// docs/agents/seed.md is what the states table generates: a change to the table, or to
// the story it tells, is run through mise run seed-doc.
func TestTheSeedDocIsUpToDate(t *testing.T) {
	got, err := os.ReadFile("../../docs/agents/seed.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != devmode.SeedDoc() {
		t.Error("docs/agents/seed.md is stale: run mise run seed-doc")
	}
}
