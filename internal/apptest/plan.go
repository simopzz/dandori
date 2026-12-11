package apptest

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
)

// Plan is a draft Plan as a test names it, for DraftsPlan or a scripted check_plan: its
// Recipes, Ingredients and Portions by name, its Slots as "2026-11-06 lunch", a day and a
// Slot kind.
type Plan struct {
	PrepSessions []PrepSession
	// Portions are the Portions without a Slot it puts in Slots.
	Portions      []PortionInSlot
	FreezerSplits []FreezerSplit
}

// PrepSession is a Prep Session at the Slot `At`: of the Recipe named `Recipe` at `Size`,
// or else of `Quantity` of the Ingredient named `Ingredient`, set out as it is.
type PrepSession struct {
	At         string
	Recipe     string
	Size       float64
	Ingredient string
	Quantity   float64
	Portions   []PlannedPortion
}

// PlannedPortion is a Portion a PrepSession yields: where it goes, and the Slot `Eat` it
// is eaten at, or none when "".
type PlannedPortion struct {
	Location, Eat string
}

// PortionInSlot puts a Portion without a Slot at the Slot `At`: the next one, of those
// the test hasn't put yet, that the planner is told as `Portion`, its name ("lasagne") or
// its name and Storage Location ("Rice bowl, fridge").
type PortionInSlot struct {
	Portion, At string
}

// FreezerSplit is `Quantity` of the Ingredient named `Ingredient` that the Delivery
// brings, put away in the freezer.
type FreezerSplit struct {
	Ingredient string
	Quantity   float64
}

// The lines of a planning Run's prompt naming what a draft Plan refers to by id. With the
// Plan Verdict's "keeps every hard rule" in DraftsPlan, they are the only test code that
// knows the planner's wording.
var (
	recipeLine     = regexp.MustCompile(`(?m)^- Recipe (-?\d+): (.+?), \d+ Portions? as written`)
	ingredientLine = regexp.MustCompile(`(?m)^- Ingredient (\d+): (.+?), in `)
	portionLine    = regexp.MustCompile(`(?m)^- Portion (-?\d+): (.+?), (pantry|fridge|freezer), each`)
)

// promptIDs are the ids a planning Run's prompt gives what it names.
type promptIDs struct {
	prompt      string
	recipes     map[string]int64
	ingredients map[string]int64
	portions    []promptPortion // in the prompt's order
}

type promptPortion struct {
	id          int64
	name, where string // "lasagne", "lasagne, freezer"
	taken       bool
}

// idsOf reads the ids from `prompt`.
func idsOf(prompt string) *promptIDs {
	p := &promptIDs{prompt: prompt, recipes: map[string]int64{}, ingredients: map[string]int64{}}
	for _, m := range recipeLine.FindAllStringSubmatch(prompt, -1) {
		p.recipes[m[2]] = atoi(m[1])
	}
	for _, m := range ingredientLine.FindAllStringSubmatch(prompt, -1) {
		p.ingredients[m[2]] = atoi(m[1])
	}
	for _, m := range portionLine.FindAllStringSubmatch(prompt, -1) {
		p.portions = append(p.portions, promptPortion{id: atoi(m[1]), name: m[2], where: m[2] + ", " + m[3]})
	}
	return p
}

func atoi(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// firstTurn is everything the first turn of the Run `req` belongs to tells the model: a
// planning Run's stable block, then its prompt.
func firstTurn(req agent.Request) string {
	var texts []string
	for _, b := range req.Messages[0].Content {
		texts = append(texts, b.Text)
	}
	return strings.Join(texts, "\n\n")
}

// Draft is `plan` as check_plan takes it, its names turned into the ids the prompt of
// `req` gives them. A name the prompt lacks fails `t`.
func (plan Plan) Draft(t testing.TB, req agent.Request) map[string]any {
	ids := idsOf(firstTurn(req))
	missing := func(what, name string) {
		t.Errorf("the planner isn't told of the %s %q:\n%s", what, name, ids.prompt) // not Fatalf: this runs in the Run's goroutine
	}
	sessions := []map[string]any{}
	for _, ps := range plan.PrepSessions {
		on, kind := slot(t, ps.At)
		session := map[string]any{"on": on, "kind": kind}
		if ps.Recipe != "" {
			id, ok := ids.recipes[ps.Recipe]
			if !ok {
				missing("Recipe", ps.Recipe)
			}
			session["recipe_id"], session["size"] = id, ps.Size
		} else {
			id, ok := ids.ingredients[ps.Ingredient]
			if !ok {
				missing("Ingredient", ps.Ingredient)
			}
			session["ingredient_id"], session["quantity"] = id, ps.Quantity
		}
		var portions []map[string]any
		for _, p := range ps.Portions {
			portion := map[string]any{"location": p.Location}
			if p.Eat != "" {
				portion["eat_on"], portion["eat_kind"] = slot(t, p.Eat)
			}
			portions = append(portions, portion)
		}
		session["portions"] = portions
		sessions = append(sessions, session)
	}
	var slotted []map[string]any
	for _, p := range plan.Portions {
		i := slices.IndexFunc(ids.portions, func(id promptPortion) bool {
			return !id.taken && (id.name == p.Portion || id.where == p.Portion)
		})
		if i < 0 {
			missing("Portion without a Slot", p.Portion)
			continue
		}
		ids.portions[i].taken = true
		on, kind := slot(t, p.At)
		slotted = append(slotted, map[string]any{"portion_id": ids.portions[i].id, "on": on, "kind": kind})
	}
	var splits []map[string]any
	for _, f := range plan.FreezerSplits {
		id, ok := ids.ingredients[f.Ingredient]
		if !ok {
			missing("Ingredient", f.Ingredient)
		}
		splits = append(splits, map[string]any{"ingredient_id": id, "quantity": f.Quantity})
	}
	d := map[string]any{"prep_sessions": sessions}
	for key, v := range map[string][]map[string]any{"unslotted_portions": slotted, "freezer_splits": splits} {
		if len(v) > 0 {
			d[key] = v
		}
	}
	return d
}

// slot is the day and Slot kind of `at`, "2026-11-06 lunch".
func slot(t testing.TB, at string) (on, kind string) {
	on, kind, ok := strings.Cut(at, " ")
	if !ok {
		t.Errorf("%q is no Slot: want a day and a Slot kind, as %q", at, "2026-11-06 lunch")
	}
	return on, kind
}

// lastToolResult is what the tools the model called last returned, as `req` tells it.
func lastToolResult(req agent.Request) string {
	var texts []string
	for _, b := range req.Messages[len(req.Messages)-1].Content {
		if b.Type == agent.BlockToolResult {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// String is `plan` as a timeline tells it.
func (plan Plan) String() string {
	var parts []string
	for _, ps := range plan.PrepSessions {
		parts = append(parts, fmt.Sprintf("%s %s%s × %d", ps.At, ps.Recipe, ps.Ingredient, len(ps.Portions)))
	}
	for _, p := range plan.Portions {
		parts = append(parts, p.At+" "+p.Portion)
	}
	for _, f := range plan.FreezerSplits {
		parts = append(parts, fmt.Sprintf("%g %s to the freezer", f.Quantity, f.Ingredient))
	}
	return strings.Join(parts, "; ")
}
