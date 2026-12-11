package app_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

const (
	fridaysLunch   = "/plan/slots/2026-11-06/lunch/deviation"
	saturdaysLunch = "/plan/slots/2026-11-07/lunch/deviation"
)

// optionFor is the value of the option of the select `name` on `page` that reads `text`.
func optionFor(t *testing.T, page, name, text string) string {
	t.Helper()
	_, after, ok := strings.Cut(page, `name="`+name+`"`)
	if !ok {
		t.Fatalf("the page has no select %q", name)
	}
	after, _, _ = strings.Cut(after, "</select>")
	for _, m := range regexp.MustCompile(`(?s)<option value="([^"]*)"[^>]*>(.*?)</option>`).FindAllStringSubmatch(after, -1) {
		if strings.TrimSpace(apptest.Text(m[2])) == text {
			return m[1]
		}
	}
	t.Fatalf("the select %q has no option %q: %s", name, text, apptest.Text(after))
	return ""
}

// Saturday's lunch swapped for the Rice bowl in the fridge takes it from Sunday's lunch,
// which reads nothing planned, so the Plan awaits a Plan Proposal; the yogurt the lunch
// was assumed to eat is held again. Removed, the bowl is back for Sunday and the yogurt
// eaten again.
func TestASwapForAPortionTakesItFromItsSlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Sat 14:00")
	s.Open(saturdaysLunch)
	s.SubmitsWith("log-swap-portion", map[string]string{"lot": optionFor(t, s.Page().Body, "lot", "Rice bowl × 1 in the fridge")})
	s.SeesNotice("Lunch on Sat, Nov 7 swapped.")
	s.Sees("Swapped for Rice bowl Lunch")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Nothing planned Lunch")
	s.Sees("1 reported change awaits a Plan Proposal")
	s.Open("/kitchen")
	s.SeesInSection("Fridge", "yogurt × 1")
	s.DoesNotSee("Fridge Rice bowl")

	s.Open(saturdaysLunch)
	s.Sees("Swapped for Rice bowl")
	s.Submits("remove-deviation")
	s.SeesNotice("Reported change removed from lunch on Sat, Nov 7.")
	s.Open(cyclePath("2026-11-08"))
	s.Sees("Rice bowl 1× · 350 kcal · 7 g protein Lunch")
	s.Open("/kitchen")
	s.Sees("Fridge Rice bowl × 1")
	s.DoesNotSee("Fridge yogurt")
}

// Friday's lunch swapped for rice eaten as it is takes it from the pantry, as Eaten in
// its Movements, and counts it toward the day; removed, the rice is back. A swap for more
// than the kitchen holds takes what there is, and never leaves it below nothing.
func TestASwapForStockItemsLeavesTheKitchenAndCounts(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Counts("yogurt", "", "5000", "")
	approvesWeekend(t, s)
	s.At("Fri 14:00")
	s.Open(fridaysLunch)
	rice := optionFor(t, s.Page().Body, "ing_0", "rice (g)")
	s.SubmitsWith("log-swap-stock", map[string]string{"ing_0": rice, "qty_0": "100"})
	s.SeesNotice("Lunch on Fri, Nov 6 swapped.")
	s.Sees("Swapped for rice Lunch")
	s.Sees("Calories, kcal 2024–2376 Average 620 under calories 880") // two yogurts of 90, 100 g rice and the Rice bowl
	s.Open("/kitchen")
	s.Follows("rice")
	s.Sees("Eaten 800 g → 700 g")

	s.Open(fridaysLunch)
	s.Submits("remove-deviation")
	s.Open("/kitchen")
	s.Follows("rice")
	s.Sees("Undone 700 g → 800 g")

	s.Open(fridaysLunch)
	s.SubmitsWith("log-swap-stock", map[string]string{"ing_0": rice, "qty_0": "5000"})
	s.Open("/kitchen")
	s.Follows("rice") // held no more, it is to count
	s.Sees("Pantry 0 g")
}

// Each swap form posts as htmx and as a plain browser: adding a line answers with the
// sheet holding one more, a Portion Lot left unpicked is refused on its field, and a swap
// on a Slot still to come is refused.
func TestSwapFormsPostAsHTMXAndPlain(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesWeekend(t, s)
	s.At("Sat 14:00")
	sheet := s.HTMXGet(t, saturdaysLunch+"/sheet").Body
	portion, stock := apptest.Form(t, sheet, "log-swap-portion"), apptest.Form(t, sheet, "log-swap-stock")

	stock.Values.Set("add", "line")
	plain := s.PostForm(t, stock.Action, stock.Values)
	for _, post := range []apptest.Response{plain, s.HTMXPostForm(t, stock.Action, stock.Values)} {
		if post.StatusCode != http.StatusOK || !strings.Contains(post.Body, `name="ing_1"`) {
			t.Errorf("adding a line answers %d without a second line: %s", post.StatusCode, apptest.Text(post.Body))
		}
	}
	if !strings.Contains(plain.Body, "<main") {
		t.Error("a plain browser adding a line isn't answered with a page")
	}

	for _, post := range []apptest.Response{s.PostForm(t, portion.Action, portion.Values), s.HTMXPostForm(t, portion.Action, portion.Values)} {
		if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "Required.") {
			t.Errorf("no Portion Lot picked answers %d %s", post.StatusCode, apptest.Text(post.Body))
		}
	}

	portion.Values.Set("lot", optionFor(t, sheet, "lot", "lasagne × 3 in the freezer"))
	if got := s.HTMXPostForm(t, portion.Action, portion.Values); got.Header.Get("HX-Trigger") != "deviation-saved, close-sheet" || !strings.Contains(got.Body, "Lunch on Sat, Nov 7 swapped.") {
		t.Errorf("htmx swapping answers %d %s", got.StatusCode, got.Body)
	}
	s.Open("/kitchen")
	s.Sees("Freezer lasagne × 2")

	ahead := strings.Replace(portion.Action, "2026-11-07", "2026-11-08", 1)
	for _, post := range []apptest.Response{s.PostForm(t, ahead, portion.Values), s.HTMXPostForm(t, ahead, portion.Values)} {
		if post.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(post.Body, "once the Slot has passed") {
			t.Errorf("a swap ahead answers %d %s", post.StatusCode, apptest.Text(post.Body))
		}
	}
}
