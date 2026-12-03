package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/apptest"
)

// defaultTimes are a new User's times of day; savedTimes are the ones the tests save.
var (
	defaultTimes = apptest.SlotTimesFormValues{Breakfast: "8:00 am", Lunch: "1:00 pm", Snack: "5:00 pm", Dinner: "8:00 pm"}
	savedTimes   = apptest.SlotTimesFormValues{Breakfast: "7:30 am", Lunch: "12:30 pm", Snack: "4:00 pm", Dinner: "7:30 pm"}
)

// timesOnForm are the times of day the times-of-day form on `page` holds.
func timesOnForm(t *testing.T, page string) apptest.SlotTimesFormValues {
	t.Helper()
	f := apptest.Form(t, page, "profile-times")
	return apptest.SlotTimesFormValues{Breakfast: f.Get("breakfast"), Lunch: f.Get("lunch"), Snack: f.Get("snack"), Dinner: f.Get("dinner")}
}

// A new User's Profile shows the default times of day, as their Language writes them.
func TestANewUserHasTheDefaultTimesOfDay(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	s.Sees("Times of day")
	if got := timesOnForm(t, s.Page().Body); got != defaultTimes {
		t.Errorf("a new User's times of day are %+v, want %+v", got, defaultTimes)
	}
}

// Saved times of day, typed in either form, are shown back as the Language writes them,
// and Today's next Slot follows them.
func TestTimesOfDayAreSavedAndTodayFollowsThem(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	s.SavesSlotTimes(apptest.SlotTimesFormValues{Breakfast: "07:30", Lunch: "12.30", Snack: "4pm", Dinner: "1930"})
	s.IsAt("/profile")
	s.IsConfirmed("Profile saved.")
	if got := timesOnForm(t, s.Page().Body); got != savedTimes {
		t.Errorf("the saved times of day show %+v, want %+v", got, savedTimes)
	}
	s.Open("/profile")
	if got := timesOnForm(t, s.Page().Body); got != savedTimes {
		t.Errorf("the times of day reopened show %+v, want %+v", got, savedTimes)
	}

	s.DoesNotSee("apply from tomorrow") // with no Cycle, nothing is planned to keep
	s.At("Mon 07:00")
	s.Open("/")
	s.Sees("Next: breakfast at 7:30 am")
	s.At("Mon 14:00")
	s.Open("/")
	s.Sees("Next: snack at 4:00 pm")
}

// A time of day not after the one before it is refused on its field, saving nothing, with
// what was typed kept.
func TestATimeOfDayNotAfterTheOneBeforeIsRefusedOnItsField(t *testing.T) {
	cases := []struct {
		name   string
		change func(*apptest.SlotTimesFormValues)
		shown  string
	}{
		{"lunch at breakfast's time", func(ts *apptest.SlotTimesFormValues) { ts.Lunch = "7:30 am" }, "Lunch Must be after breakfast."},
		{"dinner before snack", func(ts *apptest.SlotTimesFormValues) { ts.Dinner = "3:00 pm" }, "Dinner Must be after snack."},
		{"not a time", func(ts *apptest.SlotTimesFormValues) { ts.Snack = "teatime" }, "Snack Type a time, like 1:00 pm or 13:00."},
		{"missing", func(ts *apptest.SlotTimesFormValues) { ts.Breakfast = "" }, "Breakfast Required."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := profileOf(t, "ada@example.com")
			typed := savedTimes
			c.change(&typed)
			s.SavesSlotTimes(typed)
			if s.Page().StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("the refused times of day answered %d, want 422", s.Page().StatusCode)
			}
			s.Sees(c.shown)
			s.IsNotConfirmed()
			if got := timesOnForm(t, s.Page().Body); got != typed {
				t.Errorf("the refused times of day hold %+v, want what was typed, %+v", got, typed)
			}
			s.Open("/profile")
			if got := timesOnForm(t, s.Page().Body); got != defaultTimes {
				t.Errorf("after a refusal the times of day are %+v, want the defaults %+v", got, defaultTimes)
			}
		})
	}
}

// Posted by htmx, the times-of-day section answers with itself: saved with a Notice, or
// refused as typed.
func TestTheTimesOfDaySectionAnswersHTMXWithItself(t *testing.T) {
	s := profileOf(t, "ada@example.com")
	form := apptest.Form(t, s.Page().Body, "profile-times")
	refusedTimes := savedTimes
	refusedTimes.Snack = "11:00 am"
	refusedTimes.Fill(form)

	refused := s.HTMXPostForm(t, form.Action, form.Values)
	if refused.StatusCode != http.StatusUnprocessableEntity || strings.Contains(refused.Body, "<html") {
		t.Fatalf("the refused times of day answered %d, want 422 and a fragment:\n%s", refused.StatusCode, refused.Body)
	}
	if got := timesOnForm(t, refused.Body); got != refusedTimes {
		t.Errorf("the refused times of day hold %+v, want %+v", got, refusedTimes)
	}
	if shown := apptest.Text(refused.Body); !strings.Contains(shown, "Must be after lunch.") {
		t.Errorf("the refused times of day show %q, want the snack refused", shown)
	}
	if notices := apptest.Notices(t, refused.Body); len(notices) > 0 {
		t.Errorf("the refused times of day confirm %q", notices)
	}

	savedTimes.Fill(form)
	saved := s.HTMXPostForm(t, form.Action, form.Values)
	if saved.StatusCode != http.StatusOK || strings.Contains(saved.Body, "<html") {
		t.Fatalf("saving the times of day answered %d, want 200 and a fragment:\n%s", saved.StatusCode, saved.Body)
	}
	if got := timesOnForm(t, saved.Body); got != savedTimes {
		t.Errorf("the saved times of day hold %+v, want %+v", got, savedTimes)
	}
	if notices := apptest.Notices(t, saved.Body); !slices.Equal(notices, []string{"Profile saved."}) {
		t.Errorf("saving the times of day confirms %q", notices)
	}
}

// timesOfDay are times of day with lunch at `lunchAt` and dinner at `dinnerAt`, and
// breakfast and the snack at their defaults.
func timesOfDay(lunchAt, dinnerAt string) apptest.SlotTimesFormValues {
	return apptest.SlotTimesFormValues{Breakfast: "8:00", Lunch: lunchAt, Snack: "17:00", Dinner: dinnerAt}
}

// Lunch moved later on the day it happened keeps today's lunch where it was: the kitchen
// isn't prepared again, and the new time is tomorrow's, when afterFriday's lunch sets out
// its yogurt at 13:30, not 13:00.
func TestLunchMovedLaterAfterItHappenedStaysPassed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	approvesFriday(t, s)
	s.At("Thu 20:00")
	approvesPlanProposal(t, s, func(t *testing.T, req agent.Request) map[string]any {
		return map[string]any{"prep_sessions": yogurtSetOut(idIn(t, req, `Ingredient (\d+): yogurt`), []string{"2026-11-07", "2026-11-08"})}
	}, func() { s.OpensCycle(afterFriday); s.PlansCycle() })
	s.At("Fri 13:05")
	s.Open("/kitchen")
	s.Sees("rice 425 g")
	s.Open("/profile")
	s.SavesSlotTimes(timesOfDay("13:30", "20:00"))

	s.At("Fri 13:35")
	s.Open("/kitchen")
	s.Sees("rice 425 g")
	s.Open("/")
	s.Sees("Now: lunch at 1:00 pm")

	yogurtMoves := "/kitchen/movements?location=fridge&ingredient=" + ingredientID(t, s, "yogurt")
	s.At("Sat 13:15")
	s.Open("/")
	s.Sees("Next: lunch at 1:30 pm")
	s.Open(yogurtMoves)
	s.DoesNotSee("Sat, Nov 7 · 1:")
	s.At("Sat 13:35")
	s.Open(yogurtMoves)
	s.Sees("Sat, Nov 7 · 1:30 pm")
}

// Dinner moved later after tonight's thaw runs no second thaw, and Today still lists what
// it thawed.
func TestDinnerMovedLaterAfterTheThawStaysPassed(t *testing.T) {
	s := kitchenWithFrozenRice(t)
	s.At("Thu 20:05")
	s.Open("/profile")
	s.SavesSlotTimes(timesOfDay("13:00", "21:00"))

	s.At("Thu 21:05")
	s.Open("/kitchen")
	s.Sees("Fridge lasagne × 1")
	s.Sees("Freezer lasagne × 2")
	s.Open("/")
	s.Sees("Out of the freezer tonight rice 175 g for lunch tomorrow lasagne for snack tomorrow")
}

// Once the User has a Cycle, the times form says new times apply from tomorrow, in
// their Language.
func TestTheTimesFormSaysNewTimesApplyFromTomorrow(t *testing.T) {
	for language, note := range map[string]string{
		"English":  "New times apply from tomorrow",
		"Italiano": "I nuovi orari valgono da domani",
	} {
		t.Run(language, func(t *testing.T) {
			s := plannerOf(t, "ada@example.com")
			s.OpensCycle(friday)
			s.IsConfirmed("Cycle opened.")
			s.Open("/profile")
			s.ChangesLanguage(language)
			s.Open("/profile")
			s.Sees(note)
		})
	}
}
