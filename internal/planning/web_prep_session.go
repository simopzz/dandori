package planning

import (
	"errors"
	"net/http"

	"github.com/simopzz/dandori/internal/httpx"
)

// ShowPrepSession is for a browser without htmx.
func (h Handlers) ShowPrepSession(w http.ResponseWriter, r *http.Request) {
	h.showPrepSession(w, r, false)
}

func (h Handlers) ShowPrepSessionSheet(w http.ResponseWriter, r *http.Request) {
	h.showPrepSession(w, r, true)
}

func (h Handlers) showPrepSession(w http.ResponseWriter, r *http.Request, sheet bool) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	now := h.Clock.Now()
	v, err := h.Service.PrepSession(r.Context(), id, now)
	switch {
	case errors.Is(err, ErrNoPrepSession):
		http.NotFound(w, r)
		return
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a Prep Session", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, prepSessionSheetBody(v, originOf(r)))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, prepSessionPage(now, v, originOf(r)))
}
