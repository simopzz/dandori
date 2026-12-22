package devmode

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/domain"
)

// ScriptPause makes a planning Run of the Script's take about 15 seconds: it takes three
// turns, or one more for each draft the Plan Verdict refuses.
const ScriptPause = 5 * time.Second

// Script answers every Run without a model. It plans a Cycle with no Plan from its Recipe
// Library, and repairs one that has a Plan, submitting its drafts through the planner's
// tools. It keeps nothing between turns: each reads the Run's whole conversation.
type Script struct {
	// Reader answers every Run but a planning one: recipes.DemoLLM.
	Reader agent.LLM
	// Pause is before each turn of a planning Run.
	Pause time.Duration

	story storyPlan
}

// storyPlan is what the dev story has the Script plan its own way.
type storyPlan struct {
	// summary replaces the Script's own, unless "".
	summary string
	// size is every Recipe's Portion size in a Plan from nothing, 1 when 0.
	size float64
	// breakfastsPreparedOn is the date whose dinner prepares the next two breakfasts too,
	// "" for none.
	breakfastsPreparedOn string
}

// maxPlanningTurns is how many requests a planning Run asks the Script at most.
const maxPlanningTurns = 4

var keptEveryHardRule = regexp.MustCompile(`^Draft (\d+) keeps every hard rule\.`)

func (s Script) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	if !slices.ContainsFunc(req.Tools, func(t agent.ToolSpec) bool { return t.Name == "check_plan" }) {
		if s.Reader == nil {
			return agent.Response{}, errors.New("the script has no reader of Recipes")
		}
		return s.Reader.Send(ctx, req)
	}
	step, err := s.planningStep(req)
	if err != nil {
		step = fakellm.Fail(err)
	}
	return fakellm.New(step.Wait(s.Pause)).Send(ctx, req)
}

// planningStep checks a draft, then another while the Plan Verdict refuses them, submits
// the first that keeps every hard rule and sums it up.
func (s Script) planningStep(req agent.Request) (fakellm.Step, error) {
	p, err := readPlanningPrompt(req)
	if err != nil {
		return fakellm.Step{}, err
	}
	say := scriptWords{p.language}
	drafts := s.drafts(p)
	checked := 0
	for _, m := range req.Messages {
		for _, b := range m.Content {
			if b.Type == agent.BlockToolUse && b.ToolName == "check_plan" {
				checked++
			}
		}
	}
	if checked > 0 {
		results := req.Messages[len(req.Messages)-1].Content
		result := results[len(results)-1]
		asked := req.Messages[len(req.Messages)-2].Content
		if asked[len(asked)-1].ToolName == "submit_plan" {
			if result.IsError {
				return fakellm.Step{}, &agent.Failure{Reason: agent.ScriptFoundNoPlan, Detail: result.Text}
			}
			return fakellm.Reply(cmp.Or(s.story.summary, drafts[checked-1].summary)), nil
		}
		if m := keptEveryHardRule.FindStringSubmatch(result.Text); m != nil {
			id, _ := strconv.Atoi(m[1])
			return fakellm.CallTools(say.submits(), fakellm.Call{Tool: "submit_plan", Input: map[string]any{"draft_id": id}}), nil
		}
	}
	if checked >= len(drafts) {
		return fakellm.Step{}, &agent.Failure{Reason: agent.ScriptFoundNoPlan}
	}
	d := drafts[checked]
	said := d.moves
	if checked > 0 {
		said = say.triesAgain() + "\n\n" + said
	}
	return fakellm.CallTools(said, fakellm.Call{Tool: "check_plan", Input: draftInput(d.plan)}).Thinks(d.reads), nil
}

// scriptDraft is a draft Plan, with what the Script says it read, does in it and sums it
// up as.
type scriptDraft struct {
	plan                  domain.Plan
	reads, moves, summary string
}

// drafts are those to check, in order, while each breaks a hard rule: at least one.
func (s Script) drafts(p *planningPrompt) []scriptDraft {
	if len(p.eats) == 0 && !p.stockFixed {
		return []scriptDraft{s.fromNothing(p)}
	}
	first, second := p.repair(cookFirst), p.repair(eatHeldFirst)
	if second.moves == first.moves {
		return []scriptDraft{first}
	}
	return []scriptDraft{first, second}
}

// draftInput is `plan` as check_plan takes it.
func draftInput(plan domain.Plan) map[string]any {
	sessions := []map[string]any{}
	for _, ps := range plan.PrepSessions {
		session := map[string]any{"on": ps.Slot.On.Format(time.DateOnly), "kind": ps.Slot.Kind}
		if ps.Recipe != nil {
			session["recipe_id"], session["size"] = ps.Recipe.ID, ps.Size
		} else {
			session["ingredient_id"], session["quantity"] = ps.Ingredient.ID, ps.Quantity.Number()
		}
		var portions []map[string]any
		for _, pp := range ps.Portions {
			portion := map[string]any{"location": pp.Location}
			if pp.Slot != nil {
				portion["eat_on"], portion["eat_kind"] = pp.Slot.On.Format(time.DateOnly), pp.Slot.Kind
			}
			portions = append(portions, portion)
		}
		session["portions"] = portions
		sessions = append(sessions, session)
	}
	slotted := []map[string]any{}
	for _, up := range plan.UnslottedPortions {
		slotted = append(slotted, map[string]any{"portion_id": up.PortionID, "on": up.Slot.On.Format(time.DateOnly), "kind": up.Slot.Kind})
	}
	return map[string]any{"prep_sessions": sessions, "unslotted_portions": slotted}
}

// fromNothing rotates the Recipe Library's Recipes through the Slots: breakfast and the
// snack prepare one Portion eaten then, and dinner a batch of two, the second eaten again
// at lunch three days later, clear of back to back as the planner is told to keep it
// (three, not two, so the story's Monday Meal Out empties Thursday's lunch, not
// Wednesday's, which is now), or kept in the freezer when that lunch isn't planned. The
// first dinner's second Portion is eaten at the next day's lunch instead, back to back,
// so each Plan shows that soft miss once. A lunch no dinner fills prepares its own, and a
// Slot no Recipe is for sets out an Ingredient usually in the fridge. A Slot it has
// nothing for stays empty, for the Plan Verdict to refuse.
func (s Script) fromNothing(p *planningPrompt) scriptDraft {
	size := cmp.Or(s.story.size, 1)
	turn := map[domain.SlotKind]int{}
	next := func(k, also domain.SlotKind) *domain.Recipe {
		var fit []*domain.Recipe
		for i, r := range p.recipes {
			if slices.Contains(r.SlotKinds, k) && slices.Contains(r.SlotKinds, also) && p.canCook(r) {
				fit = append(fit, &p.recipes[i])
			}
		}
		if len(fit) == 0 {
			return nil
		}
		r := fit[turn[k]%len(fit)]
		turn[k]++
		return r
	}
	var setOut *domain.Ingredient // the last, as it is
	for i, ing := range p.ingredients {
		if ing.UsualLocation == domain.Fridge && !p.excludes(ing.Name) {
			setOut = &p.ingredients[i]
		}
	}
	eaten := map[domain.Slot]bool{} // filled by an earlier Prep Session
	portion := func(s domain.Slot) domain.PlannedPortion {
		eaten[s] = true
		return domain.PlannedPortion{Location: domain.Fridge, Slot: &s}
	}
	var plan domain.Plan
	dinners := 0
	for _, slot := range p.slots {
		if eaten[slot] {
			continue
		}
		session := domain.PrepSession{Slot: slot, Size: size}
		if slot.Kind == domain.Dinner {
			session.Recipe = next(domain.Dinner, domain.Lunch)
		} else {
			session.Recipe = next(slot.Kind, slot.Kind)
		}
		if session.Recipe == nil {
			if setOut == nil || slot.Kind == domain.Dinner {
				continue
			}
			session.Ingredient, session.Quantity = setOut, domain.QuantityOf(150)
			if setOut.Unit == domain.Pieces {
				session.Quantity = domain.QuantityOf(1)
			}
		}
		session.Portions = []domain.PlannedPortion{portion(slot)}
		if slot.Kind == domain.Dinner {
			days := 3
			if dinners == 0 {
				days = 1
			}
			dinners++
			again := domain.Slot{On: slot.On.AddDate(0, 0, days), Kind: domain.Lunch}
			if slices.Contains(p.slots, again) {
				session.Portions = append(session.Portions, portion(again))
			} else {
				session.Portions = append(session.Portions, domain.PlannedPortion{Location: domain.Freezer})
			}
		}
		plan.PrepSessions = append(plan.PrepSessions, session)
		if slot.Kind != domain.Dinner || slot.On.Format(time.DateOnly) != s.story.breakfastsPreparedOn {
			continue
		}
		if r := next(domain.Breakfast, domain.Breakfast); r != nil {
			plan.PrepSessions = append(plan.PrepSessions, domain.PrepSession{Slot: slot, Size: size, Recipe: r, Portions: []domain.PlannedPortion{
				portion(domain.Slot{On: slot.On.AddDate(0, 0, 1), Kind: domain.Breakfast}),
				portion(domain.Slot{On: slot.On.AddDate(0, 0, 2), Kind: domain.Breakfast}),
			}})
		}
	}
	say := scriptWords{p.language}
	return scriptDraft{plan, say.readsLibrary(len(p.recipes), len(p.slots)), say.batches(), say.batches()}
}

func (p *planningPrompt) canCook(r domain.Recipe) bool {
	for _, k := range r.Appliances {
		if _, ok := p.owned[k]; !ok {
			return false
		}
	}
	return !p.excludesRecipe(r)
}
