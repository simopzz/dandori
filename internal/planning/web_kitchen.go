package planning

import (
	"net/http"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/web"
)

// CountPortions answers as kitchen.Handlers.AnswerPortionCount does, its Notice saying
// what of planning it ended.
func (h Handlers) CountPortions(w http.ResponseWriter, r *http.Request) {
	key, ok := kitchen.AskedLotKey(w, r, r.PostFormValue("portion"), r.PostFormValue("location"))
	if !ok {
		return
	}
	rec, ended, err := h.Service.CountPortions(r.Context(), key, r.PostFormValue("stated"), r.PostFormValue("note"))
	h.kitchenPages().AnswerPortionCount(w, r, key, rec, err, endedText(r, ended))
}

func (h Handlers) MovePortions(w http.ResponseWriter, r *http.Request) {
	key, ok := kitchen.AskedLotKey(w, r, r.PostFormValue("portion"), r.PostFormValue("location"))
	if !ok {
		return
	}
	to := domain.StorageLocation(r.PostFormValue("to"))
	rec, ended, err := h.Service.MovePortions(r.Context(), key, to, r.PostFormValue("quantity"), r.PostFormValue("note"))
	h.kitchenPages().AnswerPortionMove(w, r, key, rec, err, endedText(r, ended))
}

func endedText(r *http.Request, ended EndedPlanning) string {
	if m, ok := endedPlanningMessages[ended]; ok {
		return " " + web.T(r.Context(), m)
	}
	return ""
}
