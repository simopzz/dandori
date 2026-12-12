package planning

import (
	"testing"
	"time"
)

// The strip puts a time at its hour by the wall clock, on the days the clocks change too,
// so a block sits over the hour its time says.
func TestTheStripFollowsTheWallClock(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		now  time.Time
		at   time.Time
		want float64
	}{
		{"an ordinary day", time.Date(2026, 12, 4, 12, 0, 0, 0, rome), time.Date(2026, 12, 4, 20, 30, 0, 0, rome), 20.5},
		{"the clocks go back", time.Date(2026, 10, 25, 12, 0, 0, 0, rome), time.Date(2026, 10, 25, 20, 0, 0, 0, rome), 20},
		{"the clocks go forward", time.Date(2027, 3, 28, 12, 0, 0, 0, rome), time.Date(2027, 3, 28, 20, 0, 0, 0, rome), 20},
		{"the day before", time.Date(2026, 12, 4, 0, 30, 0, 0, rome), time.Date(2026, 12, 3, 23, 0, 0, 0, rome), -1},
	} {
		if got := hoursInto(tt.now, tt.at); got != tt.want {
			t.Errorf("%s: %s is %v hours into the day, want %v", tt.name, tt.at.Format("Jan 2 15:04"), got, tt.want)
		}
	}
}
