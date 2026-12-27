// Package landing is production's front page for anyone without a session: one Wednesday,
// walked through hour by hour.
package landing

import (
	"context"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// moment is one the page walks through, told by the clock in its bar.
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
	dinner      = moment{msgWednesday, 19*60 + 30}
	nextMorning = moment{msgThursday, 9 * 60}
)

func (m moment) time(ctx context.Context) string { return web.TimeOfDay(ctx, m.at) }

// picture is the static file `mise run shots` took of `name` at `width`.
func picture(ctx context.Context, name, width string) web.Picture {
	return web.PictureOf("landing/" + name + "-" + string(web.LanguageOf(ctx)) + "-" + width + ".webp")
}

// attrs are what web_landing.js reads the clock's words from.
func (m moment) attrs(ctx context.Context) templ.Attributes {
	return templ.Attributes{"data-walk-time": m.time(ctx), "data-walk-day": web.T(ctx, m.day)}
}
