// Package kitchen is the Kitchen page: the Kitchen Contents, a Stock Item's Movements,
// and Counts and moves, each a transaction over the Ingredients and the Ledger.
package kitchen

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/ledger"
)

// ErrStaple is a Count refused for a Staple, which no Stock Item holds.
var ErrStaple = errors.New("a Staple is never counted")

type Service struct {
	pool                *pgxpool.Pool
	ingredients         *ingredients.Service
	nextSlotByPortionID NextSlotByPortionID
}

// NextSlotByPortionID is the Slot after `now` each Portion fills, by its id. planning
// owns Plans and depends on this feature, so app gives it.
type NextSlotByPortionID func(ctx context.Context, q db.Querier, now time.Time) (map[int64]domain.Slot, error)

func New(pool *pgxpool.Pool, ings *ingredients.Service, nextSlotByPortionID NextSlotByPortionID) *Service {
	return &Service{pool: pool, ingredients: ings, nextSlotByPortionID: nextSlotByPortionID}
}

// HeldStockItem holds more than nothing.
type HeldStockItem struct {
	Ingredient domain.Ingredient
	Location   domain.StorageLocation
	Item       domain.StockItem
}

// Contents' Stock Items and Portion Lots are by Storage Location, then by name.
// NextSlotByPortionID is set only when the Kitchen page asked for it.
type Contents struct {
	StockItems          []HeldStockItem
	Portions            []domain.PortionLot
	NextSlotByPortionID map[int64]domain.Slot
}

func (c Contents) NextSlot(lot domain.PortionLot) (next domain.Slot, ok bool) {
	for _, id := range lot.IDs {
		if s, fills := c.NextSlotByPortionID[id]; fills && (!ok || s.Before(next)) {
			next, ok = s, true
		}
	}
	return next, ok
}

// Searched finds every one for a blank `query` (domain.SearchNames), in their order.
func (s *Service) Searched(ctx context.Context, now time.Time, query string) (Contents, error) {
	var c Contents
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if c, err = loadContents(ctx, tx, now); err != nil {
			return err
		}
		c.StockItems = found(query, c.StockItems, func(h HeldStockItem) string { return h.Ingredient.Name })
		c.Portions = found(query, c.Portions, func(p domain.PortionLot) string { return p.Name })
		if len(c.Portions) == 0 {
			return nil
		}
		c.NextSlotByPortionID, err = s.nextSlotByPortionID(ctx, tx, now)
		return err
	})
	return c, err
}

func found[T any](query string, all []T, name func(T) string) []T {
	names := make([]string, len(all))
	for i, t := range all {
		names[i] = name(t)
	}
	matched := domain.SearchNames(query, names)
	slices.Sort(matched)
	kept := make([]T, len(matched))
	for i, j := range matched {
		kept[i] = all[j]
	}
	return kept
}

func (c Contents) Holds(key domain.StockKey) bool {
	return slices.ContainsFunc(c.StockItems, func(h HeldStockItem) bool {
		return h.Ingredient.ID == key.IngredientID && h.Location == key.Location
	})
}

// Once the Delivery has arrived, PutAway has what the kitchen holds, as a line's Stock
// Item holding nothing can't be moved.
type PutAway struct {
	Lines   []domain.PutAwayLine
	Arrived bool
	Kitchen Contents
}

type MovementNames struct {
	Ingredients  map[int64]domain.Ingredient
	PortionNames map[int64]string
}

func (t MovementNames) NameOf(m domain.Movement) string {
	if len(m.PortionIDs) > 0 {
		return t.PortionNames[m.PortionIDs[0]]
	}
	return t.Ingredients[m.StockKey.IngredientID].Name
}

// Contents leaves out the Slot each Portion fills: Searched has them.
func (s *Service) Contents(ctx context.Context, now time.Time) (Contents, error) {
	var c Contents
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		c, err = loadContents(ctx, tx, now)
		return err
	})
	return c, err
}

func loadContents(ctx context.Context, tx pgx.Tx, now time.Time) (Contents, error) {
	var c Contents
	ings, err := ingredients.LoadIngredients(ctx, tx)
	if err != nil {
		return c, err
	}
	movements, err := ledger.LoadMovements(ctx, tx, now.Location())
	if err != nil {
		return c, err
	}
	portions, err := ledger.LoadPortions(ctx, tx)
	if err != nil {
		return c, err
	}
	l := domain.NewLedger(movements)
	c.Portions = domain.PortionLots(portions, l.PortionLocationsAt(now))
	items := l.StockItemsAt(now)
	for _, location := range domain.StorageLocations {
		for _, ing := range ings {
			item := items[domain.StockKey{IngredientID: ing.ID, Location: location}]
			if item.Held > 0 {
				c.StockItems = append(c.StockItems, HeldStockItem{Ingredient: ing, Location: location, Item: item})
			}
		}
	}
	return c, nil
}

// StockItemMovements' Movements are newest first.
type StockItemMovements struct {
	Ingredient domain.Ingredient
	Location   domain.StorageLocation
	Movements  []domain.MovementAndHeld
}

// HeldAt is nothing before the first Movement. A Movement after `at`, one the clock was
// turned back past, doesn't count.
func (item StockItemMovements) HeldAt(at time.Time) domain.Quantity {
	for _, m := range item.Movements {
		if !m.At.After(at) {
			return m.HeldAfter
		}
	}
	return 0
}

// StockItemMovements is nil if the User has no such Ingredient or `location` is no
// Storage Location. One counted to nothing, or whose Ingredient is now a Staple, keeps
// its Movements.
func (s *Service) StockItemMovements(ctx context.Context, ingredientID int64, location domain.StorageLocation, zone *time.Location) (*StockItemMovements, error) {
	if !slices.Contains(domain.StorageLocations, location) {
		return nil, nil
	}
	var item *StockItemMovements
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		ing, ok, err := ingredients.LoadIngredient(ctx, tx, ingredientID)
		if err != nil || !ok {
			return err
		}
		l, err := ledger.LoadIngredientLedger(ctx, tx, ingredientID, zone)
		if err != nil {
			return err
		}
		touched := l.Movements(domain.StockKey{IngredientID: ingredientID, Location: location})
		slices.Reverse(touched)
		item = &StockItemMovements{Ingredient: ing, Location: location, Movements: touched}
		return nil
	})
	return item, err
}

// A Storage Location no Movement of it has reached has no entry.
type IngredientStock struct {
	Ingredient         domain.Ingredient
	QuantityByLocation map[domain.StorageLocation]domain.Quantity
}

// IngredientStock is nil if the User has no such Ingredient.
func (s *Service) IngredientStock(ctx context.Context, now time.Time, ingredientID int64) (stock *IngredientStock, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := ledger.LoadIngredientLedger(ctx, tx, ingredientID, now.Location())
		if err != nil {
			return err
		}
		stock, err = loadIngredientStock(ctx, tx, l, now, ingredientID)
		return err
	})
	return stock, err
}

// loadIngredientStock reads `l` as a Movement written at `now` would find it.
func loadIngredientStock(ctx context.Context, q db.Querier, l domain.KitchenLedger, now time.Time, ingredientID int64) (*IngredientStock, error) {
	ing, ok, err := ingredients.LoadIngredient(ctx, q, ingredientID)
	if err != nil || !ok {
		return nil, err
	}
	return &IngredientStock{Ingredient: ing, QuantityByLocation: l.IngredientHeldAtWrite(now, ingredientID)}, nil
}

// CountableIngredients leaves Staples out: no Stock Item holds one. When `query` names a
// Staple and nothing else is found, `staple` is its name.
func (s *Service) CountableIngredients(ctx context.Context, l domain.Language, query string) (found []domain.Ingredient, staple string, err error) {
	all, err := s.ingredients.Search(ctx, query)
	if err != nil {
		return nil, "", err
	}
	for _, ing := range all {
		switch {
		case !ing.Staple:
			found = append(found, ing)
		case domain.NormaliseIngredientName(l, ing.Name) == domain.NormaliseIngredientName(l, query):
			staple = ing.Name
		}
	}
	if len(found) > 0 {
		staple = ""
	}
	return found, staple, nil
}

// StockItemWrite is read once the kitchen was held. A field refused records nothing.
type StockItemWrite struct {
	IngredientStock
	Movement domain.Movement
	Problems map[string]domain.Problem
}

// Count reads all once the kitchen is held, so it counts the Kitchen Ledger as it stands,
// not as a form showed it. It is nil if the User has no such Ingredient, and ErrStaple,
// with what was read, for a Staple.
func (s *Service) Count(ctx context.Context, now time.Time, ingredientID int64, location domain.StorageLocation, stated, note string) (rec *StockItemWrite, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		units := map[int64]domain.Unit{}
		return ledger.WriteIngredient(ctx, tx, ingredientID, units, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			stock, err := loadIngredientStock(ctx, tx, l, now, ingredientID)
			if err != nil || stock == nil {
				return nil, err
			}
			units[ingredientID] = stock.Ingredient.Unit
			rec = &StockItemWrite{IngredientStock: *stock}
			q, problems := domain.ParseCount(stock.Ingredient.Unit, location, stated)
			rec.Problems = problems
			switch {
			case len(problems) > 0:
				return nil, nil
			case stock.Ingredient.Staple:
				return nil, ErrStaple
			}
			rec.Movement = l.Count(now, domain.StockKey{IngredientID: ingredientID, Location: location}, q, strings.TrimSpace(note))
			return []domain.Movement{rec.Movement}, nil
		})
	})
	return rec, err
}

// AddPortions writes each Portion a row of its own, and one Movement listing them.
// Refused, as also when the Portion Lot they join can't fit them, it writes nothing and
// says why, by field.
func (s *Service) AddPortions(ctx context.Context, now time.Time, typed map[string]string) (domain.AddedPortions, map[string]domain.Problem, error) {
	p, problems := domain.ParsePortions(typed)
	if len(problems) > 0 {
		return p, problems, nil
	}
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		return ledger.Write(ctx, tx, nil, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) { // Portions alone: no unit
			portions, err := ledger.LoadPortions(ctx, tx)
			if err != nil {
				return nil, err
			}
			lot := domain.LotLike(portions, l.PortionLocationsAtWrite(now), domain.Portion{Name: p.Name, Nutrition: p.Nutrition}, p.Location)
			if problem := lot.CheckFits(p.HowMany); problem != "" {
				problems["how_many"] = problem
				return nil, nil
			}
			ids, err := ledger.SavePortions(ctx, tx, p)
			if err != nil {
				return nil, err
			}
			return []domain.Movement{l.AddPortions(now, p.Location, ids, p.Note)}, nil
		})
	})
	return p, problems, err
}

// loadLot reads `l` as a Movement written at `now` would find it, and is nil if the User
// has no such Portion.
func loadLot(ctx context.Context, q db.Querier, l domain.KitchenLedger, now time.Time, key domain.LotKey) (*domain.PortionLot, []domain.Portion, error) {
	portions, err := ledger.LoadPortions(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	lot, ok := domain.LotOf(portions, l.PortionLocationsAtWrite(now), key)
	if !ok {
		return nil, nil, nil
	}
	return &lot, portions, nil
}

// PortionLot is nil if the User has no such Portion.
func (s *Service) PortionLot(ctx context.Context, now time.Time, key domain.LotKey) (lot *domain.PortionLot, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		movements, err := ledger.LoadMovements(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		lot, _, err = loadLot(ctx, tx, domain.NewLedger(movements), now, key)
		return err
	})
	return lot, err
}

// LotMovements' Movements are newest first. Its Key names the Lot even once it
// holds none.
type LotMovements struct {
	Lot       domain.PortionLot
	Key       domain.LotKey
	Movements []domain.MovementAndHeld
}

// LotMovements is nil if the User has no such Portion.
func (s *Service) LotMovements(ctx context.Context, now time.Time, key domain.LotKey) (item *LotMovements, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		movements, err := ledger.LoadMovements(ctx, tx, now.Location())
		if err != nil {
			return err
		}
		l := domain.NewLedger(movements)
		lot, portions, err := loadLot(ctx, tx, l, now, key)
		if err != nil || lot == nil {
			return err
		}
		touched := l.LotMovements(portions, key)
		slices.Reverse(touched)
		item = &LotMovements{Lot: *lot, Key: key, Movements: touched}
		return nil
	})
	return item, err
}

// PortionLotWrite is read once the kitchen was held. A field refused records nothing.
type PortionLotWrite struct {
	Lot      domain.PortionLot
	Movement domain.Movement
	Problems map[string]domain.Problem
}

// LedgerWrite is a write to the signed-in User's Kitchen Ledger in the making, holding
// the kitchen in Tx at Now: the Ledger it reads, their Portions, and when the next Slot
// each Portion fills is, by its id. planning, which owns the Slots and holds the kitchen
// for a Count or move of Portions, gives it.
type LedgerWrite struct {
	Tx        pgx.Tx
	Now       time.Time
	Ledger    domain.KitchenLedger
	Portions  []domain.Portion
	SlotTimes map[int64]time.Time
}

// Movements is none when `rec` is nil or lists no Portion.
func (rec *PortionLotWrite) Movements() []domain.Movement {
	if rec == nil || len(rec.Movement.PortionIDs) == 0 {
		return nil
	}
	return []domain.Movement{rec.Movement}
}

// writeLot is nil if the User has no such Portion.
func writeLot(w LedgerWrite, key domain.LotKey, write func(*PortionLotWrite) error) (*PortionLotWrite, error) {
	lot, ok := domain.LotOf(w.Portions, w.Ledger.PortionLocationsAtWrite(w.Now), key)
	if !ok {
		return nil, nil
	}
	rec := &PortionLotWrite{Lot: lot}
	return rec, write(rec)
}

// Counting up saves the Portions it adds; counting down takes those without a Slot first,
// then the one with the latest Slot. A Count of nothing where nothing is held, as from a
// form another write has overtaken, records nothing. It is nil if the User has no
// such Portion.
func CountPortions(ctx context.Context, w LedgerWrite, key domain.LotKey, stated, note string) (*PortionLotWrite, error) {
	return writeLot(w, key, func(rec *PortionLotWrite) (err error) {
		q, problems := domain.ParsePortionCount(key.Location, stated)
		if rec.Problems = problems; len(problems) > 0 {
			return nil
		}
		var added []int64
		if more := rec.Lot.MoreAlike(q); more.HowMany > 0 {
			if added, err = ledger.SavePortions(ctx, w.Tx, more); err != nil {
				return err
			}
		}
		rec.Movement = w.Ledger.CountPortions(w.Now, rec.Lot, q, added, w.SlotTimes, strings.TrimSpace(note))
		return nil
	})
}

// A move domain.KitchenLedger.MovePortions refuses is a problem of its quantity.
func MovePortions(w LedgerWrite, key domain.LotKey, to domain.StorageLocation, moved, note string) (*PortionLotWrite, error) {
	return writeLot(w, key, func(rec *PortionLotWrite) error {
		q, problems := domain.ParseMove(domain.PortionUnit, key.Location, to, moved)
		if rec.Problems = problems; len(problems) > 0 {
			return nil
		}
		like := domain.Portion{Name: rec.Lot.Name, Nutrition: rec.Lot.Nutrition}
		target := domain.LotLike(w.Portions, w.Ledger.PortionLocationsAtWrite(w.Now), like, to)
		var problem domain.Problem
		if rec.Movement, problem = w.Ledger.MovePortions(w.Now, rec.Lot, target, q, strings.TrimSpace(note)); problem != "" {
			rec.Problems["quantity"] = problem
		}
		return nil
	})
}

// Move reads all once the kitchen is held, so it is checked against the Kitchen Ledger as
// it stands, not as a form showed it; one domain.CheckMove refuses is a problem of its
// quantity. It is nil if the User has no such Ingredient.
func (s *Service) Move(ctx context.Context, now time.Time, ingredientID int64, from, to domain.StorageLocation, moved, note string) (rec *StockItemWrite, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		units := map[int64]domain.Unit{}
		return ledger.WriteIngredient(ctx, tx, ingredientID, units, now.Location(), func(l domain.KitchenLedger) ([]domain.Movement, error) {
			stock, err := loadIngredientStock(ctx, tx, l, now, ingredientID)
			if err != nil || stock == nil {
				return nil, err
			}
			units[ingredientID] = stock.Ingredient.Unit
			rec = &StockItemWrite{IngredientStock: *stock}
			q, problems := domain.ParseMove(stock.Ingredient.Unit, from, to, moved)
			if rec.Problems = problems; len(problems) > 0 {
				return nil, nil
			}
			var problem domain.Problem
			if rec.Movement, problem = l.Move(now, domain.StockKey{IngredientID: ingredientID, Location: from}, to, q, strings.TrimSpace(note)); problem != "" {
				rec.Problems["quantity"] = problem
				return nil, nil
			}
			return []domain.Movement{rec.Movement}, nil
		})
	})
	return rec, err
}
