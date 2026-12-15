package domain

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Quantity is in tenths of an Ingredient's Unit, which add up exactly where floats
// wouldn't. A Movement's change may be below nothing.
type Quantity int64

const tenths = 10

// maxQuantity bounds a quantity the User states: no kitchen holds a tonne of anything.
const maxQuantity = 1000000

func (q Quantity) Number() float64 { return float64(q) / tenths }

func (q Quantity) RoundUp() Quantity { return (q + tenths - 1) / tenths * tenths }

func QuantityOf(v float64) Quantity { return Quantity(math.Round(v * tenths)) }

// ParseQuantity takes whole grams and millilitres, and pieces to one decimal place, with
// a point or a comma.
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

// Cause is stored as data, so a page can tell it in the User's Language.
type Cause string

const (
	Counted Cause = "counted"
	Moved   Cause = "moved"
	// MarkedStaple is of the Count to nothing that marking an Ingredient a Staple makes
	// of each Stock Item holding some.
	MarkedStaple Cause = "staple"
	// Added is of Portions no Prep Session produced, which the User adds.
	Added     Cause = "added"
	Delivered Cause = "delivered"
	// UsedUp is of what a Prep Session takes from a Stock Item.
	UsedUp Cause = "used_up"
	// Prepared is of the Portions a Prep Session prepares in one Storage Location.
	Prepared Cause = "prepared"
	// PortionEaten is of the Portion filling a Slot, as assumed, or of what a swap ate
	// there instead: a Portion, or Stock Items.
	PortionEaten Cause = "eaten"
	// Thawed is of the evening's move, freezer to fridge, of what the next day's
	// Plan needs.
	Thawed Cause = "thawed"
	// NotEaten is of a Portion assumed eaten held again, once a Deviation says it wasn't.
	NotEaten Cause = "not_eaten"
	// Undone is of the inverse of a Deviation's Movement, once it is removed.
	Undone           Cause = "undone"
	PortionDiscarded Cause = "discarded"
	// PortionNotPrepared is of the Stock Items a Prep Session logged not prepared gives
	// back, and of its Portions taken away.
	PortionNotPrepared Cause = "not_prepared"
)

// assumed says whether Dandori takes a Movement of `c` to have happened as planned,
// unless a Deviation reports it.
func (c Cause) assumed() bool {
	return c == Delivered || c == UsedUp || c == Prepared || c == PortionEaten || c == Thawed
}

func (c Cause) moves() bool { return c == Moved || c == Thawed }

// StatesHeld says whether `c` sets what a Stock Item holds to what was stated, as a
// Count does.
func (c Cause) StatesHeld() bool { return c == Counted || c == MarkedStaple }

// Why a move is refused.
const (
	NothingMoved Problem = "nothing moved"
	MoreThanHeld Problem = "more than held"
	TooManyAlike Problem = "too many alike"
)

type StockKey struct {
	IngredientID int64
	Location     StorageLocation
}

// Movement is one change to what the kitchen holds. A move is one Movement, from StockKey
// to To, its Change above nothing.
type Movement struct {
	At       time.Time
	StockKey StockKey
	To       StorageLocation
	Change   Quantity
	Cause    Cause
	// PortionIDs is empty for a Movement of a Stock Item. One of Portions has no
	// Ingredient in StockKey, only their Storage Location.
	PortionIDs []int64
	// Believed is what Dandori believed before a Count, or a Staple's Count to nothing,
	// and Stated what it was told the Stock Item holds.
	Believed, Stated Quantity
	Note             string
	// PrepSessionID is where an assumed Movement comes from, DeviationID where a reported
	// one does, 0 for none. Slot is the one it is assumed at, or its Deviation's, zero
	// for none: At may be later (writeAt).
	PrepSessionID, DeviationID int64
	Slot                       Slot
}

// Assumed is false for a Movement the User reported.
func (m Movement) Assumed() bool { return m.Cause.assumed() && m.DeviationID == 0 }

// OfDiscard is whether `m` is a discard's, or the one undoing it, which, of all a
// Deviation's, alone have no Slot.
func (m Movement) OfDiscard() bool {
	return m.Cause == PortionDiscarded || m.Cause == Undone && m.DeviationID != 0 && m.Slot.On.IsZero()
}

func (m Movement) LocationAfter() StorageLocation {
	if m.To != "" {
		return m.To
	}
	return m.StockKey.Location
}

type MovementAndHeld struct {
	Movement
	HeldBefore, HeldAfter Quantity
}

type StockItem struct {
	Held Quantity
	// CountedAt is zero if it never was.
	CountedAt time.Time
}

func CheckMove(held, moved Quantity) Problem {
	switch {
	case moved <= 0:
		return NothingMoved
	case moved > held:
		return MoreThanHeld
	}
	return ""
}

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

// after is what `key` holds after `m`, from `held` before it; `touches` is false if `m`
// leaves it alone. A move touches two Stock Items, and a Count stands, whatever came
// before it.
func (m Movement) after(key StockKey, held Quantity) (_ Quantity, touches bool) {
	switch {
	case m.StockKey == key && m.Cause.StatesHeld():
		return m.Stated, true
	case m.StockKey == key && m.Cause.moves():
		return held - m.Change, true
	case m.StockKey == key:
		return held + m.Change, true
	case m.Cause.moves() && m.StockKey.IngredientID == key.IngredientID && m.To == key.Location:
		return held + m.Change, true
	}
	return held, false
}

// KitchenLedger has its Movements in the order they happened, those of one moment in the
// order they were recorded. latest is the time of the last one of any Ingredient, even
// when it has one Ingredient's alone.
type KitchenLedger struct {
	movements []Movement
	latest    time.Time
}

// NewLedger takes `movements` in the order they happened.
func NewLedger(movements []Movement) KitchenLedger {
	l := KitchenLedger{movements: movements}
	if n := len(movements); n > 0 {
		l.latest = movements[n-1].At
	}
	return l
}

// IngredientLedger is of one Ingredient's `movements` alone, the latest of any at
// `latest`: it writes after that, as a whole KitchenLedger would.
func IngredientLedger(movements []Movement, latest time.Time) KitchenLedger {
	return KitchenLedger{movements: movements, latest: latest}
}

// StockItemsAt counts a Movement at that very moment.
func (l KitchenLedger) StockItemsAt(at time.Time) map[StockKey]StockItem {
	items := map[StockKey]StockItem{}
	for _, m := range l.movements {
		if m.At.After(at) || len(m.PortionIDs) > 0 {
			continue
		}
		keys := []StockKey{m.StockKey}
		if m.Cause.moves() {
			keys = append(keys, StockKey{IngredientID: m.StockKey.IngredientID, Location: m.To})
		}
		for _, key := range keys {
			item := items[key]
			item.Held, _ = m.after(key, item.Held)
			items[key] = item
		}
		if m.Cause == Counted {
			item := items[m.StockKey]
			item.CountedAt = m.At
			items[m.StockKey] = item
		}
	}
	return items
}

// PortionLocationsAt has no entry for a Portion the kitchen doesn't hold.
func (l KitchenLedger) PortionLocationsAt(at time.Time) map[int64]StorageLocation {
	held := newHeldPortions()
	for _, m := range l.movements {
		if !m.At.After(at) {
			held.add(m)
		}
	}
	return held.where
}

// PortionLocationsAtWrite is as a Movement written at `now` finds them (writeAt).
func (l KitchenLedger) PortionLocationsAtWrite(now time.Time) map[int64]StorageLocation {
	return l.PortionLocationsAt(l.writeAt(now))
}

// EatenPortionIDs are those assumed eaten at `s`, but for those a Deviation standing says
// weren't. What a swap ate there isn't among them.
func (l KitchenLedger) EatenPortionIDs(s Slot) map[int64]bool {
	type putBack struct{ deviationID, portionID int64 }
	eaten, notEaten := map[int64]bool{}, map[putBack]bool{}
	for _, m := range l.movements {
		if !m.Slot.Equal(s) {
			continue
		}
		for _, id := range m.PortionIDs {
			switch {
			case m.Cause == PortionEaten && m.Assumed():
				eaten[id] = true
			case m.Cause == NotEaten:
				delete(eaten, id)
				notEaten[putBack{m.DeviationID, id}] = true
			case m.Cause == Undone && notEaten[putBack{m.DeviationID, id}]:
				eaten[id] = true
			}
		}
	}
	return eaten
}

// heldPortions is where each Portion held is, the Slot each was last taken as eaten at
// without being held, as once a Deviation's removal says it was eaten before, and the
// Deviation whose Movement last took each away.
type heldPortions struct {
	where     map[int64]StorageLocation
	missed    map[int64]Slot
	takenAway map[int64]int64
}

func newHeldPortions() heldPortions {
	return heldPortions{where: map[int64]StorageLocation{}, missed: map[int64]Slot{}, takenAway: map[int64]int64{}}
}

func (h heldPortions) add(m Movement) {
	for _, id := range m.PortionIDs {
		_, held := h.where[id]
		missed, wasMissed := h.missed[id]
		switch {
		case m.Cause.moves():
			if held {
				h.where[id] = m.To
			}
		// Changes nothing, or puts back one the Slot didn't find.
		case m.DeviationID != 0 && m.Change == 0, m.Cause == NotEaten && wasMissed && missed.Equal(m.Slot):
		// Undoes a Deviation that didn't take this one away, as a discard's removal does
		// once not prepared, dated before it, took it first.
		case m.Cause == Undone && m.Change > 0 && !held && h.takenAway[id] != m.DeviationID:
		case m.Cause == PortionEaten && !held:
			h.missed[id] = m.Slot
		case m.Change < 0:
			if held && m.DeviationID != 0 {
				h.takenAway[id] = m.DeviationID
			}
			delete(h.where, id)
		default:
			h.where[id] = m.StockKey.Location
		}
	}
}

// IngredientHeldAt has no entry for a Storage Location no Movement of it has reached.
func (l KitchenLedger) IngredientHeldAt(at time.Time, ingredientID int64) map[StorageLocation]Quantity {
	held := make(map[StorageLocation]Quantity, len(StorageLocations))
	for key, item := range l.StockItemsAt(at) {
		if key.IngredientID == ingredientID {
			held[key.Location] = item.Held
		}
	}
	return held
}

// IngredientHeldAtWrite is as a Movement written at `now` finds it (writeAt).
func (l KitchenLedger) IngredientHeldAtWrite(now time.Time, ingredientID int64) map[StorageLocation]Quantity {
	return l.IngredientHeldAt(l.writeAt(now), ingredientID)
}

// Movements are those that touched `key`, in order. HeldBefore a Count, or a Staple's
// Count to nothing, is what it believed.
func (l KitchenLedger) Movements(key StockKey) []MovementAndHeld {
	var (
		touched []MovementAndHeld
		held    Quantity
	)
	for _, m := range l.movements {
		after, touches := m.after(key, held)
		if !touches {
			continue
		}
		before := held
		if m.Cause.StatesHeld() {
			before = m.Believed
		}
		touched = append(touched, MovementAndHeld{Movement: m, HeldBefore: before, HeldAfter: after})
		held = after
	}
	return touched
}

// writeAt is when a Movement written at `now` happens: `now`, or the last Movement's time
// if later, as when one that overlapped it took the kitchen first with a clock ahead. So
// it is checked against the whole Kitchen Ledger, and comes after it.
func (l KitchenLedger) writeAt(now time.Time) time.Time {
	if l.latest.After(now) {
		return l.latest
	}
	return now
}

// Count keeps both what the Kitchen Ledger believes and `stated`. One that changes
// nothing is a Count like any other.
func (l KitchenLedger) Count(now time.Time, key StockKey, stated Quantity, note string) Movement {
	at := l.writeAt(now)
	believed := l.StockItemsAt(at)[key].Held
	return Movement{At: at, StockKey: key, Change: stated - believed, Cause: Counted, Believed: believed, Stated: stated, Note: note}
}

func (l KitchenLedger) Deliver(now time.Time, put []PutAwayLine) []Movement {
	at := l.writeAt(now)
	delivered := make([]Movement, len(put))
	for i, p := range put {
		delivered[i] = Movement{At: at, StockKey: StockKey{IngredientID: p.Ingredient.ID, Location: p.Location}, Change: p.Quantity, Cause: Delivered}
	}
	return delivered
}

func (l KitchenLedger) AddPortions(now time.Time, location StorageLocation, portionIDs []int64, note string) Movement {
	return Movement{
		At: l.writeAt(now), StockKey: StockKey{Location: location}, PortionIDs: portionIDs,
		Change: QuantityOf(float64(len(portionIDs))), Cause: Added, Note: note,
	}
}

// CountPortions lists the Portions `added` if `stated` is more than `lot` holds, those
// `lot.takes` picks if less, and all of `lot` if the same, so the Movement is
// still `lot`'s.
func (l KitchenLedger) CountPortions(now time.Time, lot PortionLot, stated Quantity, added []int64, slotTimes map[int64]time.Time, note string) Movement {
	listed := lot.IDs
	switch change := stated - lot.held(); {
	case change > 0:
		listed = added
	case change < 0:
		listed = lot.takes(int((-change).Number()), slotTimes)
	}
	return Movement{
		At: l.writeAt(now), StockKey: StockKey{Location: lot.Location}, PortionIDs: listed,
		Change: stated - lot.held(), Cause: Counted, Believed: lot.held(), Stated: stated, Note: note,
	}
}

// MovePortions moves the oldest Portions of `lot`. When CheckMove refuses it, or `target`
// can't fit them, `problem` says why and there is no move.
func (l KitchenLedger) MovePortions(now time.Time, lot, target PortionLot, moved Quantity, note string) (_ Movement, problem Problem) {
	if problem = CheckMove(lot.held(), moved); problem != "" {
		return Movement{}, problem
	}
	n := int(moved.Number())
	if problem = target.CheckFits(n); problem != "" {
		return Movement{}, problem
	}
	return Movement{
		At: l.writeAt(now), StockKey: StockKey{Location: lot.Location}, To: target.Location, PortionIDs: lot.IDs[:n],
		Change: moved, Cause: Moved, Note: note,
	}, ""
}

// LotMovements starts when the first to arrive of the Portions `key`'s Lot holds now did;
// for one holding none, when it last went from none to some.
func (l KitchenLedger) LotMovements(portions []Portion, key LotKey) []MovementAndHeld {
	alike := map[int64]bool{}
	if i := slices.IndexFunc(portions, func(p Portion) bool { return p.ID == key.PortionID }); i >= 0 {
		for _, p := range portions {
			alike[p.ID] = portions[i].alike(p)
		}
	}
	var touched []MovementAndHeld
	all, arrived := newHeldPortions(), map[int64]int{}
	where := all.where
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
		all.add(m)
		if m.StockKey.Location != key.Location && m.To != key.Location {
			continue
		}
		for _, id := range m.PortionIDs {
			if where[id] == key.Location && was[id] != key.Location {
				arrived[id] = len(touched)
			}
		}
		touched = append(touched, MovementAndHeld{Movement: m, HeldBefore: portionCount(before), HeldAfter: portionCount(heldHere())})
	}
	start := len(touched)
	for id, at := range arrived {
		if where[id] == key.Location {
			start = min(start, at)
		}
	}
	if heldHere() == 0 { // emptied: its last stretch
		for i, m := range touched {
			if m.HeldBefore == 0 && m.HeldAfter > 0 {
				start = i
			}
		}
	}
	return touched[start:]
}

// Move gives `problem`, and no move, when CheckMove refuses it.
func (l KitchenLedger) Move(now time.Time, key StockKey, to StorageLocation, moved Quantity, note string) (_ Movement, problem Problem) {
	at := l.writeAt(now)
	if problem = CheckMove(l.StockItemsAt(at)[key].Held, moved); problem != "" {
		return Movement{}, problem
	}
	return Movement{At: at, StockKey: key, To: to, Change: moved, Cause: Moved, Note: note}, ""
}

// CountToNothing is what marking an Ingredient a Staple writes, in Storage
// Location order.
func (l KitchenLedger) CountToNothing(now time.Time, ingredientID int64) []Movement {
	at := l.writeAt(now)
	items := l.StockItemsAt(at)
	var counted []Movement
	for _, location := range StorageLocations {
		key := StockKey{IngredientID: ingredientID, Location: location}
		if held := items[key].Held; held > 0 {
			counted = append(counted, Movement{At: at, StockKey: key, Change: -held, Cause: MarkedStaple, Believed: held})
		}
	}
	return counted
}
