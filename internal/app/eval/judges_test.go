//go:build eval

package eval_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// defaultJudgeModel is OpenAI's flagship as its models page gave it in December 2026: a
// judge outside Claude's family, so no Claude planner is judged by its own.
const defaultJudgeModel = "gpt-6.3-astra"

// jevModel is pinned: Jev 1.16 is supported until December 2028.
const jevModel = "jev-1.16.0"

var evalHTTP = &http.Client{Timeout: 10 * time.Minute}

// The food groups Jev tags each Ingredient with, as its Choice's options: the scores of a
// Plan the planning eval reads only from these. The app has none.
var foodGroups = []struct{ name, criterion string }{
	{"vegetable", "Vegetables and leafy greens, fresh, frozen or canned: tomatoes, spinach, carrots, onions, courgettes, tomato passata"},
	{"fruit", "Fruit, fresh, frozen or dried: apples, bananas, berries, raisins, lemons"},
	{"legume", "Pulses: beans, chickpeas, lentils, peas, soy beans, tofu, hummus, pasta made from pulses"},
	{"fish", "Fish and seafood, fresh, frozen or canned: salmon, cod, tuna, prawns, anchovies"},
	{"red meat", "Unprocessed beef, veal, pork, lamb or game, fresh, frozen or minced"},
	{"processed meat", "Meat cured, smoked or salted, and sausages: ham, prosciutto, bacon, pancetta, salami, frankfurters"},
	{"poultry", "Unprocessed chicken, turkey or duck"},
	{"egg", "Eggs and egg whites"},
	{"dairy", "Milk, yogurt, cheese, ricotta, cream"},
	{"whole grain", "Grains with their bran: whole-wheat pasta or bread, brown rice, oats, barley, farro, quinoa"},
	{"refined grain", "Refined grains: white pasta, white rice, white bread, flour, couscous, crackers"},
	{"potato", "Potatoes and other starchy tubers, gnocchi"},
	{"nuts and seeds", "Nuts, seeds and their butters: almonds, walnuts, peanut butter, sesame, chia"},
	{"oil or fat", "Oils and fats: olive oil, butter, lard, margarine"},
	{"sweet", "Sugar, honey, jam, chocolate, biscuits, cakes, sweet spreads"},
	{"condiment or mixed", "Seasonings, and prepared mixes of several groups: salt, spices, vinegar, soy sauce, pesto, stock cube, ketchup, mayonnaise"},
}

type foodTag struct {
	Name        string  `json:"name"`
	Group       string  `json:"group"`
	Probability float64 `json:"probability"`
}

// tagFoodGroups asks Jev, in one request, one Choice per name among foodGroups, and takes
// its top option.
func tagFoodGroups(names []string) ([]foodTag, error) {
	if len(names) == 0 {
		return nil, nil
	}
	criteria := map[string]string{}
	for _, g := range foodGroups {
		criteria[g.name] = g.criterion
	}
	questions := map[string]any{}
	for i, n := range names {
		questions[fmt.Sprintf("ingredient_%d", i)] = map[string]any{
			"type":         "choice",
			"instructions": fmt.Sprintf("Which food group is the ingredient %q?", n),
			"criteria":     criteria,
		}
	}
	var res struct {
		Answers map[string]struct {
			Choice        string             `json:"choice"`
			Probabilities map[string]float64 `json:"probabilities"`
		} `json:"answers"`
	}
	// Long context: one question per Ingredient outgrows the default 64k tokens
	// a request.
	err := postJSON("https://api.typesafe.ai/v1/systemone", map[string]string{
		"Authorization":                     "Bearer " + os.Getenv("TYPESAFE_API_KEY"),
		"TypeSafe-Danger-Zone-Long-Context": "true",
	}, map[string]any{
		"model":     jevModel,
		"state":     "Ingredients a home cook buys at the supermarket, each named as it appears in their recipes, in English or Italian.",
		"questions": questions,
	}, &res)
	if err != nil {
		return nil, err
	}
	tags := make([]foodTag, len(names))
	for i, n := range names {
		a, ok := res.Answers[fmt.Sprintf("ingredient_%d", i)]
		if !ok {
			return nil, fmt.Errorf("no answer for %q", n)
		}
		tags[i] = foodTag{Name: n, Group: a.Choice, Probability: a.Probabilities[a.Choice]}
	}
	return tags, nil
}

// rubric is what the judge scores a Plan on, each from 1 to 5, the same for every Plan.
var rubric = []struct{ name, levels string }{
	{"everyday_ingredients", "5: every Ingredient is on the shelves of an ordinary supermarket. 3: one or two need a specialist shop or online order. 1: many do."},
	{"easy_breakfasts", "5: every breakfast takes under five minutes on the day, or was made ahead. 3: some breakfasts need real cooking in the morning. 1: most do."},
	{"appeal", "5: an ordinary adult would look forward to nearly every lunch and dinner, with variety across the days. 3: several are bland, odd or repeated too often. 1: most are."},
	{"plate_balance", "5: nearly every lunch and dinner pairs vegetables with a protein and a starch in sensible amounts. 3: about half do. 1: few do."},
}

// judgement is the judge's score and one-sentence reason on each of rubric.
type judgement map[string]struct {
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

func (j judgement) score(name string) int { return j[name].Score }

// judge asks OpenAI's `model` to score `r`'s Plan on rubric, never telling it what
// planned it.
func judge(model string, r *evalRun) (*judgement, string) {
	var instructions strings.Builder
	instructions.WriteString("You judge a home cook's meal plan for ten days. Score it on each criterion below from 1 to 5, using the levels as anchors, as an absolute score: judge this plan alone, not against others. Give one sentence of reason for each.\n\n")
	properties := map[string]any{}
	var required []string
	for _, c := range rubric {
		fmt.Fprintf(&instructions, "%s: %s\n", c.name, c.levels)
		properties[c.name] = map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"score", "reason"},
			"properties": map[string]any{
				"score":  map[string]any{"type": "integer", "enum": []int{1, 2, 3, 4, 5}},
				"reason": map[string]any{"type": "string"},
			},
		}
		required = append(required, c.name)
	}
	var res struct {
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Refusal string `json:"refusal"`
			} `json:"content"`
		} `json:"output"`
	}
	err := postJSON("https://api.openai.com/v1/responses", map[string]string{"Authorization": "Bearer " + os.Getenv("OPENAI_API_KEY")}, map[string]any{
		"model":        model,
		"instructions": instructions.String(),
		"input":        planText(r),
		"text": map[string]any{"format": map[string]any{
			"type": "json_schema", "name": "plan_scores", "strict": true,
			"schema": map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": properties},
		}},
	}, &res)
	if err != nil {
		return nil, err.Error()
	}
	for _, o := range res.Output {
		for _, c := range o.Content {
			switch c.Type {
			case "refusal":
				return nil, "the judge refused: " + c.Refusal
			case "output_text":
				var j judgement
				if err := json.Unmarshal([]byte(c.Text), &j); err != nil {
					return nil, fmt.Sprintf("the judge's answer %q: %v", c.Text, err)
				}
				return &j, ""
			}
		}
	}
	return nil, "the judge gave no text"
}

// planText is the Plan as the judge reads it: what is eaten at each Slot, then what each
// Prep Session makes, with what one Portion holds.
func planText(r *evalRun) string {
	type eating struct {
		on   string
		kind domain.SlotKind
		name string
	}
	var eaten []eating
	for _, s := range r.Sessions {
		for _, e := range s.Eaten {
			eaten = append(eaten, eating{e.On, e.Kind, s.Name})
		}
	}
	slices.SortStableFunc(eaten, func(a, b eating) int {
		if a.on != b.on {
			return strings.Compare(a.on, b.on)
		}
		return slices.Index(domain.SlotKinds, a.kind) - slices.Index(domain.SlotKinds, b.kind)
	})
	var b strings.Builder
	b.WriteString("What is eaten:\n")
	for _, e := range eaten {
		fmt.Fprintf(&b, "- %s %s: %s\n", e.on, e.kind, e.name)
	}
	b.WriteString("\nWhat is cooked or set out, and when (one Portion holds):\n")
	for _, s := range r.Sessions {
		var holds []string
		for _, i := range s.Ingredients {
			holds = append(holds, fmt.Sprintf("%.0f %s %s", i.Quantity, i.Unit, i.Name))
		}
		fmt.Fprintf(&b, "- %s %s: %s, %d Portions, %.0f active minutes; %s\n", s.On, s.Kind, s.Name, len(s.Eaten), s.ActiveMinutes, strings.Join(holds, ", "))
	}
	return b.String()
}

// postJSON fails on any answer but 200, with its body: a failed call is never an answer.
func postJSON(url string, headers map[string]string, body, into any) error {
	doc, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(doc))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := evalHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s: %s", url, res.Status, got)
	}
	return json.Unmarshal(got, into)
}
