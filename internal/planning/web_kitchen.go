package planning

import (
	"net/http"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// CountPortions saves a Count of the Portion Lot posted, as the Kitchen page's Count
// sheet posts it, and answers as kitchen.Handlers.AnswerPortionCount does, its Notice
// saying what of planning it ended.
func (h Handlers) CountPortions(w http.ResponseWriter, r *http.Request) {
	key, ok := askedLot(r.PostFormValue("portion"), r.PostFormValue("location"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	rec, ended, err := h.Service.CountPortions(r.Context(), key, r.PostFormValue("stated"), r.PostFormValue("note"))
	h.kitchenPages().AnswerPortionCount(w, r, key, rec, err, endedText(r, ended))
}

// MovePortions saves a move of the Portion Lot posted, answering as CountPortions does.
func (h Handlers) MovePortions(w http.ResponseWriter, r *http.Request) {
	key, ok := askedLot(r.PostFormValue("portion"), r.PostFormValue("location"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	to := domain.StorageLocation(r.PostFormValue("to"))
	rec, ended, err := h.Service.MovePortions(r.Context(), key, to, r.PostFormValue("quantity"), r.PostFormValue("note"))
	h.kitchenPages().AnswerPortionMove(w, r, key, rec, err, endedText(r, ended))
}

// endedText is what a Notice adds, after what was saved, to say `ended`: "" for nothing.
func endedText(r *http.Request, ended EndedPlanning) string {
	if m, ok := endedPlanningMessages[ended]; ok {
		return " " + web.T(r.Context(), m)
	}
	return ""
}
