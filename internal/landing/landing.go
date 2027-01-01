// Package landing is the landing page, for anyone without a session: one Wednesday,
// walked through hour by hour.
package landing

import (
	"context"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

type moment struct {
	day web.Message
	at  domain.TimeOfDay
}

var (
	morning     = moment{msgWednesday, 6 * 60}
	breakfast   = moment{msgWednesday, 7*60 + 30}
	lunch       = moment{msgWednesday, 12*60 + 30}
	invitation  = moment{msgWednesday, 15 * 60}
	snack       = moment{msgWednesday, 16*60 + 30}
	cooking     = moment{msgWednesday, 18*60 + 55}
	videoStart  = moment{msgWednesday, 18 * 60}
	dinner      = moment{msgWednesday, 19*60 + 30}
	nextMorning = moment{msgThursday, 9 * 60}
	nextLunch   = moment{msgThursday, 12*60 + 30}
)

func (m moment) time(ctx context.Context) string { return web.TimeOfDay(ctx, m.at) }

func (m moment) dayAndTime(ctx context.Context) string { return web.T(ctx, m.day) + ", " + m.time(ctx) }

// videoCommit names the recording the page plays, which `mise run upload-video` must have
// put in the bucket first. Named here, it rolls back with the page.
const videoCommit = "7bc0b5b"

func videoURL(width string) string {
	return "https://media.dandori.simopzz.com/dandori-" + videoCommit + "-" + width + ".mp4"
}

// picture is the static file `mise run shots` took of `name` at `width`.
func picture(ctx context.Context, name, width string) web.Picture {
	return web.PictureOf("landing/" + name + "-" + string(web.LanguageOf(ctx)) + "-" + width + ".webp")
}

// attrs are what web_landing.js reads the clock's words from.
func (m moment) attrs(ctx context.Context) templ.Attributes {
	return templ.Attributes{"data-walk-time": m.time(ctx), "data-walk-day": web.T(ctx, m.day)}
}
