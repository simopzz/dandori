package planning

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/web"
)

// Why not prepared is refused.
const (
	refusedNotPrepared       httpx.Refusal = "not prepared refused"
	refusedNotPreparedTooOld httpx.Refusal = "the Prep Session is too old"
	refusedNotPreparedSwap   httpx.Refusal = "a swap ate one of its Portions"
	refusedNotPreparedGone   httpx.Refusal = "not prepared was removed since"
)

// notPreparedSaved is what an answer to not prepared logged or removed triggers: the page
// lists the Plan and the kitchen again.
const notPreparedSaved = DeviationSaved + ", " + kitchen.MovementSaved

// pathID is the id the path names, of a Prep Session or a Deviation; when it names none
// it answers 404 and `ok` is false.
func pathID(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// notPreparedFormOf is the not-prepared sheet of the Prep Session in the path of `r`,
// opened from where `r` says. With none prepared, or on a failure, it answers `r` itself
// and `ok` is false.
func (h Handlers) notPreparedFormOf(w http.ResponseWriter, r *http.Request) (f notPreparedForm, ok bool) {
	id, ok := pathID(w, r)
	if !ok {
		return f, false
	}
	sh, err := h.Service.NotPrepared(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotPreparedYet):
		http.NotFound(w, r)
		return f, false
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a Prep Session", err)
		return f, false
	}
	f = notPreparedForm{PrepSessionStatus: sh, From: originOf(r), Logs: map[domain.Slot]slotDeviationForm{}}
	for _, s := range sh.Slots {
		f.Logs[s] = slotDeviationForm{Kind: domain.MealOut, MealOut: profile.MealOutForm{
			NutritionValues: ingredients.NutritionFormValues(sh.MealOut), Prefix: slotFieldPrefix(s),
		}}
	}
	return f, true
}

// ShowNotPrepared is the not-prepared sheet of the Prep Session in the path, as a page of
// its own, for a browser without htmx.
func (h Handlers) ShowNotPrepared(w http.ResponseWriter, r *http.Request) {
	h.showNotPrepared(w, r, false)
}

// ShowNotPreparedSheet is ShowNotPrepared as the sheet's body.
func (h Handlers) ShowNotPreparedSheet(w http.ResponseWriter, r *http.Request) {
	h.showNotPrepared(w, r, true)
}

// showNotPrepared answers with the not-prepared sheet of the Prep Session in the path: as
// the sheet's body when `sheet`, else as a page.
func (h Handlers) showNotPrepared(w http.ResponseWriter, r *http.Request, sheet bool) {
	f, ok := h.notPreparedFormOf(w, r)
	if !ok {
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, notPreparedSheetBody(f))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, notPreparedPage(h.Clock.Now(), f))
}

// LogNotPrepared logs the Prep Session in the path not prepared, with the Deviation
// posted for each of its Slots, or answers with its sheet saying why it can't. The sheet
// stays open on it, pointing to adding Portions, and its Notice offers Undo.
func (h Handlers) LogNotPrepared(w http.ResponseWriter, r *http.Request) {
	f, ok := h.notPreparedFormOf(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	posted := map[domain.Slot]SlotDeviation{}
	for _, s := range f.Slots {
		prefix := slotFieldPrefix(s)
		p := SlotDeviation{Kind: domain.DeviationKind(r.PostFormValue(prefix + "kind")), Typed: ingredients.PostedNutritionAs(r, prefix)}
		posted[s] = p
		f.Logs[s] = slotDeviationForm{Kind: p.Kind, MealOut: profile.MealOutForm{NutritionValues: p.Typed, Prefix: prefix}}
	}
	ended, problems, err := h.Service.LogNotPrepared(ctx, f.PrepSessionID, posted)
	if err != nil || len(problems) > 0 {
		for s, refused := range problems {
			sf := f.Logs[s]
			if refused["kind"] != "" {
				sf.KindErr = web.T(ctx, msgSayWhatHappened)
			} else {
				sf.MealOut.Errs = profile.MealOutErrs(ctx, refused)
			}
			f.Logs[s] = sf
		}
		h.notPreparedRefused(w, r, f, err)
		return
	}
	h.notPreparedSaved(w, r, f, msgNotPreparedLogged, ended, true)
}

// RemoveNotPrepared removes the not prepared of the Prep Session in the path, only the
// Deviation it posts as `deviation_id` when it posts one, as Undo on its Notice does, or
// answers with its sheet saying why it can't.
func (h Handlers) RemoveNotPrepared(w http.ResponseWriter, r *http.Request) {
	f, ok := h.notPreparedFormOf(w, r)
	if !ok {
		return
	}
	var onlyID int64
	if v := r.PostFormValue(undoField); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return
		}
		onlyID = id
	}
	ended, err := h.Service.RemoveNotPrepared(r.Context(), f.PrepSessionID, onlyID)
	if err != nil {
		h.notPreparedRefused(w, r, f, err)
		return
	}
	h.notPreparedSaved(w, r, f, msgNotPreparedRemoved, ended, false)
}

// notPreparedSaved answers not prepared of `f`'s Prep Session `logged`, or removed, with
// the Notice `said`, which names it, and what of planning it `ended`: htmx swaps the
// sheet's body for how it stands now, and the page refreshes what it shows of the Plan
// and the kitchen; a plain browser lands on its page. The Notice of one logged
// offers Undo.
func (h Handlers) notPreparedSaved(w http.ResponseWriter, r *http.Request, f notPreparedForm, said web.Message, ended EndedPlanning, logged bool) {
	ctx := r.Context()
	now, err := h.Service.NotPrepared(ctx, f.PrepSessionID)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Prep Session", err)
		return
	}
	f.PrepSessionStatus, f.Logs = now, nil
	a := web.Answer{
		Trigger:    notPreparedSaved,
		Notice:     web.Tf(ctx, said, f.Name, web.ShortDate(ctx, f.Slot.On)),
		RedirectTo: string(notPreparedURL(f.PrepSessionID, "", f.From)),
		Fragment:   notPreparedSheetBody(f),
	}
	if m, ok := endedPlanningMessages[ended]; ok {
		a.Notice += " " + web.T(ctx, m)
	}
	if logged && f.Deviation != nil && f.RefusalToRemove() == nil {
		a.NoticeAction = &web.NoticeAction{
			Label:  web.T(ctx, msgUndoDeviation),
			URL:    string(notPreparedURL(f.PrepSessionID, "/remove", f.From)),
			Fields: url.Values{undoField: {strconv.FormatInt(f.Deviation.ID, 10)}},
		}
	}
	a.Write(w, r, h.Log)
}

// notPreparedRefused answers a write to `f`'s not prepared that `err` refused, or a
// Slot's Deviation did when nil: its sheet, or its page, saying why.
func (h Handlers) notPreparedRefused(w http.ResponseWriter, r *http.Request, f notPreparedForm, err error) {
	refusal := refusedNotPrepared
	switch {
	case err == nil:
	case errors.Is(err, ErrSlotTooOld):
		refusal = refusedNotPreparedTooOld
	case errors.Is(err, ErrSwapAtePortion):
		refusal = refusedNotPreparedSwap
	case errors.Is(err, ErrChangedSince):
		refusal = refusedNotPreparedGone
	default:
		httpx.ServerError(w, r, h.Log, "log a Prep Session not prepared", err)
		return
	}
	f.Refusal = err
	errs := map[string]string{}
	for s, sf := range f.Logs {
		if sf.KindErr != "" {
			errs[slotFieldPrefix(s)+"kind"] = sf.KindErr
		}
		for field, msg := range sf.MealOut.Errs {
			errs[slotFieldPrefix(s)+field] = msg
		}
	}
	httpx.Refused(r, refusal, errs)
	now := h.Clock.Now()
	web.Answer{Status: http.StatusUnprocessableEntity, Page: notPreparedPage(now, f), Fragment: notPreparedSheetBody(f)}.Write(w, r, h.Log)
}

// ShowDeviationOf lands on the sheet, as a page, of the Deviation in the path, removed or
// not, as a Movement it caused links it: its Slot's, its Prep Session's or its discard's.
func (h Handlers) ShowDeviationOf(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.Service.DeviationOf(r.Context(), id)
	switch {
	case errors.Is(err, ErrNoDeviation):
		http.NotFound(w, r)
		return
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a Deviation", err)
		return
	}
	to := deviationURL(d.Slot, "", FromPlan)
	switch d.Kind {
	case domain.NotPrepared:
		to = notPreparedURL(d.PrepSessionID, "", FromPlan)
	case domain.Discarded:
		to = discardURL(d.ID, "")
	}
	http.Redirect(w, r, string(to), http.StatusSeeOther)
}
