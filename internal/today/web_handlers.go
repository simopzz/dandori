package today

import (
	"log/slog"
	"net/http"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/planning"
)

// Handlers serve Today.
type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// Show is Today at the clock's now, listing what Dandori assumed since the moment its URL
// names, if any (planning.TodayURL).
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	day, err := h.Service.DayViewAt(r.Context(), planning.AssumedSinceOf(r), now)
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
