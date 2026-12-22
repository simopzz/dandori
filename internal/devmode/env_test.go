package devmode_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/story"
)

// The environment picks the dev mode: none, a manual clock at DANDORI_DEV_NOW, or the
// story, played from its start or resumed where it was kept; the story is refused beside
// a time of its own, and a resumed one needs to know where.
func TestTheEnvironmentPicksTheDevMode(t *testing.T) {
	loc := time.UTC
	for _, c := range []struct {
		name               string
		env                map[string]string
		none               bool
		refused            string
		at                 time.Time
		invitesCast, plays bool
	}{
		{name: "nothing set", env: map[string]string{}, none: true},
		{name: "a time", env: map[string]string{"DANDORI_DEV_NOW": "2026-12-01T10:00"}, at: time.Date(2026, 12, 1, 10, 0, 0, 0, loc)},
		{name: "the story", env: map[string]string{"DANDORI_DEV_SEED": "story"}, at: story.Start(loc), invitesCast: true, plays: true},
		{
			name: "the story resumed",
			env:  map[string]string{"DANDORI_DEV_SEED": "story", "DANDORI_DEV_KEEP": "1", "DANDORI_DEV_NOW": "2026-11-26T09:00"},
			at:   time.Date(2026, 11, 26, 9, 0, 0, 0, loc), invitesCast: true,
		},
		{name: "the story beside a time", env: map[string]string{"DANDORI_DEV_SEED": "story", "DANDORI_DEV_NOW": "2026-12-01T10:00"}, refused: "unset DANDORI_DEV_NOW"},
		{name: "the story resumed nowhere", env: map[string]string{"DANDORI_DEV_SEED": "story", "DANDORI_DEV_KEEP": "1"}, refused: "set it"},
		{name: "another seed", env: map[string]string{"DANDORI_DEV_SEED": "empty"}, refused: "the one seed is story"},
		{name: "a time that isn't one", env: map[string]string{"DANDORI_DEV_NOW": "tomorrow"}, refused: "DANDORI_DEV_NOW"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dev, err := devmode.FromEnv(func(k string) string { return c.env[k] }, loc, 5*time.Minute)
			switch {
			case c.refused != "":
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Fatalf("err = %v, want one saying %q", err, c.refused)
				}
				return
			case err != nil:
				t.Fatal(err)
			case c.none:
				if dev != nil {
					t.Fatal("a dev mode, with nothing set")
				}
				return
			}
			dev.Start("http://127.0.0.1:8080")
			dev.Wake()
			if got := dev.Clock.Now(); !got.Equal(c.at) {
				t.Errorf("the clock stands at %s, want %s", got, c.at)
			}
			if got := slices.Contains(dev.Auth.Invitees(), story.Regular.Email); got != c.invitesCast {
				t.Errorf("the cast invited: %v, want %v", got, c.invitesCast)
			}
			if got := dev.PlaysStory(); got != c.plays {
				t.Errorf("plays the story: %v, want %v", got, c.plays)
			}
		})
	}
}
