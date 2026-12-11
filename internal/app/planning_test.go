package app_test

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
)

// friday is a Cycle whose Delivery comes on Thursday 5 November between 6 and 8 pm and
// that ends on Friday 6: its Slots are Friday's four.
var friday = apptest.CycleFormValues{DeliveryOn: "11/05/2026", DeliveryFrom: "6pm", DeliveryTo: "8pm", Ends: "11/06/2026"}

// yogurt is a food set out as it is.
var yogurt = apptest.IngredientFormValues{Name: "yogurt", Unit: "g", UsualLocation: "fridge", Kcal: "60", Protein: "10", Carbs: "4", Fat: "0"}

// plannerWithKitchen signs up `email` with their Targets set, the Recipe Library holding
// the Rice bowl (two Portions of 200 g rice as written), 800 g of rice in the pantry,
// yogurt, and three Portions of lasagne in the freezer, in an app started with `opts`.
func plannerWithKitchen(t *testing.T, email string, opts ...apptest.Option) *apptest.Scenario {
	t.Helper()
	s := plannerOf(t, email, opts...)
	stockKitchen(s)
	return s
}

// stockKitchen gives the signed-in User of `s` the kitchen plannerWithKitchen gives.
func stockKitchen(s *apptest.Scenario) {
	s.Open("/ingredients")
	s.AddsIngredient(rice)
	s.AddsIngredient(yogurt)
	s.WritesRecipe(riceBowl())
	s.Counts("rice", "", "800", "")
	s.AddsPortions(lasagne)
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

// idIn is the id `pattern`'s group finds in what the first request of the Run `req`
// belongs to was told.
func idIn(t *testing.T, req agent.Request, pattern string) int64 {
	t.Helper()
	prompt := firstTurn(req)
	m := regexp.MustCompile(pattern).FindStringSubmatch(prompt)
	if m == nil { // not Fatalf: this runs in the Run's goroutine
		t.Errorf("the prompt has no %q:\n%s", pattern, prompt)
		return 0
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	return id
}

// idsIn are the ids `pattern`'s group finds in the prompt of the first request of the Run
// `req` belongs to.
func idsIn(t *testing.T, req agent.Request, pattern string) []int64 {
	t.Helper()
	var ids []int64
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(firstTurn(req), -1) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		ids = append(ids, id)
	}
	return ids
}

// fridayDraftPlan is a draft Plan of friday, read from the prompt of `req`: yogurt at
// breakfast, a Rice bowl prepared at lunch for three Portions at 1.25×, eaten at lunch
// and dinner with the third frozen, and a Portion of lasagne at the snack.
func fridayDraftPlan(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	bowl := idIn(t, req, `Recipe (\d+): Rice bowl`)
	pot := idIn(t, req, `Ingredient (\d+): yogurt`)
	lasagne := idIn(t, req, `Portion (\d+): lasagne`)
	return map[string]any{
		"prep_sessions": []map[string]any{
			{"on": "2026-11-06", "kind": "breakfast", "ingredient_id": pot, "quantity": 150, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "breakfast"},
			}},
			{"on": "2026-11-06", "kind": "lunch", "recipe_id": bowl, "size": 1.25, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "lunch"},
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "dinner"},
				{"location": "freezer"},
			}},
		},
		"unslotted_portions": []map[string]any{{"portion_id": lasagne, "on": "2026-11-06", "kind": "snack"}},
	}
}

// fridayFromTheFreezer is a draft Plan of friday, read from the prompt of `req`, needing
// nothing the Delivery brings: frozen lasagne at breakfast and snack, a Rice bowl
// prepared at lunch for lunch and dinner.
func fridayFromTheFreezer(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	bowl := idIn(t, req, `Recipe (\d+): Rice bowl`)
	lasagne := idsIn(t, req, `Portion (\d+): lasagne`)
	if len(lasagne) < 2 { // not Fatalf: this runs in the Run's goroutine
		t.Errorf("the prompt has %d Portions of lasagne, want at least 2", len(lasagne))
		return nil
	}
	return map[string]any{
		"prep_sessions": []map[string]any{
			{"on": "2026-11-06", "kind": "lunch", "recipe_id": bowl, "size": 1, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "lunch"},
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "dinner"},
			}},
		},
		"unslotted_portions": []map[string]any{
			{"portion_id": lasagne[0], "on": "2026-11-06", "kind": "breakfast"},
			{"portion_id": lasagne[1], "on": "2026-11-06", "kind": "snack"},
		},
	}
}

// fridayFromTheFridge is a draft Plan of friday, read from the prompt of `req`, needing
// neither the Delivery nor the freezer: 150 g of yogurt twice at breakfast, eaten then
// and at the snack, and a Rice bowl prepared at lunch for lunch and dinner.
func fridayFromTheFridge(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	bowl := idIn(t, req, `Recipe (\d+): Rice bowl`)
	pot := idIn(t, req, `Ingredient (\d+): yogurt`)
	return map[string]any{
		"prep_sessions": []map[string]any{
			{"on": "2026-11-06", "kind": "breakfast", "ingredient_id": pot, "quantity": 150, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "breakfast"},
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "snack"},
			}},
			{"on": "2026-11-06", "kind": "lunch", "recipe_id": bowl, "size": 1, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "lunch"},
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "dinner"},
			}},
		},
	}
}

// Opening a Cycle lands on the Kitchen Check, listing what the kitchen holds with a Count
// for each; its button starts a planning Run whose Trace shows, and which ends in a
// pending Plan Proposal at the top of the Cycle page: each Slot with its Portion, each
// Prep Session with its Portions' size, its Ingredients scaled, its minutes and where
// each Portion goes, and the planner's summary.
func TestPlanningACycleEndsInAPendingPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	scriptsPlanProposal(t, s, fridayDraftPlan, "Rice bowls for Friday, with yogurt and the lasagne.")

	s.OpensCycle(friday)
	s.SeesNotice("Cycle opened.")
	s.Sees("Kitchen Check")
	s.Sees("rice 800 g")
	s.Sees("lasagne × 3")

	s.PlansCycle()
	s.Sees("Status Succeeded")
	s.Sees("check_plan")
	s.Sees("Rice bowls for Friday, with yogurt and the lasagne.")

	s.Follows("Plan Proposal")
	s.IsAt("/plan/cycles/1")
	s.Sees("Plan Proposal")
	s.Sees("Rice bowls for Friday, with yogurt and the lasagne.")
	s.Sees("Breakfast yogurt in the fridge Lunch Rice bowl")
	s.Sees("Drop the Cycle")
	s.Sees("Friday, November 6")
	s.Sees("yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Lunch cooked")
	s.Sees("lasagne 620 kcal · 32 g protein Snack already in the kitchen")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Dinner cooked")
	s.Sees("Rice bowl 3 at 1.25× 25 min · 10 active Ingredients rice 375 g Eaten later After the Cycle In the freezer")
	s.DoesNotSee("yogurt 150 g")
}

// firstPrompt is what the planning Run `s` started first was told, its stable
// block included.
func firstPrompt(t *testing.T, s *apptest.Scenario) string {
	t.Helper()
	reqs := s.Model.RequestsOnceScripted()
	if len(reqs) == 0 {
		t.Fatal("the model was asked nothing")
	}
	return firstTurn(reqs[0])
}

// firstPromptHolds checks the prompt of the planning Run `s` started first holds each
// of `want`.
func firstPromptHolds(t *testing.T, s *apptest.Scenario, want ...string) {
	t.Helper()
	got := firstPrompt(t, s)
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("the planner isn't told %q:\n%s", w, got)
		}
	}
}

// scriptsPlanProposal scripts the model's next planning Run: it checks the draft Plan
// `draftPlan` reads from the Run's prompt, submits it as a Plan Proposal, and sums it up
// as `summary`.
func scriptsPlanProposal(t *testing.T, s *apptest.Scenario, draftPlan func(*testing.T, agent.Request) map[string]any, summary string) {
	t.Helper()
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", draftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply(summary),
	)
}

// plansFriday opens friday and plans it, through the Kitchen Check, into a pending Plan
// Proposal of fridayDraftPlan summed up as `summary`.
func plansFriday(t *testing.T, s *apptest.Scenario, summary string) {
	t.Helper()
	scriptsPlanProposal(t, s, fridayDraftPlan, summary)
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Sees("Status Succeeded")
}

// approvesPlanProposal scripts a planning Run into a Plan Proposal of what `draftPlan`
// reads from the prompt, which `startPlanning` starts, and approves it on its Cycle's
// page: the upcoming Cycle's, or the Plan page's with none.
func approvesPlanProposal(t *testing.T, s *apptest.Scenario, draftPlan func(*testing.T, agent.Request) map[string]any, startPlanning func()) {
	t.Helper()
	scriptsPlanProposal(t, s, draftPlan, "A Plan.")
	startPlanning()
	s.OpensUpcomingCycle()
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
}

// plansFridayWithFreezerSplit plans friday as plansFriday does, with chicken breast,
// which it adds, split 400 g to the freezer.
func plansFridayWithFreezerSplit(t *testing.T, s *apptest.Scenario) {
	t.Helper()
	s.AddsIngredient(chicken)
	scriptsPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		d := fridayDraftPlan(t, req)
		d["freezer_splits"] = []map[string]any{{"ingredient_id": idIn(t, req, `Ingredient (\d+): chicken breast`), "quantity": 400}}
		return d
	}, "Rice bowls, and chicken frozen for later.")
	s.OpensCycle(friday)
	s.PlansCycle()
}

// The freezer splits a Plan names are counted under its Delivery's day in the grid, and
// listed in that day's panel, on the Plan Proposal and on the Plan once approved.
func TestFreezerSplitsShowUnderTheDeliverysDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayWithFreezerSplit(t, s)

	s.Open("/plan?day=2026-11-05")
	s.Sees("Thu 5 Delivery Thursday, November 5 1 to the freezer Fri 6")
	s.Sees("Thursday, November 5 To the freezer at put-away chicken breast 400 g")

	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Open("/plan?day=2026-11-05")
	s.Sees("Thu 5 Delivery Thursday, November 5 1 to the freezer Fri 6")
	s.Sees("Thursday, November 5 To the freezer at put-away chicken breast 400 g")
}

// A Count made on the Kitchen Check is what the planner is told the kitchen holds.
func TestACountOnTheKitchenCheckIsWhatThePlannerIsTold(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(fakellm.Reply("Nothing to plan."))
	s.OpensCycle(friday)
	check := s.Page().Path
	s.Follows("rice")
	s.Follows("Count rice")
	form := apptest.Form(t, s.Page().Body, "count-form")
	form.Values.Set("stated", "500")
	s.PostForm(t, form.Action, form.Values)

	s.Open(check)
	s.Sees("rice 500 g")
	s.PlansCycle()
	firstPromptHolds(t, s, "- 500 g rice (Ingredient 1), pantry")
}

// The planner is told the Profile, the Recipe Library, the Ingredients, the Planning
// Brief, what the kitchen holds and the User's Language; its system prompt names no
// Language, so it is the same for everyone.
func TestThePlannerIsToldTheProfileTheLibraryTheBriefTheKitchenAndTheLanguage(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/profile")
	s.SavesDietaryRestrictions("cream", "peanuts")
	s.SavesAppliances([]string{"hob", "air_fryer"}, map[string]string{"air_fryer": "Ninja 5 L"})
	s.SavesPlanningBrief("Fish twice a week.")
	s.Model.Script(fakellm.Reply("Nothing to plan."))
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Sees("Owns: hob, air_fryer (Ninja 5 L).") // the Trace shows the stable block too

	firstPromptHolds(t, s,
		"The user's Language is English.",
		"Its Slots run from breakfast on Fri 6 Nov to dinner on Fri 6 Nov.",
		"Targets a day: 2200 kcal (within 8%), at least 130 g protein, at least 30 g fibre, at most 50 g sugar.",
		"Excludes: cream.", "Allergic to: peanuts.", "Owns: hob, air_fryer (Ninja 5 L).",
		"- Recipe 1: Rice bowl, 2 Portions as written, each 350 kcal, 7 g protein",
		"10 active of 25 total minutes; for lunch, dinner; needs hob, microwave. Ingredients: 200 g rice (Ingredient 1).",
		"- Ingredient 2: yogurt, in g, usually in the fridge",
		"<brief>\nFish twice a week.\n</brief>",
		"- Portion 1: lasagne, freezer, each 620 kcal", "- Portion 3: lasagne",
		"- 800 g rice (Ingredient 1), pantry",
	)
	if sys := s.Model.Requests()[0].System; strings.Contains(sys, "English") || strings.Contains(sys, "Fish") {
		t.Errorf("the system prompt varies with the User:\n%s", sys)
	}

	// What varies per User but rarely per Run is in the stable block, cached; the rest
	// after it.
	turn := s.Model.Requests()[0].Messages[0].Content
	if len(turn) != 2 || !turn[0].Cached || turn[1].Cached {
		t.Fatalf("the first turn = %+v, want the stable block, cached, then the prompt", turn)
	}
	stable, perRun := turn[0].Text, turn[1].Text
	for _, w := range []string{"Targets a day:", "Excludes: cream.", "Owns: hob", "- Recipe 1: Rice bowl", "- Ingredient 2: yogurt"} {
		if !strings.Contains(stable, w) || strings.Contains(perRun, w) {
			t.Errorf("%q is not in the stable block alone:\n%s\n---\n%s", w, stable, perRun)
		}
	}
	for _, w := range []string{"Plan the Cycle", "Today is", "The user's Language is English.", "<brief>", "- Portion 1: lasagne", "- 800 g rice", "seven days before"} {
		if !strings.Contains(perRun, w) || strings.Contains(stable, w) {
			t.Errorf("%q is not in the prompt alone:\n%s\n---\n%s", w, stable, perRun)
		}
	}
}

// An empty Planning Brief is told as its low-care default, and an Italian User's planner
// is told their Language.
func TestThePlannerIsToldTheLowCareBriefAndTheLanguage(t *testing.T) {
	s := plannerOf(t, "ada@example.com")
	s.ChangesLanguage("Italiano")
	s.Model.Script(fakellm.Reply("Niente da pianificare."))
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "18:00", DeliveryTo: "20:00", Ends: "06/11/2026"})
	s.PlansCycle()
	firstPromptHolds(t, s, "The user's Language is Italian.", "<brief>\nLow-care Recipes, about 15 active minutes.\n</brief>")
}

// Once an Italian User's Plan Proposal is stored, the planner is asked for its summary in
// Italian, where it is asked for it.
func TestAnItalianUsersPlannerIsAskedForItsSummaryInItalian(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("Italiano")
	s.Open("/profile")
	s.SavesTargets(targets)
	s.Open("/profile")
	s.SavesAppliances([]string{"hob", "oven", "microwave"}, nil)
	stockKitchen(s)
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Then(func(req agent.Request) fakellm.Step {
			if got := lastToolResult(req).Text; !strings.Contains(got, "in Italian") {
				t.Errorf("the planner was told %q, want it asked for a summary in Italian", got)
			}
			return fakellm.Reply("Yogurt tutto venerdì.")
		}),
	)
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "18:00", DeliveryTo: "20:00", Ends: "06/11/2026"})
	s.PlansCycle()
	s.Sees("Yogurt tutto venerdì.")
}

// brokenDraftPlan is a draft Plan of friday, read from the prompt of `req`, breaking
// every structural hard rule: the Rice bowl prepared at dinner is eaten at lunch, before
// it, and on Saturday, after the Cycle; lasagne fills breakfast a second time; and
// Portion 999 doesn't exist, leaving the snack empty.
func brokenDraftPlan(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	bowl := idIn(t, req, `Recipe (\d+): Rice bowl`)
	pot := idIn(t, req, `Ingredient (\d+): yogurt`)
	lasagne := idIn(t, req, `Portion (\d+): lasagne`)
	return map[string]any{
		"prep_sessions": []map[string]any{
			{"on": "2026-11-06", "kind": "breakfast", "ingredient_id": pot, "quantity": 150, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "breakfast"},
			}},
			{"on": "2026-11-06", "kind": "dinner", "recipe_id": bowl, "size": 1, "portions": []map[string]any{
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "lunch"},
				{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": "dinner"},
				{"location": "freezer", "eat_on": "2026-11-07", "eat_kind": "lunch"},
			}},
		},
		"unslotted_portions": []map[string]any{
			{"portion_id": lasagne, "on": "2026-11-06", "kind": "breakfast"},
			{"portion_id": 999, "on": "2026-11-06", "kind": "snack"},
		},
	}
}

// check_plan refuses a draft it can't read before judging it: a Recipe that doesn't
// exist, a size outside 0.75–1.5.
func TestCheckPlanRefusesADraftItCantRead(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(
		fakellm.CallTool("check_plan", map[string]any{"prep_sessions": []map[string]any{
			{"on": "2026-11-06", "kind": "lunch", "recipe_id": 999, "size": 1, "portions": []map[string]any{{"location": "fridge"}}},
			{"on": "2026-11-06", "kind": "dinner", "recipe_id": 1, "size": 2, "portions": []map[string]any{{"location": "fridge"}}},
		}}),
		fakellm.Reply("I give up."),
	)
	s.OpensCycle(friday)
	s.PlansCycle()

	s.Sees("the draft can't be read")
	s.Sees("prep_sessions.0: there is no Recipe 999")
	s.Sees("Rice bowl at dinner on Fri 6 Nov has Portions of size 2, outside 0.75–1.5")
	s.DoesNotSee("Draft 1")
}

// submit_plan refuses a draft breaking a hard rule, saying what it breaks, and three such
// submits fail the Run, listing what they broke.
func TestThreeSubmitsBreakingHardRulesFailThePlanningRun(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	submit := fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1})
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", brokenDraftPlan(t, req)) }),
		submit, submit, submit,
	)
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Sees("Status Failed")
	s.Sees("It made Nothing")
	s.Sees("Draft 1 breaks these hard rules: - eaten-before-prepared: Rice bowl is eaten at lunch on Fri 6 Nov, before it is prepared at dinner on Fri 6 Nov")
	s.Sees("draft 1 breaks these hard rules (submit 1 of 3): - eaten-before-prepared")
	s.Sees("submit 2 of 3")
	s.Sees("The planner submitted three Plans breaking hard rules: Draft 1: - eaten-before-prepared")
	s.Sees("Make draft Plan 1 the Plan Proposal.")
	s.Sees("Breaks rules Draft Plan 1 breaks")

	s.Open("/plan")
	s.DoesNotSee("Plan Proposal")
	s.Sees("Plan again")
}

// A planning Run whose model ends without submitting a Plan fails, its last message as
// the reason: on the Run's page, the message just above the failure, which doesn't repeat
// it; on the Plan page, both together.
func TestAPlanningRunEndingWithoutAPlanProposalFailsWithTheModelsLastMessage(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Model.Script(fakellm.Reply("The kitchen is empty; I can't plan this."))
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Sees("Status Failed")
	s.Sees("The model The kitchen is empty; I can't plan this. The model ended without a Plan Proposal. Failed Ended at")

	s.Open("/plan")
	s.Sees("The model ended without a Plan Proposal. The kitchen is empty; I can't plan this.")
}

// check_plan gives the planner the draft's Plan Verdict: each day's nutrition, the
// Targets' results and the soft misses, then the Portions made for after the Cycle as
// information. Once its calls are spent, it says to submit the best draft, which
// submit_plan still stores.
func TestCheckPlanReportsAPlanVerdictAndItsCallsRunOut(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com", apptest.WithConfig(func(c *app.Config) { c.PlanChecks = 2 }))
	check := fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) })
	s.Model.Script(check, check, check, fakellm.CallTool("submit_plan", map[string]any{"draft_id": 2}), fakellm.Reply("Friday."))
	s.OpensCycle(friday)
	s.PlansCycle()
	s.Sees("Draft 1 keeps every hard rule. 1 of 2 check_plan calls left.")
	s.Sees("Fri 6 Nov: 1586 kcal (missed), 65 g protein (missed), at least 4 g fibre, at least 8 g sugar")
	s.Sees("Average over the 1 day judged: 1586 kcal (missed), 65 g protein (missed), at least 4 g fibre, at least 8 g sugar")
	s.Sees("- Calories average 1586 a day against 2024–2376")
	s.Sees("- Fri 6 Nov: 50% under protein")
	s.Sees("- Rice bowl eaten back to back, Fri 6 Nov")
	s.Sees("- lasagne: 2 of 3 left unused, in the freezer")
	s.Sees("Information, nothing to fix: 1 Portion made for after the Cycle: Rice bowl: 1, in the freezer")
	s.Sees("Draft 2 keeps every hard rule. 0 of 2 check_plan calls left.")
	s.Sees("the check_plan budget of 2 calls is spent: submit the best draft you have with submit_plan")
	s.Sees("Status Succeeded")
}

// A second planning Run is refused while one is going, and while a Plan Proposal is
// pending; cancelling a planning Run leaves no Plan Proposal.
func TestASecondPlanningRunIsRefusedWhileOneIsGoingOrAPlanProposalIsPending(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	asked := make(chan struct{})
	s.Model.Script(asksAgain(asked, fakellm.Hang()))
	s.OpensCycle(friday)
	check := s.Page().Path
	s.StartsPlanning()
	run := s.Page().Path
	<-asked

	s.Open("/plan")
	s.Sees("Being planned See progress")
	s.Open(run)
	s.Sees("Planning the Cycle of Thu, Nov 5 – Fri, Nov 6")
	s.DoesNotSee("Plan again")
	s.Open(check)
	s.StartsPlanning()
	if s.Page().StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a second planning Run = %d, want %d", s.Page().StatusCode, http.StatusUnprocessableEntity)
	}
	s.Sees("Another planning Run is going, or a Plan Proposal is waiting for you.")

	s.Open(run)
	s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))
	s.Sees("Status Cancelled")
	s.Open("/plan")
	s.DoesNotSee("Plan Proposal")
	s.DoesNotSee("Plan again")
	if got := s.PostForm(t, strings.Replace(check, "/check", "/again", 1), nil); got.StatusCode != http.StatusNotFound {
		t.Errorf("planning again after a cancelled Run = %d, want 404: it goes through the Kitchen Check", got.StatusCode)
	}

	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply("Friday."),
	)
	s.Follows("Plan the Cycle")
	s.PlansCycle()
	s.Open("/plan")
	s.Sees("Plan Proposal")
	s.Sees("Friday.")
	s.DoesNotSee("Plan the Cycle")

	s.Open(check)
	s.StartsPlanning()
	s.Sees("Another planning Run is going, or a Plan Proposal is waiting for you.")
}

// Two Users never see each other's Plan Proposals, and one's pending Plan Proposal
// doesn't keep the other from planning.
func TestUsersSeeOnlyTheirOwnPlanProposals(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Ada's Friday.")

	s.Invite("bea@example.com")
	s.SwitchesTo("bea@example.com")
	s.ChoosesLanguage("English")
	s.Open("/plan")
	s.DoesNotSee("Ada's Friday.")
	s.Open("/profile")
	s.SavesTargets(targets)
	s.Open("/profile")
	s.SavesAppliances([]string{"hob", "oven", "microwave"}, nil)
	stockKitchen(s)
	plansFriday(t, s, "Bea's Friday.")
	s.Open("/plan")
	s.Sees("Plan Proposal")
	s.Sees("Bea's Friday.")
	s.DoesNotSee("Ada's Friday.")

	s.SwitchesTo("ada@example.com")
	s.Open("/plan")
	s.Sees("Plan Proposal")
	s.Sees("Ada's Friday.")
	s.DoesNotSee("Bea's Friday.")
}

// Through a browser: opening a Cycle lands on the Kitchen Check, whose button starts the
// planning Run on its live Trace, which goes on to the Cycle page and its pending Plan
// Proposal once the Run ends; approving it shows the Plan, each day opening to its Slots.
func TestBrowserPlansACycleThroughTheKitchenCheck(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	b.SignUp(t, "ada@example.com")
	fill := func(selector, value string) {
		t.Helper()
		if err := b.Locator(selector).Fill(value); err != nil {
			t.Fatalf("fill %s: %v", selector, err)
		}
	}
	choose := func(selector, value string) {
		t.Helper()
		if _, err := b.Locator(selector).SelectOption(playwright.SelectOptionValues{Values: &[]string{value}}); err != nil {
			t.Fatalf("choose %s: %v", selector, err)
		}
	}
	b.Open(t, "/profile")
	for field, v := range map[string]string{"kcal": "2200", "protein": "130", "fibre": "30", "sugar": "50"} {
		fill("#profile-targets [name="+field+"]", v)
	}
	if err := b.Locator("#profile-targets button[type=submit]").Click(); err != nil {
		t.Fatalf("save the Targets: %v", err)
	}
	b.SeesNotice(t, "Profile saved.")
	b.Open(t, "/ingredients/new")
	fill("#ingredient-add [name=name]", "yogurt")
	choose("#ingredient-add [name=unit]", "g")
	choose("#ingredient-add [name=usual]", "fridge")
	for field, v := range map[string]string{"kcal": "60", "protein": "10", "carbs": "4", "fat": "0"} {
		fill("#ingredient-add [name="+field+"]", v)
	}
	if err := b.Locator("#ingredient-add button[type=submit]").Click(); err != nil {
		t.Fatalf("add yogurt: %v", err)
	}
	b.SeesNotice(t, "Added yogurt.")

	eaten := func(kind string) map[string]any {
		return map[string]any{"location": "fridge", "eat_on": "2026-11-06", "eat_kind": kind}
	}
	release := make(chan struct{})
	h.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step {
			return fakellm.CallTool("check_plan", map[string]any{"prep_sessions": []map[string]any{{
				"on": "2026-11-06", "kind": "breakfast", "ingredient_id": idIn(t, req, `Ingredient (\d+): yogurt`), "quantity": 150,
				"portions": []map[string]any{eaten("breakfast"), eaten("lunch"), eaten("snack"), eaten("dinner")},
			}}})
		}),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}).After(release),
		fakellm.Reply("Yogurt all Friday."),
	)
	b.Open(t, "/plan/open")
	fill("[name=delivery]", "11/05/2026")
	fill("[name=from]", "6pm")
	fill("[name=to]", "8pm")
	fill("[name=ends]", "11/06/2026")
	b.Click(t, "Open the Cycle")
	b.IsAt(t, "/plan/cycles/1/check")
	b.Sees(t, "Kitchen Check")
	b.Shot(t, "kitchen-check")

	b.Click(t, "Confirm the kitchen and plan")
	b.IsAt(t, "/runs/1")
	b.Sees(t, "check_plan")
	b.Shot(t, "planning-run")
	close(release)
	b.IsAt(t, "/plan/cycles/1")
	b.Sees(t, "Plan Proposal")
	b.Sees(t, "Yogurt all Friday.")
	b.Sees(t, "Fri, Nov 6")
	b.ShotPage(t, "plan-proposal")

	if err := b.SetViewportSize(1440, 900); err != nil { // the day panel stands beside the grid
		t.Fatalf("resize to 1440: %v", err)
	}
	b.Click(t, "Approve")
	b.SeesNotice(t, "Plan approved.")
	if err := playwright.NewPlaywrightAssertions().Locator(b.GetByText("90 kcal").First()).ToBeVisible(); err != nil {
		t.Errorf("Friday's panel doesn't show its breakfast: %v", err)
	}
	b.ShotPage(t, "plan")
}

// Cancelling a planning Run once its Plan is submitted, as the model sums it up, leaves
// no Plan Proposal: it is stored only with the Run's success.
func TestCancellingAPlanningRunAfterItsSubmitLeavesNoPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	asked := make(chan struct{})
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		asksAgain(asked, fakellm.Hang()),
	)
	s.OpensCycle(friday)
	s.StartsPlanning()
	run := s.Page().Path
	<-asked
	s.Open(run)
	s.Sees("is stored as the Plan Proposal")
	s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))
	s.Sees("Status Cancelled")
	s.Open("/plan")
	s.DoesNotSee("Plan Proposal")
	s.Sees("Plan the Cycle")
}

// Dropping a Cycle while its planning Run is going cancels the Run, which names why and
// then stores no Plan Proposal.
func TestDroppingACycleCancelsItsPlanningRun(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	release := make(chan struct{})
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayDraftPlan(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply("Friday.").After(release),
	)
	s.OpensCycle(friday)
	s.StartsPlanning()
	run := s.Page().Path
	s.DropsCycle()
	close(release)
	s.Settle()
	s.Open(run)
	s.Sees("Status Cancelled")
	s.Sees("Its Cycle was dropped.")
	s.Open("/plan")
	s.Sees("No Cycle is upcoming.")
}
