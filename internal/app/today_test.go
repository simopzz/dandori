package app_test

import (
	"cmp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// Today sets the time of the Slot now, or the next one, large, by the Profile's times of
// day, with the day's Slots on the board under it, those passed stamped assumed.
func TestTodayShowsTheSlotNowOrNext(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Fri 07:00")
	s.Open("/")
	s.Sees("Fri, Nov 6")
	s.Sees("Next · breakfast · in 1 h @ 8:00 am yogurt")

	s.At("Fri 08:00")
	s.Open("/")
	s.Sees("Now · breakfast @ 8:00 am yogurt")
	s.Sees("1:00 pm Rice bowl Lunch")
	s.Sees("5:00 pm lasagne Snack")
	s.Sees("8:00 pm Rice bowl Dinner")

	s.At("Fri 13:30")
	s.Open("/")
	s.Sees("Now · lunch @ 1:00 pm Rice bowl")
	s.Sees("8:00 am yogurt prepared, 1 eaten Breakfast assumed")

	s.At("Fri 21:00")
	s.Open("/")
	s.Sees("Now · dinner @ 8:00 pm Rice bowl")

	s.At("Fri 21:01")
	s.Open("/")
	s.Sees("Next · breakfast · tomorrow @ 8:00 am")
}

// A Plan that starts tomorrow is a Plan: the day before, Today shows its Slots and what
// to do next, not that there is no Plan yet.
func TestTodayBeforeThePlanStartsShowsTheDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	s.At("Wed 10:00")
	s.Open("/")
	s.DoesNotSee("No Plan yet")
	s.Sees("Next · lunch · in 3 h @ 1:00 pm")
	s.Sees("Order the next Delivery")
}

// Opened through a whole day, Today moves from each Slot to the next: each is now for an
// hour after its time of day, its last minute included, and the next one is next until
// then, unless a Prep Session for it starts first: then its start is next, and from it
// until its Slot's time the Slot's time is set large, being prepared.
func TestTodayThroughADay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)

	for _, step := range []struct{ at, sees string }{
		{"Fri 09:00", "Now · breakfast @ 8:00 am"},
		{"Fri 09:01", "Next · Prep Session · in 3 h 34 min @ 12:35 pm Rice bowl For lunch at 1:00 pm · 25 min"},
		{"Fri 12:35", "Now · preparing for 1:00 pm @ 1:00 pm Rice bowl"},
		{"Fri 13:00", "Now · lunch @ 1:00 pm Rice bowl"},
		{"Fri 14:01", "Next · snack · in 2 h 59 min @ 5:00 pm lasagne"},
		{"Fri 17:30", "Now · snack @ 5:00 pm"},
		{"Fri 18:30", "Next · dinner · in 1 h 30 min @ 8:00 pm"},
		{"Fri 20:00", "Now · dinner @ 8:00 pm"},
		{"Fri 23:59", "Next · breakfast · tomorrow @ 8:00 am"},
	} {
		s.At(step.at)
		s.Open("/")
		s.Sees(step.sees)
	}
}

// Today follows the Profile's times of day, not the defaults.
func TestTodayFollowsTheProfilesTimesOfDay(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/profile")
	s.SavesSlotTimes(apptest.SlotTimesFormValues{Breakfast: "07:30", Lunch: "12:30", Snack: "16:00", Dinner: "19:30"})
	approvesFriday(t, s)

	s.At("Fri 08:00")
	s.Open("/")
	s.Sees("Now · breakfast @ 7:30 am")
	s.Sees("4:00 pm lasagne Snack")

	s.At("Fri 13:30")
	s.Open("/")
	s.Sees("Now · lunch @ 12:30 pm")

	s.At("Fri 21:00")
	s.Open("/")
	s.Sees("Next · breakfast · tomorrow @ 7:30 am")
}

// Today speaks the User's Language.
func TestTodaySpeaksTheUsersLanguage(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("Italiano")

	s.At("Mon 13:30")
	s.Open("/")
	s.Sees("Ancora nessun Piano Per pianificare servono i tuoi Obiettivi. Imposta i tuoi Obiettivi Conta la tua cucina Aggiungi Ricette")
}

// From three days before the current Cycle's end date, not before, Today says to open the
// next Cycle, linking to the form opening one, until it is open.
func TestTodaySaysToOpenTheNextCycleFromThreeDaysBeforeItsEnd(t *testing.T) {
	s := plannerOf(t, "ada@example.com")
	s.OpensCycle(thursday) // ending on Sunday 15 November
	s.At("Thu 20:00")
	s.Open("/")
	s.DoesNotSee("Open the next Cycle")
	s.At("2026-11-11 23:59")
	s.Open("/")
	s.DoesNotSee("Open the next Cycle")

	s.At("2026-11-12 00:00")
	s.Open("/")
	s.Follows("Open the next Cycle")
	s.IsAt("/plan/open")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "11/15/2026", DeliveryFrom: "6pm", DeliveryTo: "8pm"})
	s.SeesNotice("Cycle opened.")
	s.Open("/")
	s.DoesNotSee("Open the next Cycle")
}

// A Plan Proposal waiting for the current Cycle takes the page's button, but opening the
// next Cycle is still offered near the current one's end.
func TestTodayOffersTheNextCycleUnderAPlanProposalWaiting(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Rice bowls for Friday.")
	s.At("Thu 20:30") // delivered, so its Cycle is current
	s.Open("/")
	s.Sees("Your Plan Proposal is ready Review it Reminders Open the next Cycle")
	s.Follows("Open the next Cycle")
	s.IsAt("/plan/open")
}

// Once the next Cycle is open, Today says how planning it stands, linking to the Cycle
// page: waiting to be planned, with its Delivery date, being planned, failed, or, led by
// it while there is no Plan, a Plan Proposal waiting, straight to the Plan Proposal.
func TestTodaySaysHowPlanningTheNextCycleStands(t *testing.T) {
	cases := []struct {
		name  string
		plans func(t *testing.T, s *apptest.Scenario)
		// sees is the row's text, link its link's when not all of it, and at where
		// it leads.
		sees, link, at string
	}{
		{"waiting to be planned", func(t *testing.T, s *apptest.Scenario) { s.OpensCycle(friday) }, "The next Cycle is waiting to be planned Delivery Thu, Nov 5", "The next Cycle is waiting to be planned", "/plan/cycles/2"},
		{"being planned", func(t *testing.T, s *apptest.Scenario) {
			s.Model.Script(fakellm.Hang())
			s.OpensCycle(friday)
			s.StartsPlanning()
		}, "The next Cycle is being planned", "", "/plan/cycles/2"},
		{"failed", func(t *testing.T, s *apptest.Scenario) {
			s.Model.Script(fakellm.Reply("No Plan today."))
			s.OpensCycle(friday)
			s.PlansCycle()
		}, "Planning the next Cycle Failed", "Planning the next Cycle", "/plan/cycles/2"},
		{"a Plan Proposal waiting", func(t *testing.T, s *apptest.Scenario) { plansFriday(s, "Rice bowls for Friday.") }, "Your Plan Proposal is ready Review it", "Review it", "/plan/cycles/2#plan-proposal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := plannerWithKitchen(t, "ada@example.com")
			s.OpensCycle(twoDays)
			s.At("Mon 20:00")
			c.plans(t, s)
			s.Open("/")
			s.Sees(c.sees)
			s.DoesNotSee("Open the next Cycle")
			link := cmp.Or(c.link, c.sees)
			if got := apptest.Link(t, s.Page().Body, link); got != c.at {
				t.Errorf("%q leads to %q, want %q", link, got, c.at)
			}
			s.Follows(link)
			s.Sees("Cycle · Thu, Nov 5 – Fri, Nov 6")
			if _, anchor, ok := strings.Cut(c.at, "#"); ok {
				if got := apptest.ElementText(t, s.Page().Body, anchor); !strings.HasPrefix(got, "Plan Proposal Waiting for you Read the planner's note Rice bowls for Friday.") {
					t.Errorf("%q lands on %q, want the Plan Proposal's Section", link, got)
				}
			}
		})
	}
}

// Once the next Cycle has a Plan, with nothing pending, Today says nothing of it.
func TestTodaySaysNothingOfAPlannedNextCycle(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(twoDays)
	s.At("Mon 20:00")
	plansFriday(s, "Rice bowls for Friday.")
	s.OpensUpcomingCycle()
	s.Submits("approve")
	s.Open("/")
	s.DoesNotSee("next Cycle")
}

// A Cycle whose Delivery arrived without a Plan is current, and Today says to plan it,
// linking to its Cycle page, then that it is being planned.
func TestTodaySaysHowPlanningTheCurrentCycleStands(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.OpensCycle(friday)
	s.At("Thu 20:00")
	s.Open("/")
	s.Follows("The current Cycle is waiting to be planned")
	s.IsAt("/plan/cycles/1")

	s.Model.Script(fakellm.Hang())
	s.Follows("Plan the Cycle")
	s.StartsPlanning()
	s.Open("/")
	s.Sees("The current Cycle is being planned")
	s.DoesNotSee("waiting to be planned")
}

// While the Targets aren't set, Today points to the Profile instead of offering to open a
// Cycle, which would be refused; once they are, it offers to.
func TestTodayPointsToTheProfileUntilTheTargetsAreSet(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	s.Open("/")
	s.DoesNotSee("Open a Cycle")
	s.Sees("Planning needs your Targets.")
	if got := apptest.Link(t, s.Page().Body, "Set your Targets"); got != "/profile#targets" {
		t.Errorf("Today's pointer leads to %q, want /profile#targets", got)
	}

	s.Open("/profile")
	s.SavesTargets(targets)
	s.Open("/")
	s.DoesNotSee("Planning needs your Targets.")
	s.Sees("No Plan yet Open a Cycle Count your kitchen Add Recipes")
	s.DoesNotSee("Set your Targets")
}

// What is already set up isn't asked for again: with the Targets, a kitchen counted and a
// Recipe, only the next step is left.
func TestTodayLeavesOutWhatIsSetUp(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.Open("/")
	s.Sees("No Plan yet Open a Cycle")
	for _, done := range []string{"Count your kitchen", "Add Recipes", "Set your Targets"} {
		s.DoesNotSee(done)
	}
}

// What awaits the User comes before what they look up: the reminders are straight after
// the board, then the put-away of Thursday's Delivery, then Thursday evening's thaw.
func TestTodaysRemindersComeBeforeThePutAwayAndWhatWasAssumed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Fri 07:00")
	s.Open("/")
	rest := apptest.Text(s.Page().Body)
	for _, next := range []string{"Today's Slots", "Reminders Open the next Cycle", "Put the Delivery away", "Since you last looked", "Kitchen up to date"} {
		_, after, ok := strings.Cut(rest, next)
		if !ok {
			t.Fatalf("Today doesn't show %q after what comes before it: %s", next, rest)
		}
		rest = after
	}
}

// Until Dandori plans, a new User's Today says there is no Plan yet, leads to the next
// step, and links each thing planning needs, named for what the User does there.
func TestANewUsersTodaySaysWhatPlanningNeedsAndLinksIt(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")

	s.Open("/")
	s.Sees("No Plan yet Planning needs your Targets. Set your Targets Count your kitchen Add Recipes")
	s.DoesNotSee("Add Recipes Set your Targets") // the button is enough
	for _, link := range []struct{ text, at string }{
		{"Count your kitchen", "/kitchen/count"},
		{"Add Recipes", "/recipes"},
		{"Set your Targets", "/profile"},
	} {
		s.Open("/")
		s.Follows(link.text)
		s.IsAt(link.at)
	}
}
