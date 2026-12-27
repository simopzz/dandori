package rulellm

import (
	"cmp"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/domain"
)

// PlanningPause makes a planning Run take about 15 seconds: it takes three turns, or one
// more for each draft the Plan Verdict refuses.
const PlanningPause = 5 * time.Second

// StoryPlan is what the story has the rules plan its own way.
type StoryPlan struct {
	// Summary replaces the rules' own, unless "".
	Summary string
	// Size is every Recipe's Portion size in a Plan from nothing, 1 when 0.
	Size float64
	// BreakfastsPreparedOn is the date whose dinner prepares the next two breakfasts too,
	// "" for none.
	BreakfastsPreparedOn string
	// TwoLunchesPreparedOn is the date whose lunch prepares the lunch two days on too, ""
	// for none.
	TwoLunchesPreparedOn string
}

// MaxPlanningTurns is how many requests a planning Run makes at most.
const MaxPlanningTurns = 4

var keptEveryHardRule = regexp.MustCompile(`^Draft (\d+) keeps every hard rule\.`)

// planningStep checks a draft, then another while the Plan Verdict refuses them, submits
// the first that keeps every hard rule and sums it up.
func (m LLM) planningStep(req agent.Request) (fakellm.Step, error) {
	p, err := readPlanningPrompt(req)
	if err != nil {
		return fakellm.Step{}, err
	}
	if m.Story != (StoryPlan{}) { // its Plans stay as the story tells them
		p.rejectedEats, p.changesAsked = nil, false
	}
	say := planningWords{p.language}
	drafts := m.drafts(p)
	checked := 0
	for _, msg := range req.Messages {
		for _, b := range msg.Content {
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
			return fakellm.Reply(cmp.Or(m.Story.Summary, drafts[checked-1].summary)), nil
		}
		if kept := keptEveryHardRule.FindStringSubmatch(result.Text); kept != nil {
			id, _ := strconv.Atoi(kept[1])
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
	calls := []fakellm.Call{{Tool: "check_plan", Input: draftInput(d.plan)}}
	if d.newRecipe != nil { // refused, check_plan can't read the draft, and the next has none
		calls = slices.Insert(calls, 0, fakellm.Call{Tool: "draft_recipe", Input: d.newRecipe})
	}
	return fakellm.CallTools(said, calls...).Thinks(d.reads), nil
}

// planDraft is a draft Plan, with what the rules say they read, do in it and sum it
// up as.
type planDraft struct {
	plan                  domain.Plan
	reads, moves, summary string
	// newRecipe is nil unless `plan` prepares it, as newRecipeID.
	newRecipe *submittedRecipe
}

// maxDrafts keeps a Run within MaxPlanningTurns.
const maxDrafts = 2

// drafts are those to check, in order, while each breaks a hard rule. There are none when
// the Plan has to differ from another and can't.
func (m LLM) drafts(p *planningPrompt) []planDraft {
	if len(p.eats) == 0 && !p.stockFixed {
		if len(p.rejectedEats) == 0 {
			return []planDraft{m.libraryDraft(p, 0, nil)}
		}
		return m.differentLibraryDrafts(p)
	}
	if len(p.rejectedEats) > 0 || p.changesAsked {
		return p.differentRepairs()
	}
	first, _ := p.repair(cookFirst, planChange{})
	second, _ := p.repair(eatHeldFirst, planChange{})
	if reflect.DeepEqual(second.plan, first.plan) {
		return []planDraft{first}
	}
	return []planDraft{first, second}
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

// differentLibraryDrafts is a draft with the ready-made Recipe, if it can have it, then
// those without, each different from the Plan rejected.
func (m LLM) differentLibraryDrafts(p *planningPrompt) (drafts []planDraft) {
	add := func(newRecipe *readyMadeRecipe, upTo int) {
		for shift := 0; shift <= len(p.recipes) && len(drafts) < upTo; shift++ {
			if d := m.libraryDraft(p, shift, newRecipe); p.slotsChanged(d.plan, p.rejectedEats) > 0 {
				drafts = append(drafts, d)
			}
		}
	}
	if newRecipe := p.readyMadeRecipe(); newRecipe != nil {
		add(newRecipe, 1)
	}
	add(nil, maxDrafts)
	return drafts
}

// libraryDraft is a Plan made afresh: it takes the library's Recipes in turn, starting
// `shift` later, and prepares `newRecipe`, unless nil, at the dinner `shift` after the
// first. A Slot nothing fits stays empty.
func (m LLM) libraryDraft(p *planningPrompt, shift int, newRecipe *readyMadeRecipe) planDraft {
	size := cmp.Or(m.Story.Size, 1)
	turn, dinnersToFill := map[domain.SlotKind]int{}, 0
	for _, k := range domain.SlotKinds {
		turn[k] = shift
	}
	for _, s := range p.slots {
		if s.Kind == domain.Dinner {
			dinnersToFill++
		}
	}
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
	var firstLunch, secondLunch domain.Slot // both prepared at the first
	for _, s := range p.slots {
		later := domain.Slot{On: s.On.AddDate(0, 0, 2), Kind: domain.Lunch}
		if s.Kind == domain.Lunch && s.On.Format(time.DateOnly) == m.Story.TwoLunchesPreparedOn && slices.Contains(p.slots, later) {
			firstLunch, secondLunch = s, later
		}
	}
	var plan domain.Plan
	dinners := 0
	for _, slot := range p.slots {
		if eaten[slot] {
			continue
		}
		session := domain.PrepSession{Slot: slot, Size: size}
		switch {
		case slot.Kind != domain.Dinner:
			session.Recipe = next(slot.Kind, slot.Kind)
		case newRecipe != nil && dinners == shift%dinnersToFill:
			session.Recipe = &newRecipe.recipe
		default:
			session.Recipe = next(domain.Dinner, domain.Lunch)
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
		if slot == firstLunch {
			session.Portions = append(session.Portions, portion(secondLunch))
		}
		if slot.Kind == domain.Dinner {
			// A lunch three days on, so the story's Monday Meal Out empties Thursday's;
			// the first is the next day's, for a back-to-back soft miss.
			days := 3
			if dinners == 0 {
				days = 1
			}
			dinners++
			again := domain.Slot{On: slot.On.AddDate(0, 0, days), Kind: domain.Lunch}
			if slices.Contains(p.slots, again) && again != secondLunch {
				session.Portions = append(session.Portions, portion(again))
			} else {
				session.Portions = append(session.Portions, domain.PlannedPortion{Location: domain.Freezer})
			}
		}
		plan.PrepSessions = append(plan.PrepSessions, session)
		if slot.Kind != domain.Dinner || slot.On.Format(time.DateOnly) != m.Story.BreakfastsPreparedOn {
			continue
		}
		if r := next(domain.Breakfast, domain.Breakfast); r != nil {
			plan.PrepSessions = append(plan.PrepSessions, domain.PrepSession{Slot: slot, Size: size, Recipe: r, Portions: []domain.PlannedPortion{
				portion(domain.Slot{On: slot.On.AddDate(0, 0, 1), Kind: domain.Breakfast}),
				portion(domain.Slot{On: slot.On.AddDate(0, 0, 2), Kind: domain.Breakfast}),
			}})
		}
	}
	say := planningWords{p.language}
	said := say.batches()
	if shift > 0 {
		said += " " + say.startsFromAnotherRecipe()
	}
	d := planDraft{plan: plan, reads: say.readsLibrary(len(p.recipes), len(p.slots))}
	if newRecipe != nil {
		said = say.newRecipe(newRecipe.recipe.Name) + " " + said
		d.newRecipe = &newRecipe.submitted
	}
	d.moves, d.summary = said, said
	return d
}

func (p *planningPrompt) canCook(r domain.Recipe) bool {
	for _, k := range r.Appliances {
		if _, ok := p.owned[k]; !ok {
			return false
		}
	}
	return !p.excludesRecipe(r)
}
