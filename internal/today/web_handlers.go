package today

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/httpx"
)

// Handlers serve Today.
type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// assumedSinceParam is the query parameter of Today that holds since when it lists what
// Dandori assumed: `planning` links here with it, so the list keeps what it showed.
const assumedSinceParam = "since"

// Show is Today at the clock's now, listing what Dandori assumed since the moment its URL
// names, if any.
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	var since time.Time
	if seconds, err := strconv.ParseInt(r.URL.Query().Get(assumedSinceParam), 10, 64); err == nil {
		since = time.Unix(seconds, 0)
	}
	day, err := h.Service.DayViewAt(r.Context(), since, now)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load Today", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, page(now, day))
}

// ShowDeliveryPutAway is Today's put-away list alone, which Today swaps in after each
// write to the Kitchen Ledger: nothing once Today shows none.
func (h Handlers) ShowDeliveryPutAway(w http.ResponseWriter, r *http.Request) {
	p, err := h.Service.DeliveryPutAwayAt(r.Context(), h.Clock.Now())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load Today's put-away list", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, deliveryPutAwayList(p))
}
