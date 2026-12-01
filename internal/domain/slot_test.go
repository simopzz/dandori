package domain_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

var rome = mustZone("Europe/Rome")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// at is a moment of Monday 2 November 2026, or the `day` given, in Rome.
func at(day int, hm string) time.Time {
	t, err := time.Parse("15:04", hm)
	if err != nil {
		panic(err)
	}
	return time.Date(2026, time.November, day, t.Hour(), t.Minute(), t.Second(), 0, rome)
}

func slot(day int, kind domain.SlotKind) domain.Slot {
	return domain.Slot{On: time.Date(2026, time.November, day, 0, 0, 0, 0, rome), Kind: kind}
}

// A Slot kind is now from its time of day up to and including an hour after; otherwise
// the next one is next, past dinner tomorrow's breakfast. The day's later Slots follow.
func TestTodayIsTheSlotNowOrNext(t *testing.T) {
	late := domain.SlotTimes{domain.Breakfast: 9 * 60, domain.Lunch: 13 * 60, domain.Snack: 17 * 60, domain.Dinner: 23*60 + 30}
	tests := []struct {
		name                string
		at                  time.Time
		times               domain.SlotTimes
		wantFirst           domain.Slot
		wantFirstHasStarted bool
		wantLater           []domain.SlotKind
	}{
		{"before breakfast", at(2, "06:30"), domain.DefaultSlotTimes, slot(2, domain.Breakfast), false, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"just after midnight", at(2, "00:00"), domain.DefaultSlotTimes, slot(2, domain.Breakfast), false, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"at breakfast's time", at(2, "08:00"), domain.DefaultSlotTimes, slot(2, domain.Breakfast), true, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"an hour after breakfast's time", at(2, "09:00"), domain.DefaultSlotTimes, slot(2, domain.Breakfast), true, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"seconds into the hour's last minute", at(2, "09:00").Add(59 * time.Second), domain.DefaultSlotTimes, slot(2, domain.Breakfast), true, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"past breakfast's hour", at(2, "09:01"), domain.DefaultSlotTimes, slot(2, domain.Lunch), false, []domain.SlotKind{domain.Snack, domain.Dinner}},
		{"during lunch", at(2, "13:30"), domain.DefaultSlotTimes, slot(2, domain.Lunch), true, []domain.SlotKind{domain.Snack, domain.Dinner}},
		{"during dinner", at(2, "21:00"), domain.DefaultSlotTimes, slot(2, domain.Dinner), true, nil},
		{"past dinner's hour", at(2, "21:01"), domain.DefaultSlotTimes, slot(3, domain.Breakfast), false, nil},
		{"before midnight", at(2, "23:59"), domain.DefaultSlotTimes, slot(3, domain.Breakfast), false, nil},
		{"by the Profile's times", at(2, "08:30"), late, slot(2, domain.Breakfast), false, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"a dinner running past midnight", at(3, "00:15"), late, slot(2, domain.Dinner), true, []domain.SlotKind{domain.Breakfast, domain.Lunch, domain.Snack, domain.Dinner}},
		{"once it has run past midnight", at(3, "00:31"), late, slot(3, domain.Breakfast), false, []domain.SlotKind{domain.Lunch, domain.Snack, domain.Dinner}},
		{"a time of day closer than an hour to the next", at(2, "13:40"), domain.SlotTimes{domain.Breakfast: 8 * 60, domain.Lunch: 13 * 60, domain.Snack: 13*60 + 30, domain.Dinner: 20 * 60}, slot(2, domain.Snack), true, []domain.SlotKind{domain.Dinner}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.DaySlotsAt(tt.at, tt.times)
			if !got.First.On.Equal(tt.wantFirst.On) || got.First.Kind != tt.wantFirst.Kind || got.FirstHasStarted != tt.wantFirstHasStarted {
				t.Errorf("DaySlotsAt(%s) first = %s on %s, started %v; want %s on %s, started %v", tt.at.Format("Jan 2 15:04:05"),
					got.First.Kind, got.First.On.Format(time.DateOnly), got.FirstHasStarted, tt.wantFirst.Kind, tt.wantFirst.On.Format(time.DateOnly), tt.wantFirstHasStarted)
			}
			var later []domain.SlotKind
			for _, s := range got.Later {
				if !s.On.Equal(at(tt.at.Day(), "00:00")) {
					t.Errorf("DaySlotsAt(%s) has a later Slot on %s, not today", tt.at.Format("Jan 2 15:04"), s.On.Format(time.DateOnly))
				}
				later = append(later, s.Kind)
			}
			if !slices.Equal(later, tt.wantLater) {
				t.Errorf("DaySlotsAt(%s) later = %v, want %v", tt.at.Format("Jan 2 15:04"), later, tt.wantLater)
			}
		})
	}
}

// A Slot's time of day is on the wall clock, on a day the clocks go back as on any other.
func TestASlotIsAtItsTimeOfDayOnTheWallClock(t *testing.T) {
	// Sunday 25 October 2026: Rome's clocks go back at 03:00.
	got := domain.DaySlotsAt(time.Date(2026, time.October, 25, 8, 30, 0, 0, rome), domain.DefaultSlotTimes)
	if got.First.Kind != domain.Breakfast || !got.FirstHasStarted {
		t.Errorf("at 08:30 on the day the clocks go back, first = %s, started %v; want breakfast, started", got.First.Kind, got.FirstHasStarted)
	}
}

// lunchLater are the default times of day with lunch at 13:30.
var lunchLater = domain.SlotTimes{domain.Breakfast: 8 * 60, domain.Lunch: 13*60 + 30, domain.Snack: 17 * 60, domain.Dinner: 20 * 60}

// A change of the times of day saved on the 6th takes effect on the 7th: a Slot of the
// 6th keeps the time it had, before the change and after.
func TestNewTimesOfDayTakeEffectTheNextDay(t *testing.T) {
	change := domain.SlotTimesChange{Before: domain.DefaultSlotTimes, After: lunchLater, From: slot(7, domain.Lunch).On}
	tests := []struct {
		name string
		s    domain.Slot
		want time.Time
	}{
		{"the day of the change", slot(6, domain.Lunch), at(6, "13:00")},
		{"the day after", slot(7, domain.Lunch), at(7, "13:30")},
		{"days after", slot(20, domain.Lunch), at(20, "13:30")},
	}
	for _, tt := range tests {
		if got := tt.s.At(change); !got.Equal(tt.want) {
			t.Errorf("%s: lunch at %s, want %s", tt.name, got.Format("Jan 2 15:04"), tt.want.Format("Jan 2 15:04"))
		}
	}
	if got := slot(6, domain.Lunch).At(domain.SlotTimesChange{After: lunchLater}); !got.Equal(at(6, "13:30")) {
		t.Errorf("times never changed: lunch at %s, want 13:30", got.Format("15:04"))
	}
}

// Slot times are read in either form, each kind's time after the one before's, with the
// problem on the later field; a field that isn't a time skips the order check against it.
func TestParseSlotTimes(t *testing.T) {
	got, problems := domain.ParseSlotTimes(map[string]string{"breakfast": "7:30 am", "lunch": "12:30", "snack": "4pm", "dinner": "1930"})
	want := domain.SlotTimes{domain.Breakfast: 7*60 + 30, domain.Lunch: 12*60 + 30, domain.Snack: 16 * 60, domain.Dinner: 19*60 + 30}
	if !maps.Equal(got, want) || len(problems) != 0 {
		t.Errorf("ParseSlotTimes = %v, %v; want %v and no problems", got, problems, want)
	}

	cases := []struct {
		name                            string
		breakfast, lunch, snack, dinner string
		want                            map[string]domain.Problem
	}{
		{"lunch at breakfast's time", "08:00", "08:00", "17:00", "20:00", map[string]domain.Problem{"lunch": domain.NotAfterTheOneBefore}},
		{"dinner before snack", "08:00", "13:00", "17:00", "16:00", map[string]domain.Problem{"dinner": domain.NotAfterTheOneBefore}},
		{"dinner past midnight", "08:00", "13:00", "17:00", "00:30", map[string]domain.Problem{"dinner": domain.NotAfterTheOneBefore}},
		{"breakfast last", "21:00", "13:00", "17:00", "20:00", map[string]domain.Problem{"lunch": domain.NotAfterTheOneBefore}},
		{"two out of order", "08:00", "07:00", "06:00", "20:00", map[string]domain.Problem{"lunch": domain.NotAfterTheOneBefore, "snack": domain.NotAfterTheOneBefore}},
		{"missing", "", "13:00", "17:00", "20:00", map[string]domain.Problem{"breakfast": domain.Required}},
		{"not a time beside one out of order", "08:00", "noon", "07:00", "20:00", map[string]domain.Problem{"lunch": domain.NotATime}},
	}
	for _, c := range cases {
		_, problems := domain.ParseSlotTimes(map[string]string{"breakfast": c.breakfast, "lunch": c.lunch, "snack": c.snack, "dinner": c.dinner})
		if !maps.Equal(problems, c.want) {
			t.Errorf("ParseSlotTimes with %s: problems %v; want %v", c.name, problems, c.want)
		}
	}
}
