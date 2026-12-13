package ingredients

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// Why a write to the Ingredients is refused.
const (
	refusedIngredient   httpx.Refusal = "Ingredient refused" // the fields refused follow
	refusedNameTaken    httpx.Refusal = "Ingredient name taken"
	refusedCloseName    httpx.Refusal = "Ingredient name close to another's"
	refusedUnitFixed    httpx.Refusal = "Ingredient's unit fixed by its Movements"
	refusedUnitInRecipe httpx.Refusal = "Ingredient's unit fixed by a Recipe"
	refusedUnitInPlan   httpx.Refusal = "Ingredient's unit fixed by a Plan or a Plan Proposal"
	refusedHasMovements httpx.Refusal = "Ingredient has Movements"
	refusedInRecipe     httpx.Refusal = "Ingredient in a Recipe"
	refusedInPlan       httpx.Refusal = "Ingredient in a Plan or a Plan Proposal"
)

// Handlers serve the Ingredients: as the side sheet's body, a fragment any page opens,
// and as a page of their own, for a browser without htmx.
type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// countURL is the Count of an Ingredient, which kitchen serves: as a page, and as the
// body of its count sheet, countSheetBody, after "/sheet".
const (
	countURL       = "/kitchen/count"
	countSheetBody = "#count-body"
)

// IngredientSaved is the event an add, an edit and a delete trigger, with HX-Trigger, so
// a page under the Ingredients sheet lists again what it shows: marking a Staple counts
// its stock to nothing, a rename shows, and a search finds what was added.
const IngredientSaved = "ingredient-saved"

// Show is the Ingredients page, searched for its query q, or for the Ingredient just
// picked, confirming it.
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f, q := AddForm{PickedName: query.Get("picked")}, query.Get("q")
	if f.PickedName != "" {
		q = f.PickedName
	}
	if a, ok := h.answer(w, r, sheetView{Add: f, Q: q}); ok {
		if a.Notice != "" {
			r = r.WithContext(web.WithNotice(r.Context(), a.Notice))
		}
		httpx.Render(w, r, h.Log, http.StatusOK, a.Page)
	}
}

// ShowNew is the add page. Its query name starts the add form, and counting says it is to
// count what is added.
func (h Handlers) ShowNew(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f := AddForm{Name: query.Get("name"), Counting: query.Get("counting") != ""}
	httpx.Render(w, r, h.Log, http.StatusOK, addPage(h.Clock.Now(), f))
}

// ShowSheet is the side sheet's body, searched for the Ingredient just picked, if any.
// Its query name starts the add form, and counting says it is to count what is added.
func (h Handlers) ShowSheet(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	picked := query.Get("picked")
	if a, ok := h.answer(w, r, sheetView{Add: AddForm{Name: query.Get("name"), Counting: query.Get("counting") != "", PickedName: picked}, Q: picked}); ok {
		body := a.Fragment
		if a.Notice != "" {
			body = web.FragmentWithNotice(body, a.Notice)
		}
		httpx.Render(w, r, h.Log, http.StatusOK, body)
	}
}

// ShowList is the list of the User's Ingredients alone, searched for its query q, which
// the search swaps in as the User types, and which is listed again after an edit.
func (h Handlers) ShowList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	ings, err := h.Service.Search(r.Context(), q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Ingredients", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, list(ings, q))
}

// ShowIngredient is the sheet of the Ingredient id, searched for its query q, as a page
// of its own, for a browser without htmx.
func (h Handlers) ShowIngredient(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		h.showIngredient(w, r, id, EditForm{}, r.URL.Query().Get("q"), web.Answer{})
	}
}

// ShowIngredientSheet is the body of the sheet of the Ingredient id, searched for its
// query q: its edit form.
func (h Handlers) ShowIngredientSheet(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		ing, hasMovements, ok := h.findIngredient(w, r, id)
		if ok {
			q := r.URL.Query().Get("q")
			httpx.Render(w, r, h.Log, http.StatusOK, ingredientBody(ing, editing(ing, EditForm{}), q, hasMovements))
		}
	}
}

// showIngredient answers with `a`, its page and fragment the sheet of the Ingredient
// `id`, its edit form `f` as typed, searched for `q`.
func (h Handlers) showIngredient(w http.ResponseWriter, r *http.Request, id int64, f EditForm, q string, a web.Answer) {
	ing, hasMovements, ok := h.findIngredient(w, r, id)
	if !ok {
		return
	}
	f = editing(ing, f)
	a.Page, a.Fragment = ingredientPage(h.Clock.Now(), ing, f, q, hasMovements), ingredientBody(ing, f, q, hasMovements)
	a.Write(w, r, h.Log)
}

// findIngredient is the signed-in User's Ingredient `id`, and whether some Movement
// refers to it. When there is none, or on a failure, it answers `r` itself and
// reports false.
func (h Handlers) findIngredient(w http.ResponseWriter, r *http.Request, id int64) (domain.Ingredient, bool, bool) {
	ing, hasMovements, ok, err := h.Service.FindWithMovements(r.Context(), id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Ingredient", err)
		return domain.Ingredient{}, false, false
	}
	if !ok {
		http.NotFound(w, r)
	}
	return ing, hasMovements, ok
}

// ShowSuggestion is what the add form says of its query name as the User leaves it,
// without waiting for Add: the Ingredient it is close to, if any.
func (h Handlers) ShowSuggestion(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	closest, err := h.Service.Suggest(r.Context(), web.LanguageOf(r.Context()), name)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "suggest an Ingredient", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, suggestion(name, closest))
}

// Add adds an Ingredient. Posted from the side sheet by htmx, it answers with the sheet's
// body, so the page under it stays: the add form cleared once it is added, triggering
// IngredientSaved, or as typed with why it was refused. A plain post lands on the
// Ingredients page, or refused on the add page. A name close to an Ingredient's is
// refused with that one suggested, unless the suggestion was already shown for this name,
// which confirms it: pressing Add past one means the name typed. One added to count,
// unless it is a Staple, which is never counted, goes on to its Count.
func (h Handlers) Add(w http.ResponseWriter, r *http.Request) {
	ing, f := parseAddForm(r)
	if len(f.Errs) > 0 {
		httpx.Refused(r, refusedIngredient, f.Errs)
		h.refuseAdd(w, r, f)
		return
	}
	confirmed := r.PostFormValue("confirm") == f.Name
	id, err := h.Service.Add(r.Context(), web.LanguageOf(r.Context()), ing, confirmed)
	if taken, ok := errors.AsType[*NameTakenError](err); ok {
		f.Errs["name"] = web.Tf(r.Context(), msgNameTaken, taken.Existing)
		httpx.Refused(r, refusedNameTaken, nil)
		h.refuseAdd(w, r, f)
		return
	}
	if suggested, ok := errors.AsType[*CloseNameError](err); ok {
		f.SuggestedName = suggested.Closest
		httpx.Refused(r, refusedCloseName, nil)
		h.refuseAdd(w, r, f)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "add an Ingredient", err)
		return
	}
	if f.Counting && !ing.Staple {
		h.countAdded(w, r, id)
		return
	}
	h.answerWrite(w, r, web.Answer{Notice: web.Tf(r.Context(), msgAdded, ing.Name), Trigger: IngredientSaved, RedirectTo: "/ingredients"}, sheetView{})
}

// countAdded answers an add the User made to count the Ingredient `id`: its Count, in the
// count sheet under the Ingredients sheet when htmx sent the add, else on the Count page.
func (h Handlers) countAdded(w http.ResponseWriter, r *http.Request, id int64) {
	query := "?" + url.Values{"ingredient": {strconv.FormatInt(id, 10)}}.Encode()
	if !httpx.IsPartial(r) {
		http.Redirect(w, r, countURL+query, http.StatusSeeOther)
		return
	}
	location, err := json.Marshal(map[string]string{"path": countURL + "/sheet" + query, "target": countSheetBody, "swap": "innerHTML", "push": "false"})
	if err != nil {
		httpx.ServerError(w, r, h.Log, "go to the Count", err)
		return
	}
	w.Header().Set("HX-Location", string(location))
}

// refuseAdd answers an add refused, `f` as typed with why: as the sheet's body, or as the
// add page.
func (h Handlers) refuseAdd(w http.ResponseWriter, r *http.Request, f AddForm) {
	if shown, ok := h.answer(w, r, sheetView{Add: f}); ok {
		web.Answer{Status: http.StatusUnprocessableEntity, Page: addPage(h.Clock.Now(), f), Fragment: shown.Fragment}.Write(w, r, h.Log)
	}
}

// Edit edits the Ingredient id. Posted from its sheet by htmx, it closes the sheet and
// has the list under it listed again, or answers with the sheet's body as typed with why
// it was refused. A plain post lands on the Ingredients page, searched as it was, or
// refused on the Ingredient's page. A new name close to an Ingredient's is refused with
// that one suggested, unless the suggestion was already shown for this name, which
// confirms it. Marked a Staple, the confirmation says what stock was counted to nothing,
// and a page under the sheet lists its Stock Items again.
func (h Handlers) Edit(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ing, f := parseAddForm(r)
	edit, q := EditForm{ID: id, AddForm: f}, r.PostFormValue("q")
	refuse := func() {
		h.showIngredient(w, r, id, edit, q, web.Answer{Status: http.StatusUnprocessableEntity})
	}
	if len(f.Errs) > 0 {
		httpx.Refused(r, refusedIngredient, f.Errs)
		refuse()
		return
	}
	counted, err := h.Service.Edit(ctx, web.LanguageOf(ctx), h.Clock.Now(), id, ing, r.PostFormValue("confirm") == f.Name)
	if taken, ok := errors.AsType[*NameTakenError](err); ok {
		edit.Errs["name"] = web.Tf(ctx, msgNameTaken, taken.Existing)
		httpx.Refused(r, refusedNameTaken, nil)
		refuse()
		return
	}
	if suggested, ok := errors.AsType[*CloseNameError](err); ok {
		edit.SuggestedName = suggested.Closest
		httpx.Refused(r, refusedCloseName, nil)
		refuse()
		return
	}
	if fixed, ok := errors.AsType[*UnitFixedError](err); ok {
		edit.Errs["unit"] = web.Tf(ctx, msgUnitFixed, web.T(ctx, QuantityUnitNames[fixed.Unit]))
		httpx.Refused(r, refusedUnitFixed, nil)
		refuse()
		return
	}
	if errors.Is(err, ErrInRecipe) {
		edit.Errs["unit"], edit.RecipesListIt = web.T(ctx, msgUnitInRecipe), true
		httpx.Refused(r, refusedUnitInRecipe, nil)
		refuse()
		return
	}
	if errors.Is(err, ErrInPlan) {
		edit.Errs["unit"] = web.T(ctx, msgUnitInPlan)
		httpx.Refused(r, refusedUnitInPlan, nil)
		refuse()
		return
	}
	if errors.Is(err, ErrNoIngredient) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "edit an Ingredient", err)
		return
	}
	notice := web.Tf(ctx, msgSaved, ing.Name)
	if len(counted) > 0 {
		notice = stapleNotice(ctx, ing, counted)
	}
	web.Answer{Notice: notice, Trigger: IngredientSaved + ", " + web.CloseSheet, RedirectTo: searchURL(q)}.Write(w, r, h.Log)
}

// stapleNotice confirms `ing` marked a Staple, with each of its Stock Items counted, in
// `counted`, to nothing: one by its quantity alone, several each with its
// Storage Location.
func stapleNotice(ctx context.Context, ing domain.Ingredient, counted []domain.Movement) string {
	first := web.Quantity(ctx, counted[0].Believed, ing.Unit)
	if len(counted) == 1 {
		return web.Tf(ctx, msgStapleCounted, web.Tf(ctx, msgQuantityOf, first, ing.Name))
	}
	parts := []string{web.Tf(ctx, msgQuantityOfIn, first, ing.Name, web.T(ctx, web.InLocations[counted[0].StockKey.Location]))}
	for _, c := range counted[1:] {
		parts = append(parts, web.Tf(ctx, msgQuantityIn, web.Quantity(ctx, c.Believed, ing.Unit), web.T(ctx, web.InLocations[c.StockKey.Location])))
	}
	last := len(parts) - 1
	listed := web.Tf(ctx, msgAnd, strings.Join(parts[:last], ", "), parts[last])
	return web.Tf(ctx, msgStapleCounted, listed)
}

// ShowDelete is the page asking once before deleting the Ingredient id, searched for q.
func (h Handlers) ShowDelete(w http.ResponseWriter, r *http.Request) { h.showDelete(w, r, false) }

// ShowDeleteSheet is ShowDelete as the body of the sheet over the Ingredients, or, with
// page=1, over the Ingredient's page.
func (h Handlers) ShowDeleteSheet(w http.ResponseWriter, r *http.Request) { h.showDelete(w, r, true) }

// showDelete answers with the step asking before deleting the Ingredient id: as its
// sheet's body when `sheet`, else as a page.
func (h Handlers) showDelete(w http.ResponseWriter, r *http.Request, sheet bool) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ing, ok, err := h.Service.Find(r.Context(), id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Ingredient", err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query().Get("q")
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, deleteBody(ing, q, r.URL.Query().Get(overPageParam) == "1"))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, deletePage(h.Clock.Now(), ing, q))
}

// Delete deletes the Ingredient id, answering with the Ingredients' body, searched as it
// was, triggers IngredientSaved and closes the sheet that asked first. One Movements
// refer to, a Recipe lists or a Plan uses is refused, answering with its sheet's body,
// saying why. A plain post lands on the Ingredients page, or refused on the
// Ingredient's page.
func (h Handlers) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := r.PostFormValue("q")
	name, err := h.Service.Delete(ctx, id)
	if errors.Is(err, ErrHasMovements) {
		httpx.Refused(r, refusedHasMovements, nil)
		h.showIngredient(w, r, id, EditForm{DeleteErr: web.T(ctx, msgHasMovements)}, q, web.Answer{Status: http.StatusUnprocessableEntity, Trigger: web.CloseSheet})
		return
	}
	if errors.Is(err, ErrInRecipe) {
		httpx.Refused(r, refusedInRecipe, nil)
		h.showIngredient(w, r, id, EditForm{DeleteErr: web.T(ctx, msgDeleteInRecipe), RecipesListIt: true}, q, web.Answer{Status: http.StatusUnprocessableEntity, Trigger: web.CloseSheet})
		return
	}
	if errors.Is(err, ErrInPlan) {
		httpx.Refused(r, refusedInPlan, nil)
		h.showIngredient(w, r, id, EditForm{DeleteErr: web.T(ctx, msgDeleteInPlan)}, q, web.Answer{Status: http.StatusUnprocessableEntity, Trigger: web.CloseSheet})
		return
	}
	if errors.Is(err, ErrNoIngredient) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "delete an Ingredient", err)
		return
	}
	h.answerWrite(w, r, web.Answer{Notice: web.Tf(ctx, msgDeleted, name), Trigger: IngredientSaved + ", " + web.CloseSheet, RedirectTo: searchURL(q)}, sheetView{Q: q})
}

// searchURL is the Ingredients page searched for `q`, where a plain post lands.
func searchURL(q string) string {
	if q == "" {
		return "/ingredients"
	}
	return "/ingredients?q=" + url.QueryEscape(q)
}

// sheetView is what the Ingredients show: the add form and the search.
type sheetView struct {
	Add AddForm
	Q   string
}

// answerWrite answers a write with `a`, its page and sheet body `view`, which it lists
// only when `a` doesn't redirect `r`: the write is done, and a failed listing mustn't
// hide it.
func (h Handlers) answerWrite(w http.ResponseWriter, r *http.Request, a web.Answer, view sheetView) {
	if !a.Redirects(r) {
		shown, ok := h.answer(w, r, view)
		if !ok {
			return
		}
		a.Page, a.Fragment = shown.Page, shown.Fragment
	}
	a.Write(w, r, h.Log)
}

// answer is `view`, its list the User's Ingredients a search for its Q finds, as the
// Ingredients page and as the sheet's body, with the Notice confirming the Ingredient
// picked, if any. On a failure it answers `r` itself and reports false.
func (h Handlers) answer(w http.ResponseWriter, r *http.Request, view sheetView) (web.Answer, bool) {
	ings, err := h.Service.Search(r.Context(), view.Q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return web.Answer{}, false
	}
	f := &view.Add
	if !slices.ContainsFunc(ings, func(ing domain.Ingredient) bool { return ing.Name == f.PickedName }) {
		f.PickedName = ""
	}
	a := web.Answer{Page: page(h.Clock.Now(), ings, view), Fragment: sheetBody(ings, view)}
	if f.PickedName != "" {
		a.Notice = web.Tf(r.Context(), msgPicked, f.PickedName)
	}
	return a, true
}
