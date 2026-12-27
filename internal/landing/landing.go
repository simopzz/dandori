// Package landing is production's front page for anyone without a session: one Wednesday,
// walked through hour by hour.
package landing

import (
	"context"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// hour is a moment the page walks through, told by the clock in its bar.
type hour struct {
	day web.Message
	at  domain.TimeOfDay
}

var (
	morning     = hour{msgWednesday, 6 * 60}
	breakfast   = hour{msgWednesday, 7*60 + 30}
	lunch       = hour{msgWednesday, 12*60 + 30}
	invitation  = hour{msgWednesday, 15 * 60}
	snack       = hour{msgWednesday, 16*60 + 30}
	cooking     = hour{msgWednesday, 18*60 + 55}
	dinner      = hour{msgWednesday, 19*60 + 30}
	nextMorning = hour{msgThursday, 9 * 60}
)

func (h hour) time(ctx context.Context) string { return web.TimeOfDay(ctx, h.at) }

// picture is the static file `mise run shots` took of `name` at `width`.
func picture(ctx context.Context, name, width string) web.Picture {
	return web.PictureOf("landing/" + name + "-" + string(web.LanguageOf(ctx)) + "-" + width + ".webp")
}

// attrs are what web_landing.js reads the clock's words from.
func (h hour) attrs(ctx context.Context) templ.Attributes {
	return templ.Attributes{"data-walk-time": h.time(ctx), "data-walk-day": web.T(ctx, h.day)}
}
