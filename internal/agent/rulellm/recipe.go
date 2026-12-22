package rulellm

import (
	"encoding/json"
	"strings"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/domain"
)

// submittedRecipe is submit_recipe's input, as internal/recipes takes it.
type submittedRecipe struct {
	Name          string                 `json:"name"`
	Portions      int                    `json:"portions"`
	ActiveMinutes int                    `json:"active_minutes"`
	TotalMinutes  int                    `json:"total_minutes"`
	SlotKinds     []domain.SlotKind      `json:"slot_kinds"`
	Appliances    []domain.ApplianceKind `json:"appliances"`
	Steps         []string               `json:"steps"`
	Ingredients   []submittedIngredient  `json:"ingredients"`
}

type submittedIngredient struct {
	Name     string         `json:"name"`
	Quantity float64        `json:"quantity"`
	Unit     domain.Unit    `json:"unit"`
	New      *newIngredient `json:"new,omitempty"`
}

// newIngredient's nil is unknown, never 0.
type newIngredient struct {
	Kcal          *float64               `json:"kcal"`
	Protein       *float64               `json:"protein_g"`
	Carbs         *float64               `json:"carbs_g"`
	Fat           *float64               `json:"fat_g"`
	Fibre         *float64               `json:"fibre_g"`
	Sugar         *float64               `json:"sugar_g"`
	Usual         domain.StorageLocation `json:"usual"`
	UseFromFrozen bool                   `json:"use_from_frozen"`
	Staple        bool                   `json:"staple"`
}

// readingUsage is what each turn reading a recipe claims to use, so the Trace
// shows tokens.
var readingUsage = agent.Usage{Input: 1200, Output: 300, CacheRead: 1000}

// readRecipe submits the paste form's example as what it is, and for any other paste one
// Recipe named after its first line, in the Language the system prompt names, each of its
// Ingredients the User knows in the unit they know it in, then ends its turn; a refusal
// ends it saying why.
func readRecipe(req agent.Request) (agent.Response, error) {
	last := req.Messages[len(req.Messages)-1].Content
	if len(req.Messages) > 1 {
		said := "Read it into a Recipe Draft, without asking a model."
		if result := last[len(last)-1]; result.IsError {
			said = "submit_recipe refused it:\n\n" + result.Text
		}
		return agent.Response{
			StopReason: agent.StopEndTurn,
			Content:    []agent.Block{{Type: agent.BlockText, Text: said}},
			Usage:      readingUsage,
		}, nil
	}

	l := domain.English
	if strings.Contains(req.System, " in Italian.") {
		l = domain.Italian
	}
	prompt := last[0].Text
	p := anyRecipe[l]
	name := pastedName(prompt)
	if example := exampleRecipe[l]; name == example.Name {
		p = example
	}
	p.Ingredients = append([]submittedIngredient(nil), p.Ingredients...)
	if name != "" {
		p.Name = name
	}
	known := knownUnits(l, prompt)
	for i, ing := range p.Ingredients {
		if unit, ok := known[domain.NormaliseIngredientName(l, ing.Name)]; ok {
			p.Ingredients[i].Unit, p.Ingredients[i].New = unit, nil
		}
	}
	input, err := json.Marshal(p)
	if err != nil {
		return agent.Response{}, err
	}
	return agent.Response{
		StopReason: agent.StopToolUse,
		Content: []agent.Block{
			{Type: agent.BlockText, Text: "Reading " + p.Name + "."},
			{Type: agent.BlockToolUse, ToolUseID: "rules", ToolName: "submit_recipe", Input: input},
		},
		Usage: readingUsage,
	}, nil
}

// pastedName cuts the first line to 80 characters.
func pastedName(prompt string) string {
	_, text, _ := strings.Cut(prompt, "<recipe>\n")
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return string([]rune(line)[:min(len([]rune(line)), 80)])
		}
	}
	return ""
}

// knownUnits reads the prompt's lines "- name (unit)", by normalised name.
func knownUnits(l domain.Language, prompt string) map[string]domain.Unit {
	units := map[string]domain.Unit{}
	for line := range strings.SplitSeq(prompt, "\n") {
		item, ok := strings.CutPrefix(line, "- ")
		if !ok {
			continue
		}
		open := strings.LastIndex(item, " (")
		if open < 0 || !strings.HasSuffix(item, ")") {
			continue
		}
		units[domain.NormaliseIngredientName(l, item[:open])] = domain.Unit(item[open+2 : len(item)-1])
	}
	return units
}

func value(v float64) *float64 { return &v }

// anyRecipe is what any other paste is read as in each Language, before it is named.
var anyRecipe = map[domain.Language]submittedRecipe{
	domain.English: {
		Name: "Pasta and chickpeas", Portions: 2, ActiveMinutes: 10, TotalMinutes: 25,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Soften the garlic in the oil.", "Add the chickpeas and water, then the pasta.", "Cook until the pasta is done."},
		Ingredients: []submittedIngredient{
			{Name: "dried pasta", Quantity: 160, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(355), Protein: value(12.5), Carbs: value(71), Fat: value(1.5), Fibre: value(3), Sugar: value(3.5), Usual: domain.Pantry}},
			{Name: "chickpeas", Quantity: 240, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(120), Protein: value(7), Carbs: value(16), Fat: value(2.5), Usual: domain.Pantry}},
			{Name: "olive oil", Quantity: 10, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
			{Name: "garlic", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(4), Protein: value(0.2), Carbs: value(1), Fat: value(0), Usual: domain.Pantry}},
		},
	},
	domain.Italian: {
		Name: "Pasta e ceci", Portions: 2, ActiveMinutes: 10, TotalMinutes: 25,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Fai appassire l'aglio nell'olio.", "Aggiungi i ceci e l'acqua, poi la pasta.", "Cuoci finché la pasta è pronta."},
		Ingredients: []submittedIngredient{
			{Name: "pasta secca", Quantity: 160, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(355), Protein: value(12.5), Carbs: value(71), Fat: value(1.5), Fibre: value(3), Sugar: value(3.5), Usual: domain.Pantry}},
			{Name: "ceci", Quantity: 240, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(120), Protein: value(7), Carbs: value(16), Fat: value(2.5), Usual: domain.Pantry}},
			{Name: "olio d'oliva", Quantity: 10, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
			{Name: "aglio", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(4), Protein: value(0.2), Carbs: value(1), Fat: value(0), Usual: domain.Pantry}},
		},
	},
}

// exampleRecipe is what the paste form's example, whose text internal/recipes holds, is
// read as in each Language: a paste opening with its name is taken for it.
var exampleRecipe = map[domain.Language]submittedRecipe{
	domain.English: {
		Name: "Shakshuka", Portions: 2, ActiveMinutes: 10, TotalMinutes: 30,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Soften the onion and pepper in the oil with the cumin.", "Add the passata and simmer 10 minutes.", "Crack in the eggs, cover and cook 5 minutes."},
		Ingredients: []submittedIngredient{
			{Name: "eggs", Quantity: 4, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(72), Protein: value(6), Carbs: value(0), Fat: value(5), Fibre: value(0), Sugar: value(0), Usual: domain.Fridge}},
			{Name: "passata", Quantity: 400, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(30), Protein: value(1), Carbs: value(5), Fat: value(0), Fibre: value(2), Sugar: value(4), Usual: domain.Pantry}},
			{Name: "onion", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(44), Protein: value(1), Carbs: value(10), Fat: value(0), Fibre: value(2), Sugar: value(5), Usual: domain.Pantry}},
			{Name: "red pepper", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(45), Protein: value(1.5), Carbs: value(9), Fat: value(0.5), Fibre: value(3), Sugar: value(6), Usual: domain.Fridge}},
			{Name: "olive oil", Quantity: 15, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
			{Name: "cumin", Quantity: 3, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(375), Protein: value(18), Carbs: value(44), Fat: value(22), Fibre: value(11), Sugar: value(2), Usual: domain.Pantry, Staple: true}},
		},
	},
	domain.Italian: {
		Name: "Uova al pomodoro", Portions: 2, ActiveMinutes: 10, TotalMinutes: 30,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Fai appassire la cipolla e il peperone nell'olio con il cumino.", "Aggiungi la passata e cuoci 10 minuti.", "Rompi dentro le uova, copri e cuoci 5 minuti."},
		Ingredients: []submittedIngredient{
			{Name: "uova", Quantity: 4, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(72), Protein: value(6), Carbs: value(0), Fat: value(5), Fibre: value(0), Sugar: value(0), Usual: domain.Fridge}},
			{Name: "passata di pomodoro", Quantity: 400, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(30), Protein: value(1), Carbs: value(5), Fat: value(0), Fibre: value(2), Sugar: value(4), Usual: domain.Pantry}},
			{Name: "cipolla", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(44), Protein: value(1), Carbs: value(10), Fat: value(0), Fibre: value(2), Sugar: value(5), Usual: domain.Pantry}},
			{Name: "peperone rosso", Quantity: 1, Unit: domain.Pieces, New: &newIngredient{
				Kcal: value(45), Protein: value(1.5), Carbs: value(9), Fat: value(0.5), Fibre: value(3), Sugar: value(6), Usual: domain.Fridge}},
			{Name: "olio d'oliva", Quantity: 15, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
			{Name: "cumino", Quantity: 3, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(375), Protein: value(18), Carbs: value(44), Fat: value(22), Fibre: value(11), Sugar: value(2), Usual: domain.Pantry, Staple: true}},
		},
	},
}
