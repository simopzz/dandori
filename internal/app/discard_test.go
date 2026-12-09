package app_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// Discarding a spare Portion takes it from the kitchen, as Discarded in its Portion Lot's
// Movements, and awaits no Plan Proposal. Undo on its Notice gives it back.
func TestDiscardingASparePortionAwaitsNoPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Fri 10:00")
	s.Discards("Discard lasagne in the freezer", "2", "freezer burn")
	s.SeesNotice("Discarded lasagne × 2.")
	s.IsAt("/kitchen")
	s.Sees("Freezer lasagne × 1")
	s.Follows("lasagne")
	s.Sees("Discarded 3 → 1")
	s.Sees("freezer burn")
	s.Open(cyclePath("2026-11-06"))
	s.DoesNotSee("awaits a Plan Proposal")

	s.Discards("Discard lasagne in the freezer", "1", "")
	s.UndoesFromNotice()
	s.SeesNotice("Discard of lasagne removed.")
	s.Open("/kitchen")
	s.Sees("Freezer lasagne × 1")
	s.Follows("lasagne")
	s.Sees("Undone 0 → 1")
}

// Discarding the Portion the Plan puts in a Slot still to come empties that Slot and
// awaits a Plan Proposal. Removed from its Movement's sheet, the Slot has it back and
// nothing awaits.
func TestDiscardingASlottedPortionAwaitsAPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Sat 10:00")
	query := s.LinkQuery("Discard Rice bowl in the fridge")
	s.Discards("Discard Rice bowl in the fridge", "1", "")
	s.SeesNotice("Discarded Rice bowl × 1.")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Lunch")
	s.Sees("1 reported change awaits a Plan Proposal")
	s.Open("/")
	s.Sees("1 reported change awaits a Plan Proposal")

	s.Open("/kitchen/portions/movements?" + query) // emptied, the Lot is listed no more
	s.Sees("Discarded 1 → 0")
	s.Follows("The discard")
	s.Sees("Discarded Rice bowl × 1")
	s.Submits("remove-discard")
	s.SeesNotice("Discard of Rice bowl removed.")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch")
	s.DoesNotSee("awaits a Plan Proposal")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")
}

// Discarding what the upcoming Plan puts in a Slot leaves that Plan needing a new Plan
// Proposal, the current one relying on nothing.
func TestDiscardingAPortionTheUpcomingPlanPutsInASlotMarksIt(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 19:00")
	approvesPlanProposal(t, s, afterWeekendDraftPlan, func() { s.OpensCycle(afterWeekend); s.PlansCycle() })
	s.Open("/")
	s.Sees("Order the next Delivery")

	s.Discards("Discard lasagne in the freezer", "3", "")
	s.Open("/")
	s.Sees("What carries over changed: plan the next Cycle again")
	s.DoesNotSee("awaits a Plan Proposal")
	s.Open("/plan/cycles/2")
	s.Sees("What carries over into this Cycle has changed since it was planned. Plan it again.")
}

// A discard replaces the Plan Proposal waiting, which names it.
func TestADiscardReplacesThePendingPlanProposal(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(t, s, "Rice bowls for Friday.")
	s.Discards("Discard lasagne in the freezer", "1", "")
	s.SeesNotice("Discarded lasagne × 1. The Plan Proposal waiting for you was replaced.")
	s.Open("/runs/1")
	s.Sees("Its Plan Proposal was replaced by discarding lasagne.")
}

// The discard form posts as htmx and as a plain browser: how many left blank, or more
// than the Lot holds, is refused on its field; a discard answers htmx with the Notice and
// what the page lists again.
func TestTheDiscardFormPostsAsHTMXAndPlain(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	query := s.LinkQuery("Discard lasagne in the freezer")
	sheet := s.HTMXGet(t, "/kitchen/portions/discard/sheet?"+query).Body
	form := apptest.Form(t, sheet, "discard-form")
	for typed, says := range map[string]string{"": "Say how many to discard.", "4": "This Portion Lot holds 3."} {
		form.Values.Set("quantity", typed)
		for _, post := range []apptest.Response{s.PostForm(t, form.Action, form.Values), s.HTMXPostForm(t, form.Action, form.Values)} {
			if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, says) {
				t.Errorf("discarding %q answers %d %s", typed, post.StatusCode, apptest.Text(post.Body))
			}
		}
	}
	form.Values.Set("quantity", "1")
	got := s.HTMXPostForm(t, form.Action, form.Values)
	if got.Header.Get("HX-Trigger") != "movement-saved, deviation-saved, close-sheet" || !strings.Contains(got.Body, "Discarded lasagne × 1.") {
		t.Errorf("htmx discarding answers %d %q %s", got.StatusCode, got.Header.Get("HX-Trigger"), got.Body)
	}
	s.Open("/kitchen")
	s.Sees("Freezer lasagne × 2")

	remove := apptest.Form(t, s.HTMXGet(t, "/kitchen/discards/1/sheet").Body, "remove-discard")
	got = s.HTMXPostForm(t, remove.Action, remove.Values)
	if got.Header.Get("HX-Trigger") != "movement-saved, deviation-saved, close-sheet" || !strings.Contains(got.Body, "Discard of lasagne removed.") {
		t.Errorf("htmx removing answers %d %q %s", got.StatusCode, got.Header.Get("HX-Trigger"), got.Body)
	}
	for _, post := range []apptest.Response{s.PostForm(t, remove.Action, remove.Values), s.HTMXPostForm(t, remove.Action, remove.Values)} {
		if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "This discard was removed.") {
			t.Errorf("removing it again answers %d %s", post.StatusCode, apptest.Text(post.Body))
		}
	}
	s.Open("/kitchen")
	s.Sees("Freezer lasagne × 3")
}

// A discard is removed for seven days after it, then refused, with a reason.
func TestADiscardOlderThanSevenDaysIsntRemoved(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Discards("Discard lasagne in the freezer", "1", "")
	s.At("2026-11-10 10:00")
	s.OpensKitchenRowWith("Count lasagne in the freezer")
	s.Follows("The discard")
	s.DoesNotSee("Remove")
	s.Sees("This discard is more than seven days old: it can no longer be removed.")
	if got := s.PostForm(t, "/kitchen/discards/1/remove", nil); got.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("removing a discard too old = %d, want %d", got.StatusCode, http.StatusUnprocessableEntity)
	}
}
