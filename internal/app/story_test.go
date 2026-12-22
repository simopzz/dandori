package app_test

import (
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/story"
)

// The dev seed's story plays through the app's own forms to its "now", and every page of
// the states table answers 200 for its User.
func TestTheDevStoryPlaysAndEveryPageOfItsStatesAnswers(t *testing.T) {
	loc, err := time.LoadLocation(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	router := story.NewRouter(nil)
	h := apptest.Start(t, apptest.WithClockAt(story.Start(loc)), apptest.WithConfig(func(c *app.Config) { c.Runs.LLM = router }))
	story.InviteCast(h.Auth.FakeAuth)
	stage := story.Stage{App: h.Handler(), Clock: h.Clock, Auth: h.Auth.FakeAuth, Model: router, Settle: h.Settle}
	wall := clock.Real(loc) // how long the story takes to play, not the app's time
	began := wall.Now()
	if err := story.Play(t.Context(), stage); err != nil {
		t.Fatal(err)
	}
	if got, want := h.Clock.Now(), story.Now(loc); !got.Equal(want) {
		t.Errorf("the story left the clock at %s, want %s", got, want)
	}
	if err := story.CheckStates(t.Context(), stage); err != nil {
		t.Error(err)
	}
	t.Logf("played and checked in %s", wall.Now().Sub(began))
}
