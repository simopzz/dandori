package devmode

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/simopzz/dandori/internal/agent"
)

// FromEnv is the dev mode the environment `getenv` reads asks for, in `loc`, its clock
// beating every `beatInterval`; nil for none:
//
//   - DANDORI_DEV_NOW alone runs on a manual clock at that time, inviting the emails
//     DANDORI_DEV_USERS lists;
//   - DANDORI_DEV_SEED=story runs from the story's start, invites its cast and plays it
//     once serving, and is refused beside DANDORI_DEV_NOW, as it sets its own time;
//   - with DANDORI_DEV_KEEP too, it resumes a story already played, at DANDORI_DEV_NOW,
//     without playing it again.
func FromEnv(getenv func(string) string, loc *time.Location, beatInterval time.Duration) (*Dev, error) {
	raw, seed, keep := getenv("DANDORI_DEV_NOW"), getenv("DANDORI_DEV_SEED"), getenv("DANDORI_DEV_KEEP") != ""
	var at time.Time
	switch {
	case seed != "" && seed != "story":
		return nil, fmt.Errorf("DANDORI_DEV_SEED: %q is no seed; the one seed is story", seed)
	case seed == "story" && !keep && raw != "":
		return nil, errors.New("DANDORI_DEV_SEED=story sets its own time: unset DANDORI_DEV_NOW")
	case seed == "story" && !keep:
		at = StoryStart(loc)
	case seed == "story" && raw == "":
		return nil, errors.New("DANDORI_DEV_KEEP resumes the story at DANDORI_DEV_NOW: set it")
	case raw == "":
		return nil, nil
	default:
		var err error
		if at, err = ParseDevTime(raw, loc); err != nil {
			return nil, fmt.Errorf("DANDORI_DEV_NOW: %w", err)
		}
	}
	dev, err := New(at, beatInterval, getenv("DANDORI_DEV_USERS"))
	if err != nil {
		return nil, err
	}
	dev.invitesCast = seed == "story"
	dev.playsStory = dev.invitesCast && !keep
	return dev, nil
}

// Route is the model the app's Runs ask in dev mode: the turns the story queued for a
// User answer first, and `configured` the rest.
func (d *Dev) Route(configured agent.LLM) agent.LLM {
	d.model = NewRouter(configured)
	return d.model
}

// PlaysStory is whether the dev server plays the story once serving.
func (d *Dev) PlaysStory() bool { return d.playsStory }

// SeedStory plays the story in the background on `app`, the handler without the dev
// routes, when the environment asked for it, and logs to `log` when it is seeded or
// failed. `settle` waits for every Run going to end, and `reader` reads the recipes the
// story pastes. Call it once serving, after Route: the story signs its cast in through
// the fake Auth the server serves.
func (d *Dev) SeedStory(ctx context.Context, app http.Handler, settle func(), reader agent.LLM, log *slog.Logger) {
	if !d.playsStory {
		return
	}
	go func() {
		stage := Stage{App: app, Clock: d.Clock, Auth: d.Auth, Model: d.model, Reader: reader, Settle: settle}
		if err := PlayStory(ctx, stage); err != nil {
			log.Error("the dev story failed", "err", err)
			return
		}
		log.Info("the dev story is seeded", "now", d.Clock.Now())
	}()
}
