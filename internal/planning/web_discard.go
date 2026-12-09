package planning

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/web"
)

// Why a discard is refused.
const (
	refusedDiscard        httpx.Refusal = "discard refused"
	refusedDiscardTooOld  httpx.Refusal = "the discard is too old"
	refusedDiscardRemoved httpx.Refusal = "the discard was removed"
)

// discardSaved is what an answer to a discard logged or removed triggers: the page lists
// the kitchen and the Plan again, and the sheet closes.
const discardSaved = kitchen.MovementSaved + ", " + DeviationSaved + ", " + web.CloseSheet

// askedLot is the Portion Lot `portion` and `location` name; `ok` is false when they
// name none.
func askedLot(portion, location string) (_ domain.LotKey, ok bool) {
	id, err := strconv.ParseInt(portion, 10, 64)
	key := domain.LotKey{PortionID: id, Location: domain.StorageLocation(location)}
	return key, err == nil && id > 0 && slices.Contains(domain.StorageLocations, key.Location)
}

// ShowDiscardForm is the form discarding from the Portion Lot the query asks for, as a
// page of its own, for a browser without htmx.
func (h Handlers) ShowDiscardForm(w http.ResponseWriter, r *http.Request) {
	h.showDiscardForm(w, r, false)
}

// ShowDiscardFormSheet is ShowDiscardForm as the discard sheet's body.
func (h Handlers) ShowDiscardFormSheet(w http.ResponseWriter, r *http.Request) {
	h.showDiscardForm(w, r, true)
}

// showDiscardForm answers with the form discarding from the Portion Lot the query asks
// for: as the sheet's body when `sheet`, else as a page; 404 for no such Lot.
func (h Handlers) showDiscardForm(w http.ResponseWriter, r *http.Request, sheet bool) {
	f, ok := h.discardFormOf(w, r, r.URL.Query().Get("portion"), r.URL.Query().Get("location"))
	if !ok {
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, discardFormSheetBody(f))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, discardFormPage(h.Clock.Now(), f))
}

// discardFormOf is the form discarding from the Portion Lot `portion` and `location`
// name, as the kitchen holds it now. With no such Lot, or on a failure, it answers `r`
// itself and `ok` is false.
func (h Handlers) discardFormOf(w http.ResponseWriter, r *http.Request, portion, location string) (f discardForm, ok bool) {
	key, ok := askedLot(portion, location)
	if !ok {
		http.NotFound(w, r)
		return f, false
	}
	lot, err := h.Kitchen.PortionLot(r.Context(), h.Clock.Now(), key)
	switch {
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a Portion Lot", err)
		return f, false
	case lot == nil:
		http.NotFound(w, r)
		return f, false
	}
	return discardForm{Lot: *lot}, true
}

// LogDiscard discards as many Portions of the Portion Lot posted as the User says, with
// their note, or answers with the form saying why it can't. Its Notice offers Undo.
func (h Handlers) LogDiscard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	portion, location := r.PostFormValue("portion"), r.PostFormValue("location")
	key, ok := askedLot(portion, location)
	if !ok {
		http.NotFound(w, r)
		return
	}
	typed, note := r.PostFormValue("quantity"), r.PostFormValue("note")
	d, ended, problems, err := h.Service.LogDiscard(ctx, key, typed, note)
	switch {
	case errors.Is(err, ErrNoDiscard):
		http.NotFound(w, r)
		return
	case err != nil:
		httpx.ServerError(w, r, h.Log, "discard Portions", err)
		return
	case len(problems) > 0:
		f, ok := h.discardFormOf(w, r, portion, location)
		if !ok {
			return
		}
		f.HowMany, f.Note, f.Errs = typed, note, map[string]string{}
		for field, problem := range problems {
			msg := web.T(ctx, web.ProblemMessage(problem, discardProblems))
			if problem == domain.MoreThanHeld {
				msg = web.Tf(ctx, msgLotHoldsOnly, f.Lot.Count())
			}
			f.Errs[field] = msg
		}
		httpx.Refused(r, refusedDiscard, f.Errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: discardFormPage(h.Clock.Now(), f), Fragment: discardFormSheetBody(f)}.Write(w, r, h.Log)
		return
	}
	a := web.Answer{
		Trigger:    discardSaved,
		Notice:     web.Tf(ctx, msgDiscardLogged, d.LotName, d.PortionCount()),
		RedirectTo: "/kitchen",
		NoticeAction: &web.NoticeAction{
			Label: web.T(ctx, msgUndoDeviation),
			URL:   string(discardURL(d.Deviation.ID, "/remove")),
		},
	}
	if m, ok := endedPlanningMessages[ended]; ok {
		a.Notice += " " + web.T(ctx, m)
	}
	a.Write(w, r, h.Log)
}

// pathDiscard is the id of the discard the path names; when it names none it answers 404
// and `ok` is false.
func pathDiscard(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// ShowDiscard is the discard in the path, with Remove while it can be removed, as a page
// of its own, for a browser without htmx.
func (h Handlers) ShowDiscard(w http.ResponseWriter, r *http.Request) { h.showDiscard(w, r, false) }

// ShowDiscardSheet is ShowDiscard as the discard sheet's body.
func (h Handlers) ShowDiscardSheet(w http.ResponseWriter, r *http.Request) {
	h.showDiscard(w, r, true)
}

// showDiscard answers with the discard in the path: as the sheet's body when `sheet`,
// else as a page; 404 for none.
func (h Handlers) showDiscard(w http.ResponseWriter, r *http.Request, sheet bool) {
	id, ok := pathDiscard(w, r)
	if !ok {
		return
	}
	d, err := h.Service.Discard(r.Context(), id)
	switch {
	case errors.Is(err, ErrNoDiscard):
		http.NotFound(w, r)
		return
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a discard", err)
		return
	}
	now := h.Clock.Now()
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, discardSheetBody(now, d, nil))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, discardPage(now, d, nil))
}

// RemoveDiscard removes the discard in the path, giving its Portions back, as Remove on
// its sheet and Undo on the Notice that confirmed it do, or answers with its sheet saying
// why it can't.
func (h Handlers) RemoveDiscard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathDiscard(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	d, ended, err := h.Service.RemoveDiscard(ctx, id)
	var refusal httpx.Refusal
	switch {
	case errors.Is(err, ErrNoDiscard):
		http.NotFound(w, r)
		return
	case errors.Is(err, ErrDiscardTooOld):
		refusal = refusedDiscardTooOld
	case errors.Is(err, ErrChangedSince):
		refusal = refusedDiscardRemoved
	case err != nil:
		httpx.ServerError(w, r, h.Log, "remove a discard", err)
		return
	}
	if refusal != "" {
		httpx.Refused(r, refusal, nil)
		now := h.Clock.Now()
		web.Answer{Status: http.StatusUnprocessableEntity, Page: discardPage(now, d, err), Fragment: discardSheetBody(now, d, err)}.Write(w, r, h.Log)
		return
	}
	a := web.Answer{Trigger: discardSaved, Notice: web.Tf(ctx, msgDiscardRemoved, d.LotName), RedirectTo: "/kitchen"}
	if m, ok := endedPlanningMessages[ended]; ok {
		a.Notice += " " + web.T(ctx, m)
	}
	a.Write(w, r, h.Log)
}
