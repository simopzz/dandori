package app_test

import (
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
)

// The Kitchen page tells a new kitchen how to start, and opens the Ingredients from the
// page's header.
func TestANewKitchenPageSaysHowToStart(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")

	s.Open("/kitchen")
	s.Sees("Kitchen")
	s.Sees("Nothing in your kitchen yet. Count what you have, or add an Ingredient to start.")
	s.Follows("Ingredients")
	s.IsAt("/ingredients")
	s.Sees("No Ingredients yet.")
}

// The scheduler beats every five minutes on the clock and brings every User's kitchen up
// to now, whether or not they have a page open: each one's Today shows the last beat,
// which a page opened in between leaves as it was.
func TestTheSchedulerBringsEveryUsersKitchenUpToNow(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.Invite("bob@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.DoesNotSee("Kitchen up to date")
	s.SwitchesTo("bob@example.com")
	s.ChoosesLanguage("English")

	s.At("Mon 14:05")
	s.At("Mon 14:07")
	s.Open("/")
	s.Sees("Kitchen up to date as of 2:05 pm")
	s.SwitchesTo("ada@example.com")
	s.Sees("Kitchen up to date as of 2:05 pm")

	// Past two beats at once, as a machine waking up: the step runs once, for the latest.
	s.At("Mon 14:17")
	s.Open("/")
	s.Sees("Kitchen up to date as of 2:15 pm")
}

// A beat that fails for one User still brings the others up to now, and the failure is
// logged. The User it failed for sees the last beat that didn't, with its day.
func TestABeatFailingForOneUserStillBringsTheOthersUpToNow(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.Invite("bob@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.SwitchesTo("bob@example.com")
	s.ChoosesLanguage("English")
	s.At("Mon 14:05")

	// Stands in for whatever could make Ada's beat fail: her kitchen refuses a new beat.
	s.Exec(t, `
		CREATE FUNCTION refuse_adas_beat() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
		BEGIN
			IF (SELECT email FROM "user" WHERE id = NEW.user_id) = 'ada@example.com' THEN
				RAISE EXCEPTION 'Ada''s kitchen refuses the beat';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER refuse_adas_beat BEFORE UPDATE ON kitchen FOR EACH ROW
			WHEN (NEW.beaten_at IS DISTINCT FROM OLD.beaten_at) EXECUTE FUNCTION refuse_adas_beat();`)
	s.At("Tue 14:05")

	s.Open("/")
	s.Sees("Kitchen up to date as of 2:05 pm")
	s.SwitchesTo("ada@example.com")
	s.Sees("Kitchen up to date as of Monday, November 2, 2:05 pm")
	if logged := s.Logged(); !strings.Contains(logged, "kitchen beat") || !strings.Contains(logged, "Ada's kitchen refuses the beat") {
		t.Errorf("the log doesn't record Ada's failed beat:\n%s", logged)
	}
}

// Running the step again for the moment a beat brought the kitchen to changes nothing: a
// page opened then, which runs it first, writes nothing to the kitchen and shows the beat
// as it was.
func TestBringingTheKitchenUpToNowTwiceForTheSameMomentChangesNothing(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.At("Mon 14:05")

	// Any change to the kitchen from here on fails the page that makes it.
	s.Exec(t, `
		CREATE FUNCTION refuse_a_change() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'the kitchen changed';
		END $$;
		CREATE TRIGGER refuse_a_change BEFORE UPDATE ON kitchen FOR EACH ROW
			EXECUTE FUNCTION refuse_a_change();`)
	s.Open("/")
	s.Sees("Kitchen up to date as of 2:05 pm")
}

// The Kitchen page's search finds the Stock Items and the Portion Lots whose names are
// like what was typed, each under its Storage Location: as a page, for a browser without
// htmx, and as the list htmx swaps in. Finding nothing, it says so.
func TestTheKitchenSearchFindsStockItemsAndPortionLots(t *testing.T) {
	s := kitchenWith(t, rice, peas)
	s.Counts("rice", "", "800", "")
	s.Counts("peas", "", "400", "")
	s.AddsPortions(lasagne)
	s.Open("/kitchen")
	if search := apptest.Form(t, s.Page().Body, "kitchen-search"); search.Action != "/kitchen" {
		t.Errorf("the search goes to %q, want the Kitchen page", search.Action)
	}

	s.Open("/kitchen?q=lasag")
	s.SeesInSection("Freezer", "lasagne × 3")
	s.DoesNotSeeInSection("Freezer", "peas")
	s.DoesNotSeeSection("Pantry")

	list := s.HTMXGet(t, "/kitchen/stock?q=RICE")
	if shown := apptest.Text(list.Body); shown != "Pantry rice 800 g counted at 12:00 am" {
		t.Errorf("the list searched for RICE shows %q", shown)
	}

	s.Open("/kitchen?q=salmon")
	s.Sees("Nothing in your kitchen is like salmon.")
	s.DoesNotSeeSection("Freezer")
}

// A Portion Lot's row names the next Slot one of its Portions fills, in the Slot's
// colour; one filling none has an empty key. The freezer's heading is keyed in its own.
// The Kitchen Check lists them the same.
func TestAPortionLotsRowNamesItsNextSlot(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.AddsPortions(apptest.PortionLotFormValues{Name: "chili", HowMany: "2", Location: "fridge", Kcal: "500", Protein: "30", Carbs: "40", Fat: "20"})
	approvesFriday(t, s)

	for _, path := range []string{"/kitchen", "/plan/cycles/1/check"} {
		s.Open(path)
		s.SeesInSection("Freezer", "lasagne × 3 Fri, Nov 6 · Snack")
		s.SeesInSection("Fridge", "chili × 2")
		for _, key := range []string{`class="slot-key slot-snack"`, `class="slot-key slot-none"`, `class="slot-key slot-thaw"`} {
			if !strings.Contains(s.Page().Body, key) {
				t.Errorf("%s has no %s", path, key)
			}
		}
	}
}

// The Kitchen page's search filters the list as the User types, and a move made from a
// row it found lists the kitchen again searched as it was.
func TestBrowserTheKitchenSearchFiltersAsTheUserTypes(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Counts("rice", "", "800", "")
	s.AddsPortions(lasagne)
	b := s.Browser(t)
	b.SignIn(t, "ada@example.com")
	b.Open(t, "/kitchen")
	expect := playwright.NewPlaywrightAssertions()
	stock := b.Locator("#stock")

	if err := b.GetByRole("searchbox", playwright.PageGetByRoleOptions{Name: "Search your kitchen"}).Fill("lasa"); err != nil {
		t.Fatalf("search: %v", err)
	}
	if err := expect.Locator(stock).Not().ToContainText("rice"); err != nil {
		t.Fatalf("the search doesn't filter the list: %v", err)
	}
	b.IsAt(t, "/kitchen")

	if err := stock.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "lasagne"}).Click(); err != nil {
		t.Fatalf("open lasagne: %v", err)
	}
	if err := b.Locator("#movements").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Move lasagne in the freezer"}).Click(); err != nil {
		t.Fatalf("open the move: %v", err)
	}
	move := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Move"})
	if err := move.GetByLabel("How many to move").Fill("1"); err != nil {
		t.Fatalf("say how many: %v", err)
	}
	// A click while the sheet still slides in can miss the place it aims at.
	if _, err := move.Evaluate(`(sheet) => Promise.allSettled(sheet.getAnimations().map((a) => a.finished))`, nil); err != nil {
		t.Fatalf("wait for the sheet to stop: %v", err)
	}
	if err := move.Locator("label").Filter(playwright.LocatorFilterOptions{HasText: "Fridge"}).Click(); err != nil {
		t.Fatalf("choose the fridge: %v", err)
	}
	if err := move.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Move"}).Click(); err != nil {
		t.Fatalf("move: %v", err)
	}
	b.SeesNotice(t, "Moved lasagne × 1 to the fridge.")
	fridge := stock.Locator(".section").Filter(playwright.LocatorFilterOptions{HasText: "Fridge"})
	if err := expect.Locator(fridge).ToContainText("lasagne"); err != nil {
		t.Errorf("the list isn't listed again: %v", err)
	}
	if err := expect.Locator(stock).Not().ToContainText("rice"); err != nil {
		t.Errorf("the list listed again forgets the search: %v", err)
	}
}
