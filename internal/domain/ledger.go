package domain

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Quantity is how much of an Ingredient, in its Unit, as a whole number of tenths: what a
// Stock Item holds, or a Movement's change, which may be below nothing. Tenths add up
// exactly, as the floats a piece's decimal place would be don't.
type Quantity int64

// tenths is how many of a Quantity make one of its Unit.
const tenths = 10

// maxQuantity bounds a quantity the User states: no kitchen holds a tonne of anything.
const maxQuantity = 1000000

// Number is `q` in its Unit.
func (q Quantity) Number() float64 { return float64(q) / tenths }

// RoundUp is `q` rounded up to a whole one of its Unit.
func (q Quantity) RoundUp() Quantity { return (q + tenths - 1) / tenths * tenths }

// QuantityOf is the Quantity of `v` in its Unit, as Number gives it.
func QuantityOf(v float64) Quantity { return Quantity(math.Round(v * tenths)) }

// ParseQuantity reads a quantity of `unit` as `typed`, with a point or a comma: grams and
// millilitres are whole numbers, pieces have one decimal place, and nothing is negative.
func ParseQuantity(unit Unit, typed string) (Quantity, Problem) {
	typed = strings.ReplaceAll(strings.TrimSpace(typed), ",", ".")
	if typed == "" {
		return 0, Required
	}
	v, err := strconv.ParseFloat(typed, 64)
	switch {
	case err != nil || math.IsNaN(v) || math.IsInf(v, 0):
		return 0, NotANumber
	case v < 0:
		return 0, Negative
	case v >= maxQuantity:
		return 0, TooLarge
	case unit != Pieces && v != math.Trunc(v):
		return 0, NotWhole
	case math.Abs(v*tenths-math.Round(v*tenths)) > 1e-9:
		return 0, TooPrecise
	}
	return QuantityOf(v), ""
}

// Cause is the kind of thing that caused a Movement. The Kitchen Ledger stores it as
// data, so a page can tell it in the User's Language.
type Cause string

// The Causes of a Movement.
const (
	// Counted is the Cause of a Count.
	Counted Cause = "counted"
	// Moved is the Cause of a move.
	Moved Cause = "moved"
	// MarkedStaple is the Cause of the Count to nothing that marking its Ingredient a
	// Staple makes of each Stock Item holding some of it.
	MarkedStaple Cause = "staple"
	// Added is the Cause of Portions no Prep Session produced, which the User adds.
	Added Cause = "added"
	// Delivered is the Cause of what a Delivery put away adds to a Stock Item.
	Delivered Cause = "delivered"
	// UsedUp is the Cause of what a Prep Session takes from a Stock Item.
	UsedUp Cause = "used_up"
	// Prepared is the Cause of the Portions a Prep Session prepares in one
	// Storage Location.
	Prepared Cause = "prepared"
	// PortionEaten is the Cause of the Portion filling a Slot leaving the kitchen.
	PortionEaten Cause = "eaten"
	// Thawed is the Cause of the evening's move, freezer to fridge, of frozen food the
	// next day's Plan needs.
	Thawed Cause = "thawed"
)

// moves says whether a Movement of cause `c` is a move: from Key to To.
func (c Cause) moves() bool { return c == Moved || c == Thawed }

// Sets says whether a Movement of cause `c` sets what its Stock Item holds to what was
// stated, keeping what Dandori believed before it, as a Count does.
func (c Cause) Sets() bool { return c == Counted || c == MarkedStaple }

// Why a move is refused.
const (
	NothingMoved Problem = "nothing moved"
	MoreThanHeld Problem = "more than held"
	TooManyAlike Problem = "too many alike"
)

// StockKey identifies a Stock Item: there is one per Ingredient and Storage Location.
type StockKey struct {
	IngredientID int64
	Location     StorageLocation
}

// Movement is one change to what the kitchen holds. A move is one Movement: Key is the
// Stock Item it comes from, To the Storage Location it goes to, and Change, above
// nothing, how much goes.
type Movement struct {
	At     time.Time
	Key    StockKey
	To     StorageLocation
	Change Quantity
	Cause  Cause
	// PortionIDs are the ids of the Portions a Movement of them touches, in Key's Storage
	// Location, with no Ingredient in Key; it is empty for a Movement of a Stock Item.
	PortionIDs []int64
	// Believed is what a Count, or the Count to nothing a Staple makes, kept of what
	// Dandori believed before it, and Stated what it was told the Stock Item holds.
	Believed, Stated Quantity
	// Note is the User's, if any.
	Note string
	// PrepSessionID is the id of the Prep Session an assumed Movement comes from, 0 for
	// none, and Slot the Slot it is assumed at, zero for none: its time may be
	// later (WriteAt).
	PrepSessionID int64
	Slot          Slot
}

// StockMovement is a Movement of one Stock Item with what it held before and after.
type StockMovement struct {
	Movement
	Before, After Quantity
}

// StockItem is what one Ingredient's Movements in one Storage Location add up to.
type StockItem struct {
	Held Quantity
	// Counted is when it was last counted; it is zero if it never was.
	Counted time.Time
}

// CheckMove says why a move of `moved` is refused from a Stock Item holding `held`, if
// it is.
func CheckMove(held, moved Quantity) Problem {
	switch {
	case moved <= 0:
		return NothingMoved
	case moved > held:
		return MoreThanHeld
	}
	return ""
}

// ParseCount reads a Count of `unit` as the User typed it: the Storage Location it is of
// and the quantity they state is there, and problems, why each field is refused, by
// field, if any is.
func ParseCount(unit Unit, location StorageLocation, stated string) (Quantity, map[string]Problem) {
	problems := map[string]Problem{}
	if !slices.Contains(StorageLocations, location) {
		problems["location"] = Required
	}
	q, problem := ParseQuantity(unit, stated)
	if problem != "" {
		problems["stated"] = problem
	}
	return q, problems
}

// ParseMove reads `moved`, the quantity of `unit` to move from `from` to `to`, another
// Storage Location: the quantity, and problems, why each field is refused, by field, if
// any is.
func ParseMove(unit Unit, from, to StorageLocation, moved string) (Quantity, map[string]Problem) {
	problems := map[string]Problem{}
	if to == from || !slices.Contains(StorageLocations, to) {
		problems["to"] = Required
	}
	q, problem := ParseQuantity(unit, moved)
	if problem != "" {
		problems["quantity"] = problem
	}
	return q, problems
}

// after is what the Stock Item `key` holds after `m`, from `held` before it; `touches` is
// false if `m` leaves `key` alone. A move touches both of its Stock Items, and a Count
// stands: it sets its Stock Item to what was stated, whatever came before it.
func (m Movement) after(key StockKey, held Quantity) (_ Quantity, touches bool) {
	switch {
	case m.Key == key && m.Cause.Sets():
		return m.Stated, true
	case m.Key == key && m.Cause.moves():
		return held - m.Change, true
	case m.Key == key:
		return held + m.Change, true
	case m.Cause.moves() && m.Key.IngredientID == key.IngredientID && m.To == key.Location:
		return held + m.Change, true
	}
	return held, false
}

// Ledger is the Kitchen Ledger: its Movements in the order they happened, those of one
// moment in the order they were recorded. It adds them up one way, so what the kitchen
// holds at a moment and a Stock Item's Movements agree. It knows the latest Movement's
// time, which a Ledger of one Ingredient's Movements may not hold.
type Ledger struct {
	movements []Movement
	latest    time.Time
}

// NewLedger is the Ledger of `movements`, in the order they happened.
func NewLedger(movements []Movement) Ledger {
	l := Ledger{movements: movements}
	if n := len(movements); n > 0 {
		l.latest = movements[n-1].At
	}
	return l
}

// IngredientLedger is the Ledger of one Ingredient's `movements`, in the order they
// happened, where the latest Movement of any happened at `latest`. It adds up and writes
// only that Ingredient's Stock Items, and writes after `latest` as a whole Ledger would.
func IngredientLedger(movements []Movement, latest time.Time) Ledger {
	return Ledger{movements: movements, latest: latest}
}

// At is what the kitchen holds at a moment, by Stock Item. One Movement at that very
// moment counts.
func (l Ledger) At(at time.Time) map[StockKey]StockItem {
	items := map[StockKey]StockItem{}
	for _, m := range l.movements {
		if m.At.After(at) || len(m.PortionIDs) > 0 {
			continue
		}
		keys := []StockKey{m.Key}
		if m.Cause.moves() {
			keys = append(keys, StockKey{IngredientID: m.Key.IngredientID, Location: m.To})
		}
		for _, key := range keys {
			item := items[key]
			item.Held, _ = m.after(key, item.Held)
			items[key] = item
		}
		if m.Cause == Counted {
			item := items[m.Key]
			item.Counted = m.At
			items[m.Key] = item
		}
	}
	return items
}

// PortionsAt is where each Portion the kitchen holds at a moment is, by its id. One a
// Count took is not held, so has no entry.
func (l Ledger) PortionsAt(at time.Time) map[int64]StorageLocation {
	where := map[int64]StorageLocation{}
	for _, m := range l.movements {
		if !m.At.After(at) {
			m.placePortions(where)
		}
	}
	return where
}

// Eaten is the ids of the Portions the Ledger records eaten.
func (l Ledger) Eaten() map[int64]bool {
	eaten := map[int64]bool{}
	for _, m := range l.movements {
		if m.Cause == PortionEaten {
			for _, id := range m.PortionIDs {
				eaten[id] = true
			}
		}
	}
	return eaten
}

// placePortions updates `where` with what `m` does to the Portions it lists: a move takes
// them to To, a Count down or eating removes them, and anything else puts them in
// Key's place.
func (m Movement) placePortions(where map[int64]StorageLocation) {
	for _, id := range m.PortionIDs {
		switch {
		case m.Cause.moves():
			where[id] = m.To
		case m.Change < 0:
			delete(where, id)
		default:
			where[id] = m.Key.Location
		}
	}
}

// HeldAt is what each Storage Location holds of the Ingredient `ingredientID` at `at`. A
// Storage Location no Movement of it has reached has no entry.
func (l Ledger) HeldAt(at time.Time, ingredientID int64) map[StorageLocation]Quantity {
	held := make(map[StorageLocation]Quantity, len(StorageLocations))
	for key, item := range l.At(at) {
		if key.IngredientID == ingredientID {
			held[key.Location] = item.Held
		}
	}
	return held
}

// Movements is every Movement that touched the Stock Item `key`, in the order they
// happened, with what it held before and after each. A Count, and a Staple's Count to
// nothing, shows what it believed before it.
func (l Ledger) Movements(key StockKey) []StockMovement {
	var (
		touched []StockMovement
		held    Quantity
	)
	for _, m := range l.movements {
		after, touches := m.after(key, held)
		if !touches {
			continue
		}
		before := held
		if m.Cause.Sets() {
			before = m.Believed
		}
		touched = append(touched, StockMovement{Movement: m, Before: before, After: after})
		held = after
	}
	return touched
}

// WriteAt is when a Movement written at `now`, with the kitchen held, happens: `now`, or
// the last Movement's time if that is later, as when one that overlapped it took hold of
// the kitchen first with a clock ahead. So it is checked against the whole Kitchen
// Ledger, and comes after it.
func (l Ledger) WriteAt(now time.Time) time.Time {
	if l.latest.After(now) {
		return l.latest
	}
	return now
}

// Count is the Count, written at `now`, that the Stock Item `key` holds `stated`, with
// the User's `note`: a Movement of the difference from what the Ledger believes, which
// keeps both. One that changes nothing is a Count like any other.
func (l Ledger) Count(now time.Time, key StockKey, stated Quantity, note string) Movement {
	at := l.WriteAt(now)
	believed := l.At(at)[key].Held
	return Movement{At: at, Key: key, Change: stated - believed, Cause: Counted, Believed: believed, Stated: stated, Note: note}
}

// Deliver is the Movements, written at `now`, of putting a Delivery away as `put`: each
// adds its line to its Stock Item.
func (l Ledger) Deliver(now time.Time, put []PutAwayLine) []Movement {
	at := l.WriteAt(now)
	delivered := make([]Movement, len(put))
	for i, p := range put {
		delivered[i] = Movement{At: at, Key: StockKey{IngredientID: p.Ingredient.ID, Location: p.Location}, Change: p.Quantity, Cause: Delivered}
	}
	return delivered
}

// AddPortions is the one Movement, written at `now`, that adds the Portions `portionIDs`
// to `location`, with the User's `note`.
func (l Ledger) AddPortions(now time.Time, location StorageLocation, portionIDs []int64, note string) Movement {
	return Movement{
		At: l.WriteAt(now), Key: StockKey{Location: location}, PortionIDs: portionIDs,
		Change: QuantityOf(float64(len(portionIDs))), Cause: Added, Note: note,
	}
}

// CountPortions is the one Movement, written at `now`, of a Count that `g` holds
// `stated`, with the User's `note`, which keeps what was believed and stated. It lists
// the Portions `added` if `stated` is more than `g` holds, which are added; those it
// takes if less, as `g.takes` picks them from `slots`; and all of `g` if it is the same,
// so the Movement is still `g`'s.
func (l Ledger) CountPortions(now time.Time, g PortionLot, stated Quantity, added []int64, slots map[int64]time.Time, note string) Movement {
	listed := g.IDs
	switch change := stated - g.held(); {
	case change > 0:
		listed = added
	case change < 0:
		listed = g.takes(int((-change).Number()), slots)
	}
	return Movement{
		At: l.WriteAt(now), Key: StockKey{Location: g.Location}, PortionIDs: listed,
		Change: stated - g.held(), Cause: Counted, Believed: g.held(), Stated: stated, Note: note,
	}
}

// MovePortions is the one Movement, written at `now`, that moves `moved` of the oldest
// Portions of `g` to join the Portion Lot `target`, with the User's `note`. When
// CheckMove refuses it against what `g` holds, or `target` can't fit them, `problem` says
// why and there is no move.
func (l Ledger) MovePortions(now time.Time, g, target PortionLot, moved Quantity, note string) (_ Movement, problem Problem) {
	if problem = CheckMove(g.held(), moved); problem != "" {
		return Movement{}, problem
	}
	n := int(moved.Number())
	if problem = target.CheckFits(n); problem != "" {
		return Movement{}, problem
	}
	return Movement{
		At: l.WriteAt(now), Key: StockKey{Location: g.Location}, To: target.Location, PortionIDs: g.IDs[:n],
		Change: moved, Cause: Moved, Note: note,
	}, ""
}

// LotMovements is the Movements of the Portion Lot `key` names, in the order they
// happened, with what it held before and after each, from when the oldest Portion it
// holds now arrived there.
func (l Ledger) LotMovements(portions []Portion, key LotKey) []StockMovement {
	alike := map[int64]bool{}
	if i := slices.IndexFunc(portions, func(p Portion) bool { return p.ID == key.PortionID }); i >= 0 {
		for _, p := range portions {
			alike[p.ID] = portions[i].alike(p)
		}
	}
	var touched []StockMovement
	where, arrived := map[int64]StorageLocation{}, map[int64]int{}
	heldHere := func() (held int) {
		for _, at := range where {
			if at == key.Location {
				held++
			}
		}
		return held
	}
	for _, m := range l.movements {
		if !slices.ContainsFunc(m.PortionIDs, func(id int64) bool { return alike[id] }) {
			continue
		}
		was, before := maps.Clone(where), heldHere()
		m.placePortions(where)
		if m.Key.Location != key.Location && m.To != key.Location {
			continue
		}
		for _, id := range m.PortionIDs {
			if where[id] == key.Location && was[id] != key.Location {
				arrived[id] = len(touched)
			}
		}
		touched = append(touched, StockMovement{Movement: m, Before: portionCount(before), After: portionCount(heldHere())})
	}
	start := len(touched)
	for id, at := range arrived {
		if where[id] == key.Location {
			start = min(start, at)
		}
	}
	return touched[start:]
}

// Move is the move, written at `now`, of `moved` from the Stock Item `key` to the Storage
// Location `to`, with the User's `note`. When CheckMove refuses it against what `key`
// holds then, `problem` says why and there is no move.
func (l Ledger) Move(now time.Time, key StockKey, to StorageLocation, moved Quantity, note string) (_ Movement, problem Problem) {
	at := l.WriteAt(now)
	if problem = CheckMove(l.At(at)[key].Held, moved); problem != "" {
		return Movement{}, problem
	}
	return Movement{At: at, Key: key, To: to, Change: moved, Cause: Moved, Note: note}, ""
}

// CountToNothing is the Count to nothing, written at `now`, that marking the Ingredient
// `ingredientID` a Staple makes of each Stock Item holding some of it, in Storage
// Location order: each keeps what it believed and states nothing.
func (l Ledger) CountToNothing(now time.Time, ingredientID int64) []Movement {
	at := l.WriteAt(now)
	items := l.At(at)
	var counted []Movement
	for _, location := range StorageLocations {
		key := StockKey{IngredientID: ingredientID, Location: location}
		if held := items[key].Held; held > 0 {
			counted = append(counted, Movement{At: at, Key: key, Change: -held, Cause: MarkedStaple, Believed: held})
		}
	}
	return counted
}
