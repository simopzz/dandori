package kitchen

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// MovementSaved is the event that tells a page listing stock to list it again: the
// Kitchen page, and Today's put-away list.
const MovementSaved = "movement-saved"

// Why a write to the kitchen is refused; the fields refused follow.
const (
	refusedCount        httpx.Refusal = "Count refused"
	refusedPortions     httpx.Refusal = "Portions refused"
	refusedPortionCount httpx.Refusal = "Count of Portions refused"
	refusedPortionMove  httpx.Refusal = "Move of Portions refused"
	refusedMove         httpx.Refusal = "Move refused"
)

type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
}

func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	now, q := h.Clock.Now(), strings.TrimSpace(r.URL.Query().Get("q"))
	contents, err := h.Service.Searched(r.Context(), now, q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "add up the Kitchen Ledger", err)
		return
	}
	f, err := h.startCount(r.Context(), now, url.Values{})
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a Count", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, page(now, contents, f, q))
}

// ShowContents is swapped in as the User types, and after each write to the
// Kitchen Ledger.
func (h Handlers) ShowContents(w http.ResponseWriter, r *http.Request) {
	now, q := h.Clock.Now(), strings.TrimSpace(r.URL.Query().Get("q"))
	contents, err := h.Service.Searched(r.Context(), now, q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "add up the Kitchen Ledger", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, contentsList(now, contents, q))
}

// ShowMovements is for a browser without htmx.
func (h Handlers) ShowMovements(w http.ResponseWriter, r *http.Request) {
	if item := h.stockItemMovements(w, r); item != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, movementsPage(h.Clock.Now(), *item))
	}
}

func (h Handlers) ShowMovementsSheet(w http.ResponseWriter, r *http.Request) {
	if item := h.stockItemMovements(w, r); item != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, movementsBody(h.Clock.Now(), *item, true))
	}
}

// stockItemMovements answers `r` itself, and is nil, for no such Ingredient or Storage
// Location, or on a failure.
func (h Handlers) stockItemMovements(w http.ResponseWriter, r *http.Request) *StockItemMovements {
	id, err := strconv.ParseInt(r.URL.Query().Get("ingredient"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	location := domain.StorageLocation(r.URL.Query().Get("location"))
	item, err := h.Service.StockItemMovements(r.Context(), id, location, h.Clock.Now().Location())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Stock Item's Movements", err)
		return nil
	}
	if item == nil {
		http.NotFound(w, r)
	}
	return item
}

// ShowCount is for a browser without htmx.
func (h Handlers) ShowCount(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	f, err := h.startCount(r.Context(), now, r.URL.Query())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a Count", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, countPage(now, f))
}

func (h Handlers) ShowCountSheet(w http.ResponseWriter, r *http.Request) {
	f, err := h.startCount(r.Context(), h.Clock.Now(), r.URL.Query())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a Count", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, countBody(f, true))
}

func (h Handlers) ShowCountList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	found, staple, err := h.Service.CountableIngredients(r.Context(), web.LanguageOf(r.Context()), q)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Ingredients to count", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, foundList(found, staple, q))
}

// Posted from the sheet by htmx, Count answers with the sheet's body, cleared, so the
// sheet stays open for the next one. A plain post lands on the Count page.
func (h Handlers) Count(w http.ResponseWriter, r *http.Request) {
	ctx, now := r.Context(), h.Clock.Now()
	id, err := strconv.ParseInt(r.PostFormValue("ingredient"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rec, err := h.Service.Count(ctx, now, id, domain.StorageLocation(r.PostFormValue("location")), r.PostFormValue("stated"), r.PostFormValue("note"))
	switch {
	case err != nil && !errors.Is(err, ErrStaple):
		httpx.ServerError(w, r, h.Log, "save a Count", err)
		return
	case rec == nil:
		http.NotFound(w, r)
		return
	}
	ing := rec.Ingredient
	f := postedCountForm(r, ing, rec.Problems)
	if errors.Is(err, ErrStaple) {
		f.Errs["stated"] = web.Tf(ctx, msgStaple, ing.Name)
	}
	if len(f.Errs) > 0 {
		f.Believed = rec.QuantityByLocation
		httpx.Refused(r, refusedCount, f.Errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: countPage(now, f), Fragment: countBody(f, true)}.Write(w, r, h.Log)
		return
	}
	a := web.Answer{
		Trigger: MovementSaved, RedirectTo: cmp.Or(string(f.Back), "/kitchen/count"),
		Notice: web.Tf(ctx, msgCounted, ing.Name, web.Quantity(ctx, rec.Movement.Stated, ing.Unit), web.T(ctx, web.InLocations[rec.Movement.StockKey.Location])),
	}
	if !a.Redirects(r) {
		cleared, err := h.startCount(ctx, now, nil)
		if err != nil {
			httpx.ServerError(w, r, h.Log, "start a Count", err)
			return
		}
		a.Fragment = countBody(cleared, true)
	}
	a.Write(w, r, h.Log)
}

// ShowPortions is for a browser without htmx.
func (h Handlers) ShowPortions(w http.ResponseWriter, r *http.Request) {
	httpx.Render(w, r, h.Log, http.StatusOK, portionsPage(h.Clock.Now(), PortionsForm{}))
}

func (h Handlers) ShowPortionsSheet(w http.ResponseWriter, r *http.Request) {
	httpx.Render(w, r, h.Log, http.StatusOK, portionsForm(PortionsForm{}, true))
}

func (h Handlers) AddPortions(w http.ResponseWriter, r *http.Request) {
	ctx, now := r.Context(), h.Clock.Now()
	typed, nutrition := postedPortions(r)
	p, problems, err := h.Service.AddPortions(ctx, now, typed)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "add Portions", err)
		return
	}
	if len(problems) > 0 {
		f := refusedPortionsForm(ctx, typed, nutrition, problems)
		httpx.Refused(r, refusedPortions, f.refusedErrs())
		web.Answer{Status: http.StatusUnprocessableEntity, Page: portionsPage(now, f), Fragment: portionsForm(f, true)}.Write(w, r, h.Log)
		return
	}
	web.Answer{
		Trigger: MovementSaved + ", " + web.CloseSheet, RedirectTo: "/kitchen",
		Notice: web.Tf(ctx, msgAddedPortions, p.Name, p.HowMany, web.T(ctx, web.ToLocations[p.Location])),
	}.Write(w, r, h.Log)
}

// askedLot answers `r` itself, `ok` false, when it asks for none.
func askedLot(w http.ResponseWriter, r *http.Request, portion, location string) (_ domain.LotKey, ok bool) {
	id, err := strconv.ParseInt(portion, 10, 64)
	key := domain.LotKey{PortionID: id, Location: domain.StorageLocation(location)}
	if err != nil || !slices.Contains(domain.StorageLocations, key.Location) {
		http.NotFound(w, r)
		return domain.LotKey{}, false
	}
	return key, true
}

// lotMovements answers `r` itself, and is nil, for no such Portion, or on a failure.
func (h Handlers) lotMovements(w http.ResponseWriter, r *http.Request) *LotMovements {
	key, ok := askedLot(w, r, r.URL.Query().Get("portion"), r.URL.Query().Get("location"))
	if !ok {
		return nil
	}
	item, err := h.Service.LotMovements(r.Context(), h.Clock.Now(), key)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Portion Lot's Movements", err)
		return nil
	}
	if item == nil {
		http.NotFound(w, r)
	}
	return item
}

// ShowLotMovements is for a browser without htmx.
func (h Handlers) ShowLotMovements(w http.ResponseWriter, r *http.Request) {
	if item := h.lotMovements(w, r); item != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, lotMovementsPage(h.Clock.Now(), *item))
	}
}

func (h Handlers) ShowLotMovementsSheet(w http.ResponseWriter, r *http.Request) {
	if item := h.lotMovements(w, r); item != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, lotMovementsBody(h.Clock.Now(), *item, true))
	}
}

// A Lot holding none can't be counted or moved: startLotForm then answers `r` itself and
// is nil, as on a failure.
func (h Handlers) startLotForm(w http.ResponseWriter, r *http.Request) *PortionLotForm {
	key, ok := askedLot(w, r, r.URL.Query().Get("portion"), r.URL.Query().Get("location"))
	if !ok {
		return nil
	}
	lot, err := h.Service.PortionLot(r.Context(), h.Clock.Now(), key)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a form for a Portion Lot", err)
		return nil
	}
	if lot == nil || lot.Count() == 0 {
		http.NotFound(w, r)
		return nil
	}
	return &PortionLotForm{PortionID: key.PortionID, Lot: *lot}
}

// ShowPortionCount is for a browser without htmx.
func (h Handlers) ShowPortionCount(w http.ResponseWriter, r *http.Request) {
	if f := h.startLotForm(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, portionCountPage(h.Clock.Now(), *f))
	}
}

func (h Handlers) ShowPortionCountSheet(w http.ResponseWriter, r *http.Request) {
	if f := h.startLotForm(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, portionCountForm(*f, true))
	}
}

// planning saves every Count of Portions, then answers with AnswerPortionCount; `ended`
// says what of planning it ended, "" for nothing. One that recorded nothing
// confirms nothing.
func (h Handlers) AnswerPortionCount(w http.ResponseWriter, r *http.Request, key domain.LotKey, rec *PortionLotWrite, err error, ended string) {
	ctx, now := r.Context(), h.Clock.Now()
	switch {
	case err != nil:
		httpx.ServerError(w, r, h.Log, "save a Count of Portions", err)
		return
	case rec == nil:
		http.NotFound(w, r)
		return
	}
	if problem, refused := rec.Problems["stated"]; refused {
		f := postedLotForm(r, key.PortionID, rec.Lot, "stated")
		f.Errs["stated"] = web.T(ctx, web.ProblemMessage(problem, portionCountProblemMessages))
		httpx.Refused(r, refusedPortionCount, f.Errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: portionCountPage(now, f), Fragment: portionCountForm(f, true)}.Write(w, r, h.Log)
		return
	}
	var notice string
	if len(rec.Movement.PortionIDs) > 0 {
		notice = web.Tf(ctx, msgCounted, rec.Lot.Name, web.Quantity(ctx, rec.Movement.Stated, domain.PortionUnit), web.T(ctx, web.InLocations[key.Location])) + ended
	}
	web.Answer{Trigger: MovementSaved + ", " + web.CloseSheet, RedirectTo: "/kitchen", Notice: notice}.Write(w, r, h.Log)
}

// startLotMove starts with all of the Lot.
func (h Handlers) startLotMove(w http.ResponseWriter, r *http.Request) *PortionLotForm {
	f := h.startLotForm(w, r)
	if f != nil {
		f.HowMany = strconv.Itoa(f.Lot.Count())
	}
	return f
}

// ShowPortionMove is for a browser without htmx.
func (h Handlers) ShowPortionMove(w http.ResponseWriter, r *http.Request) {
	if f := h.startLotMove(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, portionMovePage(h.Clock.Now(), *f))
	}
}

func (h Handlers) ShowPortionMoveSheet(w http.ResponseWriter, r *http.Request) {
	if f := h.startLotMove(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, portionMoveForm(*f, true))
	}
}

func (h Handlers) AnswerPortionMove(w http.ResponseWriter, r *http.Request, key domain.LotKey, rec *PortionLotWrite, err error, ended string) {
	ctx, now := r.Context(), h.Clock.Now()
	switch {
	case err != nil:
		httpx.ServerError(w, r, h.Log, "save a move of Portions", err)
		return
	case rec == nil:
		http.NotFound(w, r)
		return
	}
	if len(rec.Problems) > 0 {
		f := postedLotForm(r, key.PortionID, rec.Lot, "quantity")
		f.Errs = moveErrs(ctx, rec.Problems, web.Tf(ctx, msgPortionsMoreThanHeld, rec.Lot.Count()), portionMoveProblemMessages)
		if f.Errs["to"] != "" {
			f.To = ""
		}
		httpx.Refused(r, refusedPortionMove, f.Errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: portionMovePage(now, f), Fragment: portionMoveForm(f, true)}.Write(w, r, h.Log)
		return
	}
	web.Answer{
		Trigger: MovementSaved + ", " + web.CloseSheet, RedirectTo: "/kitchen",
		Notice: web.Tf(ctx, msgMovedPortions, rec.Lot.Name, len(rec.Movement.PortionIDs), web.T(ctx, web.ToLocations[rec.Movement.To])) + ended,
	}.Write(w, r, h.Log)
}

// ShowMove is for a browser without htmx.
func (h Handlers) ShowMove(w http.ResponseWriter, r *http.Request) {
	if f := h.startMove(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, movePage(h.Clock.Now(), *f))
	}
}

func (h Handlers) ShowMoveSheet(w http.ResponseWriter, r *http.Request) {
	if f := h.startMove(w, r); f != nil {
		httpx.Render(w, r, h.Log, http.StatusOK, moveForm(*f, true))
	}
}

// startMove starts the move with all the Stock Item holds. One holding nothing can't be
// moved: startMove then answers `r` itself and is nil, as on a failure.
func (h Handlers) startMove(w http.ResponseWriter, r *http.Request) *MoveForm {
	id, err := strconv.ParseInt(r.URL.Query().Get("ingredient"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	stock, err := h.Service.IngredientStock(r.Context(), h.Clock.Now(), id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "start a move", err)
		return nil
	}
	from := domain.StorageLocation(r.URL.Query().Get("location"))
	if stock == nil || stock.QuantityByLocation[from] <= 0 {
		http.NotFound(w, r)
		return nil
	}
	return &MoveForm{
		Ingredient: stock.Ingredient, From: from, Believed: stock.QuantityByLocation,
		Quantity: strconv.FormatFloat(stock.QuantityByLocation[from].Number(), 'f', -1, 64), Back: backOf(r.URL.Query()),
	}
}

func (h Handlers) Move(w http.ResponseWriter, r *http.Request) {
	ctx, now := r.Context(), h.Clock.Now()
	id, err := strconv.ParseInt(r.PostFormValue("ingredient"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	from := domain.StorageLocation(r.PostFormValue("location"))
	if !slices.Contains(domain.StorageLocations, from) {
		http.NotFound(w, r)
		return
	}
	rec, err := h.Service.Move(ctx, now, id, from, domain.StorageLocation(r.PostFormValue("to")), r.PostFormValue("quantity"), r.PostFormValue("note"))
	switch {
	case err != nil:
		httpx.ServerError(w, r, h.Log, "save a move", err)
		return
	case rec == nil:
		http.NotFound(w, r)
		return
	}
	ing := rec.Ingredient
	if len(rec.Problems) > 0 {
		f := postedMoveForm(r, ing, from, rec.QuantityByLocation, rec.Problems)
		httpx.Refused(r, refusedMove, f.Errs)
		web.Answer{Status: http.StatusUnprocessableEntity, Page: movePage(now, f), Fragment: moveForm(f, true)}.Write(w, r, h.Log)
		return
	}
	web.Answer{
		Trigger: MovementSaved + ", " + web.CloseSheet, RedirectTo: cmp.Or(string(backOf(r.PostForm)), "/kitchen"),
		Notice: web.Tf(ctx, msgMoved, web.Quantity(ctx, rec.Movement.Change, ing.Unit), ing.Name, web.T(ctx, web.ToLocations[rec.Movement.To])),
	}.Write(w, r, h.Log)
}

// startCount chooses the Ingredient only if the User has it and it is no Staple, in
// `location` or else its usual one; otherwise it is the search for `q`.
func (h Handlers) startCount(ctx context.Context, now time.Time, query url.Values) (CountForm, error) {
	f := CountForm{Query: strings.TrimSpace(query.Get("q")), Back: backOf(query)}
	if id, err := strconv.ParseInt(query.Get("ingredient"), 10, 64); err == nil {
		stock, err := h.Service.IngredientStock(ctx, now, id)
		if err != nil {
			return f, err
		}
		if stock != nil && !stock.Ingredient.Staple {
			ing := stock.Ingredient
			f.Ingredient, f.Location, f.Believed = &ing, ing.UsualLocation, stock.QuantityByLocation
			if location := domain.StorageLocation(query.Get("location")); slices.Contains(domain.StorageLocations, location) {
				f.Location = location
			}
			return f, nil
		}
	}
	var err error
	f.Found, f.Staple, err = h.Service.CountableIngredients(ctx, web.LanguageOf(ctx), f.Query)
	return f, err
}
