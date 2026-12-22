package recipes_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/recipes"
)

// The example's text is here and what it is read as in rulellm: this holds them together.
func TestTheRuleBasedModelReadsThePasteExampleAsTheRecipeItTells(t *testing.T) {
	for l, system := range map[domain.Language]string{domain.English: "Write in English.", domain.Italian: "Write in Italian."} {
		text := recipes.PasteExamples[l]
		res, err := rulellm.LLM{}.Send(t.Context(), agent.Request{System: system, Messages: []agent.Message{
			{Content: []agent.Block{{Type: agent.BlockText, Text: "<recipe>\n" + text + "\n</recipe>"}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		var read struct {
			Name         string
			Portions     int
			TotalMinutes int `json:"total_minutes"`
			Steps        []string
			Ingredients  []struct {
				Name     string
				Quantity float64
			}
		}
		if err := json.Unmarshal(res.Content[len(res.Content)-1].Input, &read); err != nil {
			t.Fatal(err)
		}
		if len(read.Steps) == 0 || len(read.Ingredients) == 0 {
			t.Fatalf("the example in %s is read as no Recipe: %+v", l, read)
		}
		tells := append([]string{read.Name + "\n", fmt.Sprintf(" %d, %d min", read.Portions, read.TotalMinutes)}, read.Steps...)
		listed := strings.Split(strings.Split(text, "\n")[3], ", ")
		if len(listed) != len(read.Ingredients) {
			t.Fatalf("the example in %s lists %d Ingredients and is read as having %d", l, len(listed), len(read.Ingredients))
		}
		for i, ing := range read.Ingredients {
			spoons := strings.Contains(listed[i], "sp ") || strings.Contains(listed[i], "cucchiai") // read in g or ml
			if !strings.Contains(listed[i], ing.Name) || !spoons && !strings.HasPrefix(listed[i], fmt.Sprint(ing.Quantity)+" ") {
				t.Errorf("the example in %s lists %q, read as %v of %s", l, listed[i], ing.Quantity, ing.Name)
			}
		}
		for _, want := range tells {
			if !strings.Contains(text, want) {
				t.Errorf("the example in %s is read as having %q, which its text doesn't tell:\n%s", l, want, text)
			}
		}
	}
}
