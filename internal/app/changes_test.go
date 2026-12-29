package app_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// fridayFromSnack is a Plan of friday from its snack: yogurt set out at the snack, and
// the Rice bowl prepared at lunch eaten at dinner again.
var fridayFromSnack = apptest.Plan{
	PrepSessions: []apptest.PrepSession{
		{At: "2026-11-06 snack", Ingredient: "yogurt", Quantity: 150, Portions: []apptest.PlannedPortion{portion("fridge", "2026-11-06 snack")}},
	},
	Portions: []apptest.PortionInSlot{{Portion: "Rice bowl, fridge", At: "2026-11-06 dinner"}},
}

// Asking for changes on Friday afternoon starts a planning Run with no Kitchen Check,
// told the Planning Note, from the first Slot not yet prepared: the snack. It is told
// what of the Plan it replaces, and the Portions the Rice bowl prepared at lunch frees to
// put in Slots again. The Plan stays as it is until a Plan Proposal is approved;
// rejecting that with a note plans again, and approving it changes the Plan from the
// snack on.
func TestAskingForChangesReplansFromTheFirstSlotNotYetPrepared(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 14:00")
	s.Counts("yogurt", "", "500", "")

	s.DraftsPlan(fridayFromSnack, "Yogurt at the snack.")
	s.Open("/plan")
	s.AsksForChanges("No lasagne at the snack.")
	s.IsAt("/runs/2")
	s.Settle()
	lastPromptHolds(t, s, []string{
		"Plan every Slot from snack on Fri 6 Nov on.",
		"<note>\nNo lasagne at the snack.\n</note>",
		": Rice bowl, fridge, each",
		": Rice bowl, freezer, each",
		"This Cycle is current: its Delivery has arrived",
		"The Cycle has a Plan, which this Plan Proposal replaces from snack on Fri 6 Nov on",
		"- snack on Fri 6 Nov: Portion 1, lasagne\n- dinner on Fri 6 Nov: Rice bowl at 1.25×, prepared at lunch on Fri 6 Nov",
	}, "breakfast on Fri 6 Nov: 150 g yogurt", "lunch on Fri 6 Nov: Rice bowl at 1.25×")

	s.Open("/plan")
	s.Sees("Plan Proposal")
	s.Sees("Yogurt at the snack.")
	s.RejectsPlanProposal("")
	s.Sees("lasagne 620 kcal · 32 g protein Snack already in the kitchen")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Dinner cooked")

	s.DraftsPlan(fridayFromSnack, "Yogurt at the snack, again.")
	s.AsksForChanges("No lasagne at the snack.")
	s.Settle()
	s.DraftsPlan(fridayFromSnack, "Yogurt at the snack, and less rice.")
	s.Open("/plan")
	s.RejectsPlanProposal("Less rice.")
	s.IsAt("/runs/4")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from snack on Fri 6 Nov on.", "<note>\nLess rice.\n</note>\n<note>\nNo lasagne at the snack.\n</note>"})

	s.Open("/plan")
	s.Sees("Yogurt at the snack, and less rice.")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Sees("yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Lunch cooked")
	s.Sees("yogurt 90 kcal · 15 g protein Snack in the fridge")
	s.Sees("Rice bowl 1.25× · 438 kcal · 9 g protein Dinner cooked")
	s.DoesNotSee("lasagne 620 kcal")
}

// Friday's breakfast, lasagne thawed the evening before, and its lunch went as planned
// when a replan from the snack replaces the lasagne planned there.
func TestAPlanProposalFromMiddayShowsWhatThePlanHadBefore(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.ApprovesPlan(friday, fridayFromTheFreezer)
	s.At("Fri 14:00")
	s.Counts("yogurt", "", "500", "")
	s.DraftsPlan(fridayFromSnack, "Yogurt at the snack.")
	s.Open("/plan")
	s.AsksForChanges("No lasagne at the snack.")
	s.Settle()

	s.Open("/plan?day=2026-11-06")
	s.Sees("Plan Proposal")
	s.Sees("Breakfast lasagne Lunch Rice bowl cooking at this Slot")
	s.Sees("Friday, November 6, from snack")
	s.Sees("lasagne 620 kcal · 32 g protein Breakfast already in the kitchen")
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch cooked")
	s.Sees("Prep Sessions Rice bowl 2 at 1×")
	s.Sees("yogurt changed 90 kcal · 15 g protein Snack in the fridge")
	s.DoesNotSee("Snack already in the kitchen")

	s.Open("/plan?day=2026-11-05")
	s.Sees("lasagne for breakfast tomorrow")
}

// A Plan Proposal from asking for changes marks what it changes of the Plan: one line in
// its band with the days, each changed Slot in the grid, and in the day panel each
// changed day, Slot and Prep Session; the rest is unmarked.
func TestAPlanProposalMarksWhatItChangesOfThePlan(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	smaller := fridayPlan
	smaller.PrepSessions = slices.Clone(fridayPlan.PrepSessions)
	smaller.PrepSessions[1].Size = 1
	s.DraftsPlan(smaller, "Smaller Rice bowls.")
	s.AsksForChanges("Smaller bowls.")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from breakfast on Fri 6 Nov on.", "- breakfast on Fri 6 Nov: 150 g yogurt, set out at breakfast on Fri 6 Nov"})

	s.Open("/plan")
	s.Sees("changed Changes from the Plan: Fri, Nov 6")
	s.Sees("Breakfast yogurt Lunch Rice bowl cooking at this Slot eaten back to back changed from the Plan Snack lasagne Dinner Rice bowl eaten back to back changed from the Plan")
	s.Sees("Friday, November 6 changed")
	s.Sees("yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.Sees("Rice bowl changed 1× · 350 kcal · 7 g protein Lunch cooked")
	s.Sees("lasagne 620 kcal · 32 g protein Snack already in the kitchen")
	s.Sees("Rice bowl changed 1× · 350 kcal · 7 g protein Dinner cooked")
	s.Sees("Rice bowl changed 3 at 1×")
	if n := strings.Count(apptest.Text(s.Page().Body), "changed"); n != 8 {
		t.Errorf("the Plan Proposal marks %d things changed, want its days, Friday's lunch and dinner in the grid, its legend, and Friday, its lunch, dinner and Rice bowl in its panel", n)
	}
}

// A Plan Proposal from asking for changes before the Delivery marks the freezer splits it
// changes of the Plan: the Delivery's day in its grid and its panel, and each split it
// names at another quantity. One naming none, where the Plan has some, says nothing goes
// to the freezer.
func TestAPlanProposalMarksTheFreezerSplitsItChanges(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayWithFreezerSplit(s)
	s.Open("/plan")
	s.Submits("approve")

	s.DraftsPlan(withFreezerSplit(fridayPlan, "chicken breast", 300), "Less chicken to freeze.")
	s.AsksForChanges("Less chicken in the freezer.")
	s.Settle()
	s.Open("/plan?day=2026-11-05")
	s.Sees("changed Changes from the Plan: Thu, Nov 5")
	s.Sees("Thu 5 Delivery Thursday, November 5 1 to the freezer changed from the Plan")
	s.Sees("Thursday, November 5 changed To the freezer at put-away chicken breast changed 300 g")
	if n := strings.Count(apptest.Text(s.Page().Body), "changed"); n != 5 {
		t.Errorf("the Plan Proposal marks %d things changed, want its days, Thursday in the grid, its legend, and Thursday and its chicken breast in its panel", n)
	}

	s.DraftsPlan(fridayPlan, "No chicken to freeze.")
	s.RejectsPlanProposal("None in the freezer.")
	s.Settle()
	s.Open("/plan?day=2026-11-05")
	s.Sees("changed Changes from the Plan: Thu, Nov 5")
	s.Sees("Thu 5 Delivery Thursday, November 5 Nothing to the freezer changed from the Plan")
	s.Sees("Thursday, November 5 changed To the freezer at put-away Nothing to the freezer")
}

// Through a browser: a Plan Proposal changes the size of every Prep Session of a Recipe,
// up to the last day's, and the Delivery's freezer splits.
func TestBrowserKeepsAPlansMarksInsideTheirCells(t *testing.T) {
	t.Parallel()
	smaller := withFreezerSplit(tenDayPlan, "chicken breast", 300)
	smaller.PrepSessions = slices.Clone(tenDayPlan.PrepSessions)
	for i := range smaller.PrepSessions {
		if smaller.PrepSessions[i].Size > 0 {
			smaller.PrepSessions[i].Size = 0.75
		}
	}
	for _, tt := range []struct {
		language, changed string
		typed             apptest.CycleFormValues
	}{
		{"English", "from the Plan", tenDays},
		{"Italiano", "rispetto al Piano", apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "10:00", DeliveryTo: "12:00", Ends: "14/11/2026"}},
	} {
		t.Run(tt.language, func(t *testing.T) {
			s := tenDayKitchen(t, "ada@example.com", tt.language)
			plansTenDays(t, s, tt.typed)
			s.Open("/plan")
			s.Submits("approve")
			s.DraftsPlan(smaller, "Smaller.")
			s.AsksForChanges("Smaller.")
			s.Settle()

			b := s.Browser(t)
			b.SignIn(t, "ada@example.com")
			for _, width := range []int{390, 1280} {
				if err := b.SetViewportSize(width, 900); err != nil {
					t.Fatalf("resize to %d: %v", width, err)
				}
				b.Open(t, "/plan")
				got, err := b.Evaluate(`async changed => {
					await document.fonts.ready;
					const grid = document.querySelector("#plan-grid");
					const says = el => el.textContent.includes(changed);
					const marks = [...grid.querySelectorAll(".grid-marks > *, .grid-day > :not(.grid-link, .sr-only), .grid-day .grid-source")];
					const wrong = marks.filter(m => {
						const mark = m.getBoundingClientRect(), cell = m.closest("td, th").getBoundingClientRect();
						return mark.left < cell.left || mark.right > cell.right;
					}).map(m => m.textContent.trim() + " sticks out of its cell");
					if (!marks.some(m => m.closest("td:last-child") && says(m))) wrong.push("the last day has no changed Slot");
					if (!marks.some(m => m.closest("th") && says(m))) wrong.push("no day's head has changed freezer splits");
					const box = document.querySelector(".plan-grid-box"), table = box.querySelector("table");
					if (box.scrollWidth > Math.max(box.clientWidth, Math.ceil(table.getBoundingClientRect().width))) wrong.push("the grid scrolls past its last day");
					return wrong.join("; ");
				}`, tt.changed)
				if err != nil {
					t.Fatalf("read the grid's marks: %v", err)
				}
				if got != "" {
					t.Errorf("at %dpx: %v", width, got)
				}
				b.Shot(t, fmt.Sprintf("changed-%s-%d", tt.language, width))
			}
		})
	}
}

// Asking for changes with an empty Planning Note is refused on its field, the sheet open,
// and starts no Run; as htmx it answers the same, and with a note lands on the Run.
func TestAskingForChangesNeedsAPlanningNote(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.AsksForChanges("  ")
	s.IsRefused()
	s.Sees("Ask for changes Close " + askHint + " Planning Note Say what to change.")
	if _, open := noteSheet(t, s.Page().Body, "Ask for changes…"); !open {
		t.Error("the refused request for changes has its sheet closed")
	}
	if page, _, _ := strings.Cut(s.Page().Body, "<dialog"); !strings.Contains(apptest.Text(page), "Say what to change.") {
		t.Error("without JS, which opens the sheet, nothing says why asking for changes was refused")
	}
	if got := len(s.Model.Requests()); got != 3 {
		t.Errorf("the model was asked %d times, want only the first Run's 3", got)
	}

	form := apptest.Form(t, s.Page().Body, "ask-for-changes")
	if got := s.HTMXPostForm(t, form.Action, form.Values); got.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(apptest.Text(got.Body), "Say what to change.") {
		t.Errorf("an empty note as htmx answers %d, want 422 saying so", got.StatusCode)
	}
	s.Model.Script(fakellm.Hang())
	form.Values.Set("note", "Smaller bowls.")
	if got := s.HTMXPostForm(t, form.Action, form.Values); got.Path != "/runs/2" {
		t.Errorf("asking for changes as htmx lands on %s, want /runs/2", got.Path)
	}
}

// askHint is what Ask for changes' sheet says it does.
const askHint = "Dandori plans the Cycle again from the next Slot, told your note. The Plan stays as it is until you approve the new Plan Proposal."

// Ask for changes is there only on a Cycle with a Plan while no Plan Proposal is pending
// and no planning Run is going, for any Cycle.
func TestAskForChangesIsAbsentWhileAnythingIsPendingOrGoing(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(friday)
	check := s.Page().Path
	s.Open("/plan")
	s.DoesNotSee("Ask for changes")
	s.DraftsPlan(fridayPlan, "Rice bowls for Friday.")
	s.Open(check)
	s.PlansCycle()
	s.Open("/plan")
	s.DoesNotSee("Ask for changes")

	s.Submits("approve")
	s.Sees("Grocery List Ask for changes…")
	s.Model.Script(fakellm.Hang())
	s.AsksForChanges("Smaller bowls.")
	s.Open("/plan")
	s.DoesNotSee("Ask for changes")
	s.Open("/runs/2")
	s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))

	s.At("Thu 20:00")
	s.OpensCycle(afterFriday)
	s.Model.Script(fakellm.Hang())
	s.StartsPlanning()
	s.Open("/plan")
	s.Sees("Cycle · Thu, Nov 5 – Fri, Nov 6")
	s.DoesNotSee("Ask for changes")
}

// While asking for changes plans the Cycle again, the Cycle page says it is being
// planned, linking to the Run; once that Run fails, it says why, links to its Trace and
// offers Plan again in place of Ask for changes, which plans again from the same Slot.
func TestTheCyclePageShowsAReplanGoingOrFailed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.Model.Script(fakellm.Hang())
	s.AsksForChanges("Smaller bowls.")
	s.Open("/plan")
	s.Sees("Grocery List Being planned See progress")
	if got := apptest.Link(t, s.Page().Body, "See progress"); got != "/runs/2" {
		t.Errorf("See progress leads to %q, want /runs/2", got)
	}
	s.Open("/runs/2")
	s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))

	s.Open("/plan")
	s.Sees("Grocery List Ask for changes…")
	s.Model.Script(fakellm.Reply("No smaller bowls."))
	s.AsksForChanges("Smaller bowls.")
	s.Settle()
	s.Open("/plan")
	s.Sees("Friday, November 6 Slots")
	s.Sees("Plan again Add a note… Planning failed: The model ended without a Plan Proposal. No smaller bowls.")
	if got := apptest.Link(t, s.Page().Body, "See its Trace"); got != "/runs/3" {
		t.Errorf("the failed Run's Trace link leads to %q, want /runs/3", got)
	}
	s.DoesNotSee("Ask for changes")

	s.Model.Script(fakellm.Reply("Still no smaller bowls."))
	s.Submits("plan-again")
	s.IsAt("/runs/4")
	s.Settle()
	lastPromptHolds(t, s, []string{"Plan every Slot from breakfast on Fri 6 Nov on.", "<note>\nSmaller bowls.\n</note>"})
}

// Asking for changes once the Delivery has arrived keeps the Plan's freezer splits: the
// Delivery is put away by them. The planner is told so, and check_plan refuses a split.
func TestAReplanAfterTheDeliveryKeepsThePlansFreezerSplits(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayWithFreezerSplit(s)
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 21:00")
	s.Counts("yogurt", "", "500", "")

	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step {
			return fakellm.CallTool("check_plan", withFreezerSplit(fridayPlan, "chicken breast", 300).Draft(t, req))
		}),
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", fridayPlan.Draft(t, req)) }),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 2}),
		fakellm.Reply("No more chicken to freeze."),
	)
	s.Open("/plan")
	s.AsksForChanges("Less chicken in the freezer.")
	s.Settle()
	lastPromptHolds(t, s, []string{"This Cycle is current", "Its Delivery is put away too, so name no freezer split."})
	s.Open(s.Page().Path)
	s.Sees("Draft 1 breaks these hard rules: - split-after-put-away: 300 g chicken breast is split to the freezer, and the Delivery is already put away")

	s.Open("/plan?day=2026-11-05")
	s.DoesNotSee("Nothing to the freezer")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
	s.Open("/plan?day=2026-11-05")
	s.Sees("To the freezer at put-away chicken breast 400 g")
}

// On the current Cycle check_plan reports a Prep Session needing more of an Ingredient
// than the kitchen will hold: no Delivery brings the rest. The yogurt delivered is
// counted eaten, which the Ledger doesn't assume yet.
func TestCheckPlanReportsMoreThanTheKitchenHoldsOnTheCurrentCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 14:00")
	s.Counts("yogurt", "", "0", "eaten at breakfast")
	s.Open("/plan")
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step {
			return fakellm.CallTool("check_plan", fridayFromSnack.Draft(t, req))
		}),
		fakellm.Reply("No yogurt."),
	)
	s.AsksForChanges("No lasagne at the snack.")
	s.Settle()
	s.Open(s.Page().Path)
	s.Sees("Draft 1 breaks these hard rules: - more-than-held: yogurt at snack on Fri 6 Nov needs 150 g yogurt, and the kitchen will hold only 0 g")
}
