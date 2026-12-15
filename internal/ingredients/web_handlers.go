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

type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// kitchen serves countURL: as a page, and as the body of its count sheet after "/sheet".
const (
	countURL       = "/kitchen/count"
	countSheetBody = "#count-body"
)

// IngredientSaved is the event an add, an edit and a delete trigger, with HX-Trigger, so
// a page under the Ingredients sheet lists again what it shows: marking a Staple counts
// its stock to nothing, a rename shows, and a search finds what was added.
const IngredientSaved = "ingredient-saved"

// Show confirms the Ingredient just picked, if any.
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

// ShowNew's query name starts the add form, and counting says it is to count what
// is added.
func (h Handlers) ShowNew(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f := AddForm{Name: query.Get("name"), Counting: query.Get("counting") != ""}
	httpx.Render(w, r, h.Log, http.StatusOK, addPage(h.Clock.Now(), f))
}

// ShowSheet's query name starts the add form, and counting says it is to count what
// is added.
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

// ShowList is swapped in as the User types, and listed again after an edit.
func (h Handlers) ShowList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	ings, err := h.Service.Search(r.Context(), q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Ingredients", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, list(ings, q))
}

// ShowIngredient is for a browser without htmx.
func (h Handlers) ShowIngredient(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		h.showIngredient(w, r, id, EditForm{}, r.URL.Query().Get("q"), web.Answer{})
	}
}

func (h Handlers) ShowIngredientSheet(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		ing, hasMovements, ok := h.findIngredient(w, r, id)
		if ok {
			q := r.URL.Query().Get("q")
			httpx.Render(w, r, h.Log, http.StatusOK, ingredientBody(ing, editing(ing, EditForm{}), q, hasMovements))
		}
	}
}

func (h Handlers) showIngredient(w http.ResponseWriter, r *http.Request, id int64, f EditForm, q string, a web.Answer) {
	ing, hasMovements, ok := h.findIngredient(w, r, id)
	if !ok {
		return
	}
	f = editing(ing, f)
	a.Page, a.Fragment = ingredientPage(h.Clock.Now(), ing, f, q, hasMovements), ingredientBody(ing, f, q, hasMovements)
	a.Write(w, r, h.Log)
}

// findIngredient answers `r` itself and reports false when there is none, or on
// a failure.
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

// ShowSuggestion says what the add form's name is close to as the User leaves it, without
// waiting for Add.
func (h Handlers) ShowSuggestion(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	closest, err := h.Service.Suggest(r.Context(), web.LanguageOf(r.Context()), name)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "suggest an Ingredient", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, suggestion(name, closest))
}

// Posted from the side sheet by htmx, Add answers with the sheet's body, so the page
// under it stays. A name close to an Ingredient's is refused with that one suggested,
// unless the suggestion was already shown for this name: pressing Add past one means the
// name typed. One added to count, unless it is a Staple, which is never counted, goes on
// to its Count.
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

func (h Handlers) refuseAdd(w http.ResponseWriter, r *http.Request, f AddForm) {
	if shown, ok := h.answer(w, r, sheetView{Add: f}); ok {
		web.Answer{Status: http.StatusUnprocessableEntity, Page: addPage(h.Clock.Now(), f), Fragment: shown.Fragment}.Write(w, r, h.Log)
	}
}

// A new name close to an Ingredient's is refused with that one suggested, unless the
// suggestion was already shown for this name. Marked a Staple, the confirmation says what
// stock was counted to nothing, and a page under the sheet lists its Stock Items again.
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

func (h Handlers) ShowDelete(w http.ResponseWriter, r *http.Request) { h.showDelete(w, r, false) }

// ShowDeleteSheet is over the Ingredients, or with page=1 over the Ingredient's page.
func (h Handlers) ShowDeleteSheet(w http.ResponseWriter, r *http.Request) { h.showDelete(w, r, true) }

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

// Delete refuses one Movements refer to, a Recipe lists or a Plan uses, answering with
// its sheet's body saying why.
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

func searchURL(q string) string {
	if q == "" {
		return "/ingredients"
	}
	return "/ingredients?q=" + url.QueryEscape(q)
}

type sheetView struct {
	Add AddForm
	Q   string
}

// answerWrite lists `view` only when `a` doesn't redirect `r`: the write is done, and a
// failed listing mustn't hide it.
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

// On a failure, answer answers `r` itself and reports false.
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
