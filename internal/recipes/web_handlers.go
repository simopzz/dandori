package recipes

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/web"
)

// Why a write to the Recipes is refused.
const (
	refusedNothingPasted   httpx.Refusal = "nothing pasted"
	refusedPasteTooLong    httpx.Refusal = "pasted text too long"
	refusedParseGoing      httpx.Refusal = "another parse Run is going"
	refusedRecipe          httpx.Refusal = "Recipe refused" // the fields refused follow
	refusedToConfirm       httpx.Refusal = "Recipe's new Ingredient to confirm"
	refusedNameTaken       httpx.Refusal = "Recipe name taken"
	refusedIngredientTaken httpx.Refusal = "Recipe's new Ingredient name taken meanwhile"
	refusedInPlan          httpx.Refusal = "Recipe in a Plan or a Plan Proposal"
)

type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

func (h Handlers) Library(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	drafts, err := h.Service.PastedRecipeDrafts(ctx)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Recipe Drafts", err)
		return
	}
	search, recipes, err := h.search(r)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Recipes", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, library(h.Clock.Now(), drafts, recipes, search))
}

// newPaste is blank, or holds the example where the pages say a script answers.
func newPaste(ctx context.Context) PasteForm {
	if web.RulesAnswer(ctx) {
		return PasteForm{Text: pasteExamples[web.LanguageOf(ctx)]}
	}
	return PasteForm{}
}

func (h Handlers) ShowPaste(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	httpx.Render(w, r, h.Log, http.StatusOK, pastePage(h.Clock.Now(), newPaste(ctx)))
}

func (h Handlers) ShowPasteSheet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	httpx.Render(w, r, h.Log, http.StatusOK, pasteForm(newPaste(ctx), true))
}

// pasteLimit counts characters of the paste trimmed.
const pasteLimit = 20000

// Paste refuses a blank paste, or one over pasteLimit characters, on its field, on the
// paste page. Where the pages say a script answers, the example is read, whatever is
// posted. The demo reads one at a time.
func (h Handlers) Paste(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	text := strings.TrimSpace(r.PostForm.Get("text"))
	if web.RulesAnswer(ctx) {
		text = newPaste(ctx).Text
	}
	if text == "" {
		paste := PasteForm{Text: r.PostForm.Get("text"), Err: web.T(ctx, msgPasteRequired)}
		httpx.Refused(r, refusedNothingPasted, nil)
		httpx.Render(w, r, h.Log, http.StatusUnprocessableEntity, pastePage(h.Clock.Now(), paste))
		return
	}
	if n := utf8.RuneCountInString(text); n > pasteLimit {
		p := message.NewPrinter(language.Make(string(web.LanguageOf(ctx))))
		paste := PasteForm{Text: r.PostForm.Get("text"), Err: web.Tf(ctx, msgPasteTooLong, p.Sprint(pasteLimit), p.Sprint(n))}
		httpx.Refused(r, refusedPasteTooLong, nil)
		httpx.Render(w, r, h.Log, http.StatusUnprocessableEntity, pastePage(h.Clock.Now(), paste))
		return
	}
	id, err := h.Service.StartParse(ctx, web.LanguageOf(ctx), text, web.InDemo(ctx))
	if errors.Is(err, ErrParseGoing) {
		httpx.Refused(r, refusedParseGoing, nil)
		httpx.Render(w, r, h.Log, http.StatusUnprocessableEntity, pastePage(h.Clock.Now(), PasteForm{Text: text, Err: web.T(ctx, msgBeingRead)}))
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a parse Run", err)
		return
	}
	web.Answer{RedirectTo: "/runs/" + strconv.FormatInt(id, 10)}.Write(w, r, h.Log)
}

func (h Handlers) ShowRecipeDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, pasted, err := h.Service.FindRecipeDraft(ctx, web.LanguageOf(ctx), id)
	if errors.Is(err, ErrNoRecipeDraft) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Recipe Draft", err)
		return
	}
	known, err := h.Service.KnownIngredients(ctx)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return
	}
	f := recipeDraftForm(ctx, id, rec, known)
	f.PastedText = pasted
	httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), f))
}

// AcceptRecipeDraft deletes the Recipe Draft once its Recipe is added.
func (h Handlers) AcceptRecipeDraft(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		h.save(w, r, 0, id)
	}
}

func (h Handlers) ShowDiscardRecipeDraft(w http.ResponseWriter, r *http.Request) {
	h.showRemoval(w, r, false, h.discarding)
}

func (h Handlers) ShowDiscardRecipeDraftSheet(w http.ResponseWriter, r *http.Request) {
	h.showRemoval(w, r, true, h.discarding)
}

func (h Handlers) ShowDelete(w http.ResponseWriter, r *http.Request) {
	h.showRemoval(w, r, false, h.deletion)
}

func (h Handlers) ShowDeleteSheet(w http.ResponseWriter, r *http.Request) {
	h.showRemoval(w, r, true, h.deletion)
}

func (h Handlers) discarding(ctx context.Context, id int64) (removal, error) {
	rec, _, err := h.Service.FindRecipeDraft(ctx, web.LanguageOf(ctx), id)
	return removal{
		Title: msgDiscardDraft, Remove: msgDiscard, Question: web.Tf(ctx, msgDiscardAsk, rec.Name),
		Action: recipeDraftURL(id) + "/discard", Back: recipeDraftURL(id),
	}, err
}

func (h Handlers) deletion(ctx context.Context, id int64) (removal, error) {
	rec, err := h.Service.Find(ctx, id)
	return removal{
		Title: msgDeleteRecipe, Remove: msgDelete, Question: web.Tf(ctx, msgDeleteAsk, rec.Name),
		Action: URL(id) + "/delete", Back: URL(id) + "/edit",
	}, err
}

// showRemoval answers unknown for an id the User has no Recipe or Recipe Draft of.
func (h Handlers) showRemoval(w http.ResponseWriter, r *http.Request, sheet bool, find func(context.Context, int64) (removal, error)) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	step, err := find(r.Context(), id)
	if errors.Is(err, ErrNoRecipe) || errors.Is(err, ErrNoRecipeDraft) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load what to remove", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, removeStep(step, ""))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, removePage(h.Clock.Now(), step))
}

func (h Handlers) DiscardRecipeDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	name, err := h.Service.DiscardRecipeDraft(ctx, id)
	if errors.Is(err, ErrNoRecipeDraft) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "discard a Recipe Draft", err)
		return
	}
	web.Answer{Notice: web.Tf(ctx, msgDiscarded, name), RedirectTo: "/recipes"}.Write(w, r, h.Log)
}

func (h Handlers) RunPage() runs.KindPage {
	return runs.KindPage{
		Kind:        parseKind,
		Name:        msgParseKind,
		Opening:     msgParseOpening,
		Describe:    h.describeRuns,
		Tools:       map[string]runs.ToolLines{"submit_recipe": recipeToolLines(msgAsksRecipe, msgSavedToCheck)},
		TryAgainURL: "/recipes/paste",
		Reasons:     parseReasons,
	}
}

// ShowList is swapped in as the User types.
func (h Handlers) ShowList(w http.ResponseWriter, r *http.Request) {
	search, recipes, err := h.search(r)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Recipes", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, recipeList(recipes, search))
}

// An Ingredient id that isn't one of the User's Ingredients, or isn't a number,
// filters nothing.
func (h Handlers) search(r *http.Request) (LibrarySearch, []domain.Recipe, error) {
	ctx, query := r.Context(), r.URL.Query()
	id, _ := strconv.ParseInt(query.Get("ingredient"), 10, 64)
	ing, err := h.Service.FindIngredient(ctx, id)
	if err != nil {
		return LibrarySearch{}, nil, err
	}
	search := LibrarySearch{Query: query.Get("q"), Ingredient: ing}
	recipes, err := h.Service.Search(ctx, search)
	return search, recipes, err
}

func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	rec, err := h.Service.Find(r.Context(), id)
	if errors.Is(err, ErrNoRecipe) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Recipe", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, recipePage(h.Clock.Now(), rec))
}

func (h Handlers) ShowNew(w http.ResponseWriter, r *http.Request) {
	known, err := h.Service.KnownIngredients(r.Context())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), blankForm(known)))
}

// ShowRow keeps what was typed. A row picking the Ingredient suggested for it takes that
// one's name.
func (h Handlers) ShowRow(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	i, ok := rowIndex(query)
	if !ok {
		http.Error(w, "no row", http.StatusBadRequest)
		return
	}
	known, err := h.Service.KnownIngredients(r.Context())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return
	}
	_, row, _ := readRow(r.Context(), query, i, byName(web.LanguageOf(r.Context()), known))
	row.Confirming, row.Errs = false, nil // nothing is refused before a save
	httpx.Render(w, r, h.Log, http.StatusOK, ingredientRow(i, row))
}

// ShowBlankRow numbers the row after the ones it is told of.
func (h Handlers) ShowBlankRow(w http.ResponseWriter, r *http.Request) {
	n := 0
	for r.URL.Query().Has(rowField("name", n)) {
		n++
	}
	httpx.Render(w, r, h.Log, http.StatusOK, ingredientRow(n, IngredientRow{Focus: true}))
}

func (h Handlers) ShowBlankStep(w http.ResponseWriter, r *http.Request) {
	httpx.Render(w, r, h.Log, http.StatusOK, stepRow("", true))
}

func (h Handlers) ShowEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.Service.Find(ctx, id)
	if errors.Is(err, ErrNoRecipe) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Recipe", err)
		return
	}
	known, err := h.Service.KnownIngredients(ctx)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), formOf(ctx, rec, known)))
}

func (h Handlers) Add(w http.ResponseWriter, r *http.Request) { h.save(w, r, 0, 0) }

func (h Handlers) Edit(w http.ResponseWriter, r *http.Request) {
	if id, ok := httpx.PathID(w, r); ok {
		h.save(w, r, id, 0)
	}
}

// Delete leaves the Recipe's Ingredients in the User's kitchen.
func (h Handlers) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	name, err := h.Service.Delete(ctx, id)
	if errors.Is(err, ErrNoRecipe) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, ErrInPlan) {
		step, err := h.deletion(ctx, id)
		if err != nil {
			httpx.ServerError(w, r, h.Log, "load the Recipe refused deletion", err)
			return
		}
		step.Refusal = web.Tf(ctx, msgInPlan, name)
		httpx.Refused(r, refusedInPlan, nil)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: removePage(h.Clock.Now(), step), Fragment: removeStep(step, "")}.Write(w, r, h.Log)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "delete a Recipe", err)
		return
	}
	web.Answer{Notice: web.Tf(ctx, msgDeleted, name), RedirectTo: "/recipes"}.Write(w, r, h.Log)
}

// save saves as a new Recipe when `id` is 0, and accepts the Recipe Draft `recipeDraftID`
// unless that is 0. A form that adds or removes a row, for a browser without htmx, comes
// back with it changed and saves nothing. One refused comes back as typed with why, a row
// of an unknown name opened to confirm.
func (h Handlers) save(w http.ResponseWriter, r *http.Request, id, recipeDraftID int64) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	known, err := h.Service.KnownIngredients(ctx)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
		return
	}
	var pasted string
	if recipeDraftID != 0 {
		pasted, err = h.Service.PastedText(ctx, recipeDraftID)
		if errors.Is(err, ErrNoRecipeDraft) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			httpx.ServerError(w, r, h.Log, "load the Recipe Draft", err)
			return
		}
	}
	rec, f, ok := readForm(ctx, r.PostForm, id, recipeDraftID, known)
	f.PastedText = pasted
	switch r.PostForm.Get("add") {
	case "ingredients":
		httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), withRow(f)))
		return
	case "steps":
		httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), withStep(f)))
		return
	}
	if picking(r.PostForm) || r.PostForm.Has("remove") {
		w.Header().Set("HX-Push-Url", "false") // the form is still on its own page, not the one it posts to
		httpx.Render(w, r, h.Log, http.StatusOK, formPage(h.Clock.Now(), unrefused(f)))
		return
	}
	refused := func(reason httpx.Refusal, f RecipeForm) {
		var errs map[string]string
		if reason == refusedRecipe {
			errs = maps.Clone(f.Errs)
			for _, row := range f.Ingredients {
				for _, rowErrs := range []map[string]string{row.Errs, row.Ingredient.Errs, row.Ingredient.Nutrition.Errs} {
					for field := range rowErrs {
						if errs == nil {
							errs = map[string]string{}
						}
						errs["ingredient "+field] = ""
					}
				}
			}
			if len(errs) == 0 { // nothing wrong: a new Ingredient's row asks to be confirmed
				reason = refusedToConfirm
			}
		}
		httpx.Refused(r, reason, errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: formPage(h.Clock.Now(), f)}.Write(w, r, h.Log)
	}
	if !ok {
		refused(refusedRecipe, f)
		return
	}
	notice := msgAdded
	switch {
	case recipeDraftID != 0:
		id, err = h.Service.AcceptRecipeDraft(ctx, web.LanguageOf(ctx), recipeDraftID, rec)
	case id == 0:
		id, err = h.Service.Add(ctx, web.LanguageOf(ctx), rec)
	default:
		notice = msgSaved
		err = h.Service.Edit(ctx, web.LanguageOf(ctx), id, rec)
	}
	if errors.Is(err, ErrNoRecipe) || errors.Is(err, ErrNoRecipeDraft) {
		http.NotFound(w, r)
		return
	}
	if taken, ok := errors.AsType[*NameTakenError](err); ok {
		f.Errs["name"], f.TakenRecipeID, f.TakenRecipeName = web.T(ctx, msgNameTaken), taken.RecipeID, taken.RecipeName
		refused(refusedNameTaken, f)
		return
	}
	if _, ok := errors.AsType[*ingredients.NameTakenError](err); ok {
		if known, err = h.Service.KnownIngredients(ctx); err != nil {
			httpx.ServerError(w, r, h.Log, "list the Ingredients", err)
			return
		}
		_, f, _ = readForm(ctx, r.PostForm, id, recipeDraftID, known)
		f.PastedText = pasted
		refused(refusedIngredientTaken, f)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save a Recipe", err)
		return
	}
	web.Answer{Notice: web.Tf(ctx, notice, rec.Name), RedirectTo: URL(id)}.Write(w, r, h.Log)
}

func withRow(f RecipeForm) RecipeForm {
	f = unrefused(f)
	f.Ingredients = append(f.Ingredients, IngredientRow{})
	return f
}

func withStep(f RecipeForm) RecipeForm {
	f = unrefused(f)
	f.Steps = append(f.Steps, "")
	return f
}

func unrefused(f RecipeForm) RecipeForm {
	f.Errs, f.Confirm = map[string]string{}, false
	for i := range f.Ingredients {
		row := &f.Ingredients[i]
		row.Errs, row.Ingredient.Errs, row.Ingredient.Nutrition.Errs = nil, nil, nil
	}
	return f
}

func URL(id int64) string { return "/recipes/" + strconv.FormatInt(id, 10) }

func recipeDraftURL(id int64) string { return "/recipe-drafts/" + strconv.FormatInt(id, 10) }
