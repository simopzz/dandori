package today

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/httpx"
)

type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// assumedSinceParam is the query parameter of Today that holds since when it lists what
// Dandori assumed: `planning` links here with it, so the list keeps what it showed.
const assumedSinceParam = "since"

// renderedParam is when the page refreshing itself was rendered: Today asks for itself
// with it, and only then (refreshURL). Such a refresh is no visit.
const renderedParam = "rendered"

// Show lists what Dandori assumed since the moment its URL names, if any. A refresh of a
// page rendered less than a minute ago, the same day, answers nothing to swap.
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	since, _ := unixParam(r, assumedSinceParam)
	rendered, refresh := unixParam(r, renderedParam)
	if refresh && now.Sub(rendered) < time.Minute && sameDay(rendered.In(now.Location()), now) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	day, err := h.Service.DayViewAt(r.Context(), since, now, !refresh)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load Today", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, page(now, day))
}

func unixParam(r *http.Request, name string) (time.Time, bool) {
	seconds, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0), true
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// ShowDeliveryPutAway is nothing once Today shows none.
func (h Handlers) ShowDeliveryPutAway(w http.ResponseWriter, r *http.Request) {
	p, err := h.Service.DeliveryPutAwayAt(r.Context(), h.Clock.Now())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load Today's put-away list", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, deliveryPutAwayList(p))
}
