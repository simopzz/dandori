package app_test

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// A kitchen enough to plan ten days: breakfast, three batch dinners eaten again at lunch,
// and snacks. Rice doesn't know its fibre or sugar, so days with it know them only as
// "at least".
var (
	oats        = apptest.IngredientFormValues{Name: "oats", Unit: "g", UsualLocation: "pantry", Kcal: "380", Protein: "13", Carbs: "60", Fat: "7", Fibre: "10", Sugar: "1"}
	greekYogurt = apptest.IngredientFormValues{Name: "greek yogurt", Unit: "g", UsualLocation: "fridge", Kcal: "97", Protein: "9", Carbs: "4", Fat: "5", Fibre: "0", Sugar: "4"}
	apple       = apptest.IngredientFormValues{Name: "apple", Unit: "piece", UsualLocation: "pantry", Kcal: "80", Protein: "0.4", Carbs: "21", Fat: "0.3", Fibre: "4", Sugar: "16"}
	chicken     = apptest.IngredientFormValues{Name: "chicken breast", Unit: "g", UsualLocation: "fridge", Kcal: "120", Protein: "23", Carbs: "0", Fat: "2.6", Fibre: "0", Sugar: "0"}
	courgette   = apptest.IngredientFormValues{Name: "courgette", Unit: "g", UsualLocation: "fridge", Kcal: "17", Protein: "1.2", Carbs: "3", Fat: "0.3", Fibre: "1", Sugar: "2.5"}
	oil         = apptest.IngredientFormValues{Name: "olive oil", Unit: "ml", UsualLocation: "pantry", Kcal: "820", Protein: "0", Carbs: "0", Fat: "91", Fibre: "0", Sugar: "0"}
	lentils     = apptest.IngredientFormValues{Name: "red lentils", Unit: "g", UsualLocation: "pantry", Kcal: "330", Protein: "24", Carbs: "50", Fat: "1.5", Fibre: "11", Sugar: "2"}
	passata     = apptest.IngredientFormValues{Name: "passata", Unit: "g", UsualLocation: "pantry", Kcal: "30", Protein: "1.3", Carbs: "5", Fat: "0.2", Fibre: "1.5", Sugar: "4"}
	pasta       = apptest.IngredientFormValues{Name: "pasta", Unit: "g", UsualLocation: "pantry", Kcal: "355", Protein: "12", Carbs: "72", Fat: "1.5", Fibre: "3", Sugar: "3"}
	chickpeas   = apptest.IngredientFormValues{Name: "chickpeas", Unit: "g", UsualLocation: "pantry", Kcal: "120", Protein: "7", Carbs: "16", Fat: "2.5", Fibre: "6", Sugar: "0.5"}
)

// row is `quantity` of the Ingredient named `name`, as a Recipe's row.
func row(name, quantity string) apptest.RecipeIngredientFormValues {
	return apptest.RecipeIngredientFormValues{IngredientFormValues: apptest.IngredientFormValues{Name: name}, Quantity: quantity}
}

// tenDayRecipes are the Recipe Library ten days are planned from.
var tenDayRecipes = []apptest.RecipeFormValues{
	{Name: "Porridge", PortionsAsWritten: "2", ActiveMinutes: "5", TotalMinutes: "10", Appliances: []string{"hob"}, Slots: []string{"breakfast"},
		Steps: []string{"Simmer the oats.", "Top with yogurt and apple."}, Ingredients: []apptest.RecipeIngredientFormValues{row("oats", "100"), row("greek yogurt", "300"), row("apple", "2")}},
	{Name: "Chicken with rice", PortionsAsWritten: "4", ActiveMinutes: "15", TotalMinutes: "35", Appliances: []string{"hob"}, Slots: []string{"lunch", "dinner"},
		Steps: []string{"Cook the rice.", "Sear the chicken and courgette."}, Ingredients: []apptest.RecipeIngredientFormValues{row("chicken breast", "600"), row("rice", "320"), row("courgette", "600"), row("olive oil", "20")}},
	{Name: "Lentil soup", PortionsAsWritten: "4", ActiveMinutes: "10", TotalMinutes: "40", Appliances: []string{"hob"}, Slots: []string{"lunch", "dinner"},
		Steps: []string{"Simmer everything until soft."}, Ingredients: []apptest.RecipeIngredientFormValues{row("red lentils", "300"), row("passata", "400"), row("courgette", "300"), row("olive oil", "20")}},
	{Name: "Pasta with chickpeas", PortionsAsWritten: "4", ActiveMinutes: "10", TotalMinutes: "20", Appliances: []string{"hob"}, Slots: []string{"lunch", "dinner"},
		Steps: []string{"Boil the pasta.", "Warm the chickpeas in the passata."}, Ingredients: []apptest.RecipeIngredientFormValues{row("pasta", "360"), row("chickpeas", "400"), row("passata", "400"), row("olive oil", "20")}},
	{Name: "Roasted chickpeas", PortionsAsWritten: "2", ActiveMinutes: "5", TotalMinutes: "30", Appliances: []string{"oven"}, Slots: []string{"snack"},
		Steps: []string{"Roast with the oil."}, Ingredients: []apptest.RecipeIngredientFormValues{row("chickpeas", "400"), row("olive oil", "10")}},
}

// twoDays is a Cycle whose Delivery comes on Monday 2 November between 6 and 8 pm and
// that ends on Wednesday 4: its Slots are Tuesday's and Wednesday's.
var twoDays = apptest.CycleFormValues{DeliveryOn: "11/02/2026", DeliveryFrom: "6pm", DeliveryTo: "8pm", Ends: "11/04/2026"}

// tenDays is a Cycle whose Delivery comes on Thursday 5 November between 10 am and noon
// and that ends on Saturday 14: ten days, the first planned from lunch on.
var tenDays = apptest.CycleFormValues{DeliveryOn: "11/05/2026", DeliveryFrom: "10am", DeliveryTo: "12pm", Ends: "11/14/2026"}

// tenDayKitchen signs up `email`, speaking `language`, with their Targets set, the
// Ingredients and Recipes ten days are planned from, and lasagne in the freezer.
func tenDayKitchen(t *testing.T, email, language string) *apptest.Scenario {
	t.Helper()
	s := apptest.NewScenario(t)
	s.Invite(email)
	s.SignsIn(email)
	s.ChoosesLanguage(language)
	s.Open("/profile")
	s.SavesTargets(targets)
	s.Open("/ingredients")
	for _, ing := range []apptest.IngredientFormValues{oats, greekYogurt, apple, chicken, rice, courgette, oil, lentils, passata, pasta, chickpeas} {
		s.AddsIngredient(ing)
	}
	for _, r := range tenDayRecipes {
		s.WritesRecipe(r)
	}
	s.AddsPortions(lasagne)
	return s
}

// approvesTwoDays opens `c`, twoDays as typed, plans it with twoDayDraftPlan and approves
// the Plan Proposal, then moves the clock past its Delivery, Monday at 9 pm: `c`
// is current.
func approvesTwoDays(t *testing.T, s *apptest.Scenario, c apptest.CycleFormValues) {
	t.Helper()
	scriptsPlanProposal(t, s, twoDayDraftPlan, "Two days to start: porridge, a chicken dinner eaten again at lunch, and lentil soup.")
	s.OpensCycle(c)
	s.PlansCycle()
	s.Open("/plan")
	s.Submits("approve")
	s.At("2026-11-02 21:00")
}

// tenDaySummary is what the planner sums tenDayDraftPlan up as.
const tenDaySummary = "Ten days around three batch dinners (chicken with rice, lentil soup and pasta with " +
	"chickpeas), each eaten again at lunch two days later. Porridge every morning, and the lasagne in the freezer " +
	"covers the first two lunches."

// plansTenDays opens `c`, tenDays as typed, and plans it with tenDayDraftPlan into a
// pending Plan Proposal.
func plansTenDays(t *testing.T, s *apptest.Scenario, c apptest.CycleFormValues) {
	t.Helper()
	scriptsPlanProposal(t, s, tenDayDraftPlan, tenDaySummary)
	s.OpensCycle(c)
	s.PlansCycle()
}

// plannedPortion is a Portion kept in `location` and eaten at the `kind` of Slot on
// the `day`.
func plannedPortion(day, kind, location string) map[string]any {
	return map[string]any{"location": location, "eat_on": day, "eat_kind": kind}
}

// prepSession is a Prep Session of the Recipe `recipeID` at the `kind` of Slot on the
// `day`, of `size`, yielding `portions`.
func prepSession(day, kind string, recipeID int64, size float64, portions ...map[string]any) map[string]any {
	return map[string]any{"on": day, "kind": kind, "recipe_id": recipeID, "size": size, "portions": portions}
}

// appleSetOut is a Prep Session of an apple, set out as it is, eaten at the snack on
// the `day`.
func appleSetOut(day string, appleID int64) map[string]any {
	return map[string]any{"on": day, "kind": "snack", "ingredient_id": appleID, "quantity": 1,
		"portions": []map[string]any{plannedPortion(day, "snack", "pantry")}}
}

// twoDayDraftPlan is a draft Plan of twoDays, read from the prompt of `req`: porridge
// every breakfast, an apple every snack, pasta at Tuesday's lunch, chicken with rice at
// Tuesday's dinner and again at Wednesday's lunch, and lentil soup at Wednesday's dinner.
func twoDayDraftPlan(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	porridge, apple := idIn(t, req, `Recipe (\d+): Porridge`), idIn(t, req, `Ingredient (\d+): apple`)
	tue, wed := "2026-11-03", "2026-11-04"
	return map[string]any{"prep_sessions": []map[string]any{
		prepSession(tue, "breakfast", porridge, 1.25, plannedPortion(tue, "breakfast", "fridge")),
		prepSession(wed, "breakfast", porridge, 1.25, plannedPortion(wed, "breakfast", "fridge")),
		appleSetOut(tue, apple), appleSetOut(wed, apple),
		prepSession(tue, "lunch", idIn(t, req, `Recipe (\d+): Pasta with chickpeas`), 1.25, plannedPortion(tue, "lunch", "fridge")),
		prepSession(tue, "dinner", idIn(t, req, `Recipe (\d+): Chicken with rice`), 1.25, plannedPortion(tue, "dinner", "fridge"), plannedPortion(wed, "lunch", "fridge")),
		prepSession(wed, "dinner", idIn(t, req, `Recipe (\d+): Lentil soup`), 1.25, plannedPortion(wed, "dinner", "fridge")),
	}}
}

// tenDayDraftPlan is a draft Plan of tenDays, read from the prompt of `req`. Thursday 5
// is planned from lunch on. Porridge every breakfast; roasted chickpeas and an apple take
// turns at the snack; a dinner each day, of the three batch Recipes in turn, eaten again
// at lunch two days later. Two exceptions: Sunday's chicken is eaten again at Monday's
// lunch, back to back, and the last two dinners' second Portions go in the freezer
// unused. Two Portions of lasagne fill the first two lunches; the third is left unused.
func tenDayDraftPlan(t *testing.T, req agent.Request) map[string]any {
	t.Helper()
	porridge, roast := idIn(t, req, `Recipe (\d+): Porridge`), idIn(t, req, `Recipe (\d+): Roasted chickpeas`)
	dinners := []int64{
		idIn(t, req, `Recipe (\d+): Chicken with rice`),
		idIn(t, req, `Recipe (\d+): Lentil soup`),
		idIn(t, req, `Recipe (\d+): Pasta with chickpeas`),
	}
	apple, lasagne := idIn(t, req, `Ingredient (\d+): apple`), idsIn(t, req, `Portion (\d+): lasagne`)
	on := func(i int) string { return fmt.Sprintf("2026-11-%02d", 5+i) }
	lunchOf := map[int]int{0: 2, 1: 3, 2: 5, 3: 4, 4: 6, 5: 7, 6: 8, 7: 9} // the dinner's day, its lunch's
	var sessions []map[string]any
	for i := range 10 {
		if i > 0 {
			sessions = append(sessions, prepSession(on(i), "breakfast", porridge, 1.25, plannedPortion(on(i), "breakfast", "fridge")))
		}
		if i%2 == 0 {
			sessions = append(sessions, prepSession(on(i), "snack", roast, 1, plannedPortion(on(i), "snack", "pantry")))
		} else {
			sessions = append(sessions, appleSetOut(on(i), apple))
		}
		again := map[string]any{"location": "freezer"}
		if lunch, ok := lunchOf[i]; ok {
			again = plannedPortion(on(lunch), "lunch", "fridge")
		}
		sessions = append(sessions, prepSession(on(i), "dinner", dinners[i%3], 1.25, plannedPortion(on(i), "dinner", "fridge"), again))
	}
	return map[string]any{
		"prep_sessions": sessions,
		"unslotted_portions": []map[string]any{
			{"portion_id": lasagne[0], "on": on(0), "kind": "lunch"},
			{"portion_id": lasagne[1], "on": on(1), "kind": "lunch"},
		},
	}
}

// Through a browser: a ten-day Plan Proposal after an approved Plan, its first day
// planned only from lunch on, puts the decision first: the Cycle's dates and Delivery,
// then the Plan Proposal's band, the planner's summary over Approve and Reject; then its
// grid, each Slot's Portion, one eaten back to back marked so, and each Target's row of
// the days' values and the average, those missing it hatched; the soft misses the grid
// doesn't show under it; and its first day open in the day panel.
func TestBrowserShowsATenDayPlanProposalVerdictFirst(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	approvesTwoDays(t, s, twoDays)
	plansTenDays(t, s, tenDays)
	s.Sees("Status Succeeded")

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	if err := b.SetViewportSize(1440, 900); err != nil { // the day panel stands beside the grid
		t.Fatalf("resize to 1440: %v", err)
	}
	b.Open(t, "/plan/cycles/2") // the upcoming Cycle; the two days' is current
	b.SeesInTurn(t,
		"Cycle · Thu, Nov 5 – Sat, Nov 14",
		"TENTATIVE Delivery Thu, Nov 5, 10:00 am to 12:00 pm",
		"Plan Proposal WAITING FOR YOU",
		tenDaySummary,
		"Approve Reject with a note",
		"Thu 5 Delivery from lunch",
		"Sat 14 Saturday, November 14",
		"Lunch lasagne thawed, from the freezer lasagne thawed, from the freezer Chicken with rice Thu from Thu, Nov 5, in the fridge Lentil soup Fri from Fri, Nov 6, in the fridge Chicken with rice eaten back to back",
		"Calories, kcal 2024–2376 Average 1826 under calories 1559 not judged calories 1633 under",
		"Protein, g ≥ at least 130 Average 99 under",
		"Sugar, g ≤ at most 50 Average at least 52+ over",
		"lasagne: 1 of 3 left unused, in the freezer",
		"Pasta with chickpeas: 1 made for after the Cycle, in the freezer Chicken with rice: 1 made for after the Cycle, in the freezer",
		"Drop the Cycle",
		"Thursday, November 5, from lunch Slots lasagne",
	)
	hatched, err := b.Evaluate(`() => [...document.querySelectorAll(".grid-fit .hatch-miss")].map(td => td.innerText.replace(/\s+/g, " ").trim())`)
	if err != nil {
		t.Fatalf("read the hatched values: %v", err)
	}
	want := []any{"Average 1826 under", "calories 1633 under", "Average 99 under", "protein 82 under", "protein 73 under",
		"protein 74 under", "Average at least 52+ over"}
	if !slices.Equal(hatched.([]any), want) {
		t.Errorf("the hatched values are %v, want %v", hatched, want)
	}
}

// Through a browser: the day panel starts on the Plan Proposal's first day; choosing
// Friday in the grid opens it there, outlining its column, without leaving the page: its
// Slots, each with its Portion's calories and protein and where it comes from, then its
// Prep Sessions of a Recipe, each opening to its Ingredients and the Portions it leaves
// for later. The apple, one Ingredient as it is, shows only as its Slot.
func TestBrowserOpensADayOfATenDayPlanProposal(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	plansTenDays(t, s, tenDays)
	s.Sees("Status Succeeded")

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	if err := b.SetViewportSize(1440, 900); err != nil {
		t.Fatalf("resize to 1440: %v", err)
	}
	b.Open(t, "/plan")
	b.SeesInTurn(t, "Thursday, November 5, from lunch", "Slots", "lasagne")
	if err := b.Locator("#plan-grid thead a", playwright.PageLocatorOptions{HasText: "Friday, November 6"}).Click(); err != nil {
		t.Fatalf("choose Friday: %v", err)
	}
	if err := playwright.NewPlaywrightAssertions().Locator(b.Locator("#plan-day-title")).ToHaveText("Friday, November 6"); err != nil {
		t.Fatalf("Friday doesn't open in the day panel: %v", err)
	}
	b.IsAt(t, "/plan/cycles/1?day=2026-11-06")
	chosen, err := b.Evaluate(`() => document.querySelector("#plan-grid thead .grid-chosen").innerText.replace(/\s+/g, " ").trim()`)
	if err != nil || chosen != "Fri 6 Friday, November 6" {
		t.Errorf("the column chosen is %v, want Friday's (%v)", chosen, err)
	}
	current, err := b.Evaluate(`() => [...document.querySelectorAll("#plan-grid [aria-current]")].map(a => a.innerText.replace(/\s+/g, " ").trim() + " " + a.getAttribute("aria-current"))`)
	if err != nil || fmt.Sprint(current) != "[Fri 6 Friday, November 6 page]" {
		t.Errorf("the grid's current links are %v, want Friday's head alone (%v)", current, err)
	}
	b.Opens(t, "Porridge")
	b.Opens(t, "Lentil soup")
	b.SeesInTurn(t, "Friday, November 6", "Slots",
		"Porridge 1.25× · 519 kcal · 25 g protein Breakfast cooked",
		"lasagne 620 kcal · 32 g protein Lunch already in the kitchen",
		"apple 80 kcal · 0 g protein Snack in the pantry",
		"Lentil soup 1.25× · 414 kcal · 25 g protein Dinner cooked",
		"Prep Sessions", "Porridge 1 at 1.25× 10 min · 5 active", "Ingredients oats 62.5 g",
		"Lentil soup 2 at 1.25× 40 min · 10 active",
		"Ingredients red lentils", "Eaten later Lunch on Sun, Nov 8 In the fridge",
		"Against your Targets",
	)
}

// Through a browser: at 390px, in either Language and with every fold open, a ten-day
// Plan Proposal doesn't scroll sideways, its grid scrolling in its own box; at 1440px
// Approve is in the first view, and the day panel stays in view as the page scrolls.
func TestBrowserATenDayPlanProposalFitsAPhoneAndKeepsApproveInView(t *testing.T) {
	typed := map[string]apptest.CycleFormValues{
		"English":  tenDays,
		"Italiano": {DeliveryOn: "05/11/2026", DeliveryFrom: "10:00", DeliveryTo: "12:00", Ends: "14/11/2026"},
	}
	for _, language := range []string{"English", "Italiano"} {
		t.Run(language, func(t *testing.T) {
			s := tenDayKitchen(t, "ada@example.com", language)
			plansTenDays(t, s, typed[language])
			s.Settle()

			b := s.Browser(t)
			b.SignIn(t, "ada@example.com")
			b.Open(t, "/plan")
			for _, width := range []int{390, 1440} {
				if err := b.SetViewportSize(width, 900); err != nil {
					t.Fatalf("resize to %d: %v", width, err)
				}
				b.ShotPage(t, fmt.Sprintf("ten-days-%s-%d", language, width))
			}
			if err := b.SetViewportSize(390, 900); err != nil {
				t.Fatalf("resize to 390: %v", err)
			}
			fits, err := b.Evaluate(`() => {
				document.querySelectorAll("main details").forEach(d => d.open = true);
				return document.documentElement.scrollWidth === innerWidth;
			}`)
			if err != nil || fits != true {
				t.Errorf("at 390px the Plan Proposal scrolls sideways (%v)", err)
			}

			if err := b.SetViewportSize(1440, 900); err != nil {
				t.Fatalf("resize to 1440: %v", err)
			}
			inView, err := b.Evaluate(`() => {
				document.querySelectorAll("main details").forEach(d => d.open = false);
				const approve = document.querySelector("#approve button").getBoundingClientRect();
				document.querySelector(".grid-legend").scrollIntoView();
				const panel = document.querySelector("#plan-day").getBoundingClientRect();
				return approve.bottom <= innerHeight && scrollY > 0 && panel.top >= 0 && panel.top < innerHeight;
			}`)
			if err != nil || inView != true {
				t.Errorf("at 1440px Approve isn't in the first view, or the day panel leaves the view as the grid scrolls (%v)", err)
			}
		})
	}
}

// approvesTenDays plans `c`, tenDays as typed, approves its Plan Proposal, then moves the
// clock to its third day, Saturday 7 November at 10 am.
func approvesTenDays(t *testing.T, s *apptest.Scenario, c apptest.CycleFormValues) {
	t.Helper()
	plansTenDays(t, s, c)
	s.Open("/plan")
	s.Submits("approve")
	s.At("Sat 10:00")
}

// Through a browser: an approved ten-day Plan seen on its third day leads with the
// Cycle's dates and Delivery and its actions; its grid shows every day, today's head
// reversed, the two days past soft, with the averages and soft misses it was approved
// with; today is open in the day panel. Nothing reads as a Plan Proposal.
func TestBrowserShowsAnApprovedTenDayPlanFromToday(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	approvesTenDays(t, s, tenDays)

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	if err := b.SetViewportSize(1440, 900); err != nil { // the day panel stands beside the grid
		t.Fatalf("resize to 1440: %v", err)
	}
	b.Open(t, "/plan")
	b.SeesInTurn(t,
		"Cycle · Thu, Nov 5 – Sat, Nov 14",
		"DELIVERED on Thu, Nov 5 NEVER MARKED ORDERED",
		"Grocery List Ask for changes",
		"Thu 5 Delivery",
		"Sat 7 today",
		"Calories, kcal 2024–2376 Average 1826 under calories 1559 not judged calories 1633 under",
		"Protein, g ≥ at least 130 Average 99 under",
		"lasagne: 1 of 3 left unused, in the freezer",
		"Pasta with chickpeas: 1 made for after the Cycle, in the freezer Chicken with rice: 1 made for after the Cycle, in the freezer",
		"Saturday, November 7 Slots",
	)
	heads, err := b.Evaluate(`() => ({
		today: document.querySelector("#plan-grid thead .grid-today").innerText.replace(/\s+/g, " ").trim(),
		chosen: document.querySelector("#plan-grid thead .grid-chosen").innerText.replace(/\s+/g, " ").trim(),
		soft: [...document.querySelectorAll("#plan-grid thead .grid-soft")].map(th => th.innerText.replace(/\s+/g, " ").trim()),
	})`)
	if err != nil {
		t.Fatalf("read the grid's heads: %v", err)
	}
	saturday := "Sat 7 today Saturday, November 7"
	want := map[string]any{"today": saturday, "chosen": saturday, "soft": []any{"Thu 5 Delivery from lunch Thursday, November 5", "Fri 6 Friday, November 6"}}
	if fmt.Sprint(heads) != fmt.Sprint(want) {
		t.Errorf("the grid's heads are %v, want %v", heads, want)
	}
	rules, err := b.Evaluate(`() => [...document.querySelectorAll("#plan-grid tbody .grid-today")].every(td => {
		const style = getComputedStyle(td);
		return style.borderLeftWidth === "2px" && style.borderRightWidth === "2px";
	})`)
	if err != nil || rules != true {
		t.Errorf("today's column doesn't run between 2px rules (%v)", err)
	}
	text := b.Shown(t)
	if strings.Contains(text, "Approve") || strings.Contains(text, "Plan Proposal") {
		t.Errorf("an approved Plan still reads as a Plan Proposal: %s", text)
	}
}

// Through a browser: at 390px, in either Language and with every fold open, an approved
// ten-day Plan doesn't scroll sideways.
func TestBrowserAnApprovedTenDayPlanFitsAPhone(t *testing.T) {
	typed := map[string]apptest.CycleFormValues{
		"English":  tenDays,
		"Italiano": {DeliveryOn: "05/11/2026", DeliveryFrom: "10:00", DeliveryTo: "12:00", Ends: "14/11/2026"},
	}
	for _, language := range []string{"English", "Italiano"} {
		t.Run(language, func(t *testing.T) {
			s := tenDayKitchen(t, "ada@example.com", language)
			approvesTenDays(t, s, typed[language])

			b := s.Browser(t)
			b.SignIn(t, "ada@example.com")
			b.Open(t, "/plan")
			if err := b.SetViewportSize(390, 900); err != nil {
				t.Fatalf("resize to 390: %v", err)
			}
			b.ShotPage(t, "approved-plan-"+language)
			fits, err := b.Evaluate(`() => {
				document.querySelectorAll("main details").forEach(d => d.open = true);
				return document.documentElement.scrollWidth === innerWidth;
			}`)
			if err != nil || fits != true {
				t.Errorf("at 390px the approved Plan scrolls sideways (%v)", err)
			}
		})
	}
}

// Through a browser: in either Language, a ten-day Plan's grid counts the days out of
// view over it, a day cut at its edge among them. Pressing a count slides the grid to
// those days, until none are left that way; a window that fits them all shows no count.
func TestBrowserCountsTheDaysOutOfViewInAPlansGrid(t *testing.T) {
	for _, tt := range []struct {
		language string
		typed    apptest.CycleFormValues
		// What the bar says as it opens, then after each press.
		desktop, phone, end string
	}{
		{"English", tenDays, "3 more days", "2 earlier days 5 more days", "3 earlier days"},
		{"Italiano", apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "10:00", DeliveryTo: "12:00", Ends: "14/11/2026"},
			"altri 3 giorni", "2 giorni precedenti altri 5 giorni", "3 giorni precedenti"},
	} {
		t.Run(tt.language, func(t *testing.T) {
			s := tenDayKitchen(t, "ada@example.com", tt.language)
			plansTenDays(t, s, tt.typed)
			s.Settle()

			b := s.Browser(t)
			b.SignIn(t, "ada@example.com")
			says := func(want string) {
				t.Helper()
				if _, err := b.WaitForFunction(`want => document.querySelector(".grid-more").innerText.replace(/\s+/g, " ").trim() === want`, want); err != nil {
					got, _ := b.Locator(".grid-more").InnerText()
					t.Fatalf("the grid counts %q out of view, want %q (%v)", got, want, err)
				}
			}
			press := func(n int) {
				t.Helper()
				if err := b.Locator(".grid-more button").Nth(n).Click(); err != nil {
					t.Fatalf("press a count: %v", err)
				}
			}
			resize := func(width int) {
				t.Helper()
				if err := b.SetViewportSize(width, 900); err != nil {
					t.Fatalf("resize to %d: %v", width, err)
				}
			}

			resize(1440)
			b.Open(t, "/plan")
			says(tt.desktop)
			b.Shot(t, "more-days-"+tt.language+"-1440")
			press(1)
			says(tt.end)
			b.Shot(t, "more-days-"+tt.language+"-1440-end")
			press(0)
			says(tt.desktop)
			resize(1920)
			if err := playwright.NewPlaywrightAssertions().Locator(b.Locator(".grid-more")).ToBeHidden(); err != nil {
				t.Errorf("at 1920px, where every day fits, the grid still counts days out of view: %v", err)
			}

			s.Open("/plan")
			s.Submits("approve")
			s.At("Sat 10:00")
			resize(390)
			b.SignIn(t, "ada@example.com")
			b.Open(t, "/plan")
			says(tt.phone)
			b.Shot(t, "more-days-"+tt.language+"-390")
		})
	}
}

// Through a browser: a day of a Plan opened by its link loads with the grid scrolled to
// it, its column the first after the Slot column and not under it.
func TestBrowserOpensAPlansGridAtTheChosenDay(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	approvesTenDays(t, s, tenDays)

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	if err := b.SetViewportSize(1280, 900); err != nil {
		t.Fatalf("resize to 1280: %v", err)
	}
	b.Open(t, "/plan")
	link, err := b.Locator("#plan-grid thead .grid-day a").Nth(2).GetAttribute("href")
	if err != nil {
		t.Fatalf("read a later day's link: %v", err)
	}
	b.Open(t, link)
	if _, err := b.WaitForFunction(`() => document.readyState === "complete"`, nil); err != nil {
		t.Fatalf("wait for the page to load: %v", err)
	}
	// Two frames past load, so a late refit of the grid would have moved it already.
	gap, err := b.Evaluate(`() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(() => done(
		document.querySelector("#plan-grid thead .grid-chosen").getBoundingClientRect().left
		- document.querySelector("#plan-grid .grid-corner").getBoundingClientRect().right))))`)
	if err != nil {
		t.Fatalf("read where the chosen day is: %v", err)
	}
	if g, _ := gap.(float64); math.Abs(g) > 2 {
		t.Errorf("the chosen day's column starts %vpx after the Slot column, want 0", gap)
	}
	// One box round the column: its sides down every cell, a top only on its head.
	tops, err := b.Evaluate(`() => [...document.querySelectorAll("#plan-grid .grid-chosen")]
		.filter(c => / 0px 2px /.test(getComputedStyle(c).boxShadow)).length`)
	if err != nil {
		t.Fatalf("read the chosen day's rules: %v", err)
	}
	if fmt.Sprint(tops) != "1" {
		t.Errorf("%v of the chosen day's cells draw a rule along their top, want 1, its head", tops)
	}
	// The whole cell is its day's link, its foot as much as its name.
	foot, err := b.Evaluate(`() => {
		document.getElementById("plan-day").close();
		const cell = document.querySelector("#plan-grid tbody .grid-cell.grid-chosen:has(.grid-name)");
		cell.scrollIntoView({block: "center"});
		const r = cell.getBoundingClientRect();
		return document.elementFromPoint(r.left + r.width / 2, r.bottom - 3).closest("a")?.className ?? "";
	}`)
	if err != nil {
		t.Fatalf("read what a cell's foot is: %v", err)
	}
	if foot != "grid-link" {
		t.Errorf("a cell's foot is in %q, want its day's link", foot)
	}
}

// Reported changes to the current Cycle wait while the upcoming Cycle's Plan Proposal is
// pending, and its Plan page says so, in place of Plan around it.
func TestReportedChangesSayTheyWaitOnTheUpcomingCyclesPlanProposal(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	approvesTwoDays(t, s, twoDays)
	skips(s, "/plan/slots/2026-11-03/dinner/deviation")
	plansTenDays(t, s, tenDays)
	s.Sees("Status Succeeded")

	s.Open("/plan/cycles/1")
	s.Sees("Changes reported 1 reported change waits until you decide on the upcoming Cycle's Plan Proposal.")
	s.DoesNotSee("Plan around it")
}

// Through a browser: a Portion eaten back to back is a strip at its cell's foot, which
// the legend's checkbox hides, and the browser remembers it hidden on the next visit.
func TestBrowserHidesTheBackToBackStrips(t *testing.T) {
	s := tenDayKitchen(t, "ada@example.com", "English")
	approvesTwoDays(t, s, twoDays)
	plansTenDays(t, s, tenDays)
	s.Sees("Status Succeeded")

	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/plan/cycles/2")
	strip := func() string {
		t.Helper()
		got, err := b.Evaluate(`() => getComputedStyle(document.querySelector(".grid-cell.hatch-repeat")).backgroundImage`)
		if err != nil {
			t.Fatalf("read a back-to-back cell's background: %v", err)
		}
		return fmt.Sprint(got)
	}
	if strip() == "none" {
		t.Fatalf("a Portion eaten back to back shows no strip")
	}
	if err := b.GetByLabel("Show eaten back to back").Uncheck(); err != nil {
		t.Fatalf("hide the back-to-back strips: %v", err)
	}
	if got := strip(); got != "none" {
		t.Errorf("hidden, a back-to-back cell's background is %s, want none", got)
	}
	b.Open(t, "/plan/cycles/2")
	if got := strip(); got != "none" {
		t.Errorf("on the next visit a back-to-back cell's background is %s, want none", got)
	}
	b.Shot(t, "back-to-back-hidden")
}
