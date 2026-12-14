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
	// PortionEaten is the Cause of the Portion filling a Slot leaving the kitchen, as
	// assumed, or of what a swap reports eaten there instead: a Portion, or Stock Items
	// eaten as they are.
	PortionEaten Cause = "eaten"
	// Thawed is the Cause of the evening's move, freezer to fridge, of frozen food the
	// next day's Plan needs.
	Thawed Cause = "thawed"
	// NotEaten is the Cause of a Portion assumed eaten at a Slot held again, once a
	// Deviation says it wasn't.
	NotEaten Cause = "not_eaten"
	// Undone is the Cause of the inverse of a Deviation's Movement, once it is removed.
	Undone Cause = "undone"
	// PortionDiscarded is the Cause of Portions a discard takes from the kitchen.
	PortionDiscarded Cause = "discarded"
	// PortionNotPrepared is the Cause of what a Prep Session logged not prepared gives
	// back of the Stock Items it used up, and of each of its Portions taken away.
	PortionNotPrepared Cause = "not_prepared"
)

// assumed says whether Dandori takes a Movement of cause `c` to have happened as planned,
// unless a Deviation reports it.
func (c Cause) assumed() bool {
	return c == Delivered || c == UsedUp || c == Prepared || c == PortionEaten || c == Thawed
}

// moves says whether a Movement of cause `c` is a move: from StockKey to To.
func (c Cause) moves() bool { return c == Moved || c == Thawed }

// StatesHeld says whether a Movement of cause `c` sets what its Stock Item holds to what
// was stated, keeping what Dandori believed before it, as a Count does.
func (c Cause) StatesHeld() bool { return c == Counted || c == MarkedStaple }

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

// Movement is one change to what the kitchen holds. A move is one Movement: StockKey is
// the Stock Item it comes from, To the Storage Location it goes to, and Change, above
// nothing, how much goes.
type Movement struct {
	At       time.Time
	StockKey StockKey
	To       StorageLocation
	Change   Quantity
	Cause    Cause
	// PortionIDs are the ids of the Portions a Movement of them touches, in StockKey's
	// Storage Location, with no Ingredient in StockKey; it is empty for a Movement of a
	// Stock Item.
	PortionIDs []int64
	// Believed is what a Count, or the Count to nothing a Staple makes, kept of what
	// Dandori believed before it, and Stated what it was told the Stock Item holds.
	Believed, Stated Quantity
	// Note is the User's, if any.
	Note string
	// PrepSessionID is the id of the Prep Session an assumed Movement comes from, 0 for
	// none, and DeviationID that of the Deviation a reported one comes from, 0 for none.
	// Slot is the Slot it is assumed at, or its Deviation's, zero for none: its time may
	// be later (writeAt).
	PrepSessionID, DeviationID int64
	Slot                       Slot
}

// Assumed is whether Dandori took `m` to have happened as planned: otherwise the User
// reported it.
func (m Movement) Assumed() bool { return m.Cause.assumed() && m.DeviationID == 0 }

// OfDiscard is whether `m` is a discard's: the discarded Movement, or the undone one
// removing it, which, of all a Deviation's, alone have no Slot.
func (m Movement) OfDiscard() bool {
	return m.Cause == PortionDiscarded || m.Cause == Undone && m.DeviationID != 0 && m.Slot.On.IsZero()
}

// LocationAfter is the Storage Location `m` left what it touched in: its To for a move.
func (m Movement) LocationAfter() StorageLocation {
	if m.To != "" {
		return m.To
	}
	return m.StockKey.Location
}

// MovementAndHeld is a Movement of one Stock Item with what it held before and after.
type MovementAndHeld struct {
	Movement
	HeldBefore, HeldAfter Quantity
}

// StockItem is what one Ingredient's Movements in one Storage Location add up to.
type StockItem struct {
	Held Quantity
	// CountedAt is when it was last counted; it is zero if it never was.
	CountedAt time.Time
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

// KitchenLedger is the Kitchen Ledger: its Movements in the order they happened, those of
// one moment in the order they were recorded. It adds them up one way, so what the
// kitchen holds at a moment and a Stock Item's Movements agree. It knows the latest
// Movement's time, which a KitchenLedger of one Ingredient's Movements may not hold.
type KitchenLedger struct {
	movements []Movement
	latest    time.Time
}

// NewLedger is the KitchenLedger of `movements`, in the order they happened.
func NewLedger(movements []Movement) KitchenLedger {
	l := KitchenLedger{movements: movements}
	if n := len(movements); n > 0 {
		l.latest = movements[n-1].At
	}
	return l
}

// IngredientLedger is the KitchenLedger of one Ingredient's `movements`, in the order
// they happened, where the latest Movement of any happened at `latest`. It adds up and
// writes only that Ingredient's Stock Items, and writes after `latest` as a whole
// KitchenLedger would.
func IngredientLedger(movements []Movement, latest time.Time) KitchenLedger {
	return KitchenLedger{movements: movements, latest: latest}
}

// StockItemsAt is what the kitchen holds at a moment, by Stock Item. One Movement at that
// very moment counts.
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

// PortionLocationsAt is where each Portion the kitchen holds at a moment is, by its id.
// One a Count took is not held, so has no entry.
func (l KitchenLedger) PortionLocationsAt(at time.Time) map[int64]StorageLocation {
	held := newHeldPortions()
	for _, m := range l.movements {
		if !m.At.After(at) {
			held.add(m)
		}
	}
	return held.where
}

// PortionLocationsAtWrite is where each Portion the kitchen holds is, by its id, as a
// Movement written at `now` finds it.
func (l KitchenLedger) PortionLocationsAtWrite(now time.Time) map[int64]StorageLocation {
	return l.PortionLocationsAt(l.writeAt(now))
}

// EatenPortionIDs are the ids of the Portions the Kitchen Ledger assumes eaten at the
// Slot `s`, but for those a Deviation standing says weren't. What a swap ate there isn't
// among them.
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

// heldPortions is the Portions held as a KitchenLedger's Movements add up: where each is,
// by its id, the Slot each was last taken as eaten at without being held, as once a
// Deviation's removal says it was eaten before, and the Deviation whose Movement last
// took each away.
type heldPortions struct {
	where     map[int64]StorageLocation
	missed    map[int64]Slot
	takenAway map[int64]int64
}

// newHeldPortions is the heldPortions before any Movement.
func newHeldPortions() heldPortions {
	return heldPortions{where: map[int64]StorageLocation{}, missed: map[int64]Slot{}, takenAway: map[int64]int64{}}
}

// add updates `h` with what `m` does to the Portions it lists: a move takes to To those
// held, a Count down or eating removes them, and anything else puts them in StockKey's
// place, but for a Deviation's Movement changing nothing, putting back one the Slot
// didn't find, or undoing a Deviation that didn't take away the one it puts back, as a
// discard's removal does once not prepared, dated before it, took that Portion first.
func (h heldPortions) add(m Movement) {
	for _, id := range m.PortionIDs {
		_, held := h.where[id]
		missed, wasMissed := h.missed[id]
		switch {
		case m.Cause.moves():
			if held {
				h.where[id] = m.To
			}
		case m.DeviationID != 0 && m.Change == 0, m.Cause == NotEaten && wasMissed && missed.Equal(m.Slot):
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

// IngredientHeldAt is what each Storage Location holds of the Ingredient `ingredientID`
// at `at`. A Storage Location no Movement of it has reached has no entry.
func (l KitchenLedger) IngredientHeldAt(at time.Time, ingredientID int64) map[StorageLocation]Quantity {
	held := make(map[StorageLocation]Quantity, len(StorageLocations))
	for key, item := range l.StockItemsAt(at) {
		if key.IngredientID == ingredientID {
			held[key.Location] = item.Held
		}
	}
	return held
}

// IngredientHeldAtWrite is what each Storage Location holds of the Ingredient
// `ingredientID`, as a Movement written at `now` finds it.
func (l KitchenLedger) IngredientHeldAtWrite(now time.Time, ingredientID int64) map[StorageLocation]Quantity {
	return l.IngredientHeldAt(l.writeAt(now), ingredientID)
}

// Movements is every Movement that touched the Stock Item `key`, in the order they
// happened, with what it held before and after each. A Count, and a Staple's Count to
// nothing, shows what it believed before it.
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

// writeAt is when a Movement written at `now`, with the kitchen held, happens: `now`, or
// the last Movement's time if that is later, as when one that overlapped it took hold of
// the kitchen first with a clock ahead. So it is checked against the whole Kitchen
// Ledger, and comes after it.
func (l KitchenLedger) writeAt(now time.Time) time.Time {
	if l.latest.After(now) {
		return l.latest
	}
	return now
}

// Count is the Count, written at `now`, that the Stock Item `key` holds `stated`, with
// the User's `note`: a Movement of the difference from what the Kitchen Ledger believes,
// which keeps both. One that changes nothing is a Count like any other.
func (l KitchenLedger) Count(now time.Time, key StockKey, stated Quantity, note string) Movement {
	at := l.writeAt(now)
	believed := l.StockItemsAt(at)[key].Held
	return Movement{At: at, StockKey: key, Change: stated - believed, Cause: Counted, Believed: believed, Stated: stated, Note: note}
}

// Deliver is the Movements, written at `now`, of putting a Delivery away as `put`: each
// adds its line to its Stock Item.
func (l KitchenLedger) Deliver(now time.Time, put []PutAwayLine) []Movement {
	at := l.writeAt(now)
	delivered := make([]Movement, len(put))
	for i, p := range put {
		delivered[i] = Movement{At: at, StockKey: StockKey{IngredientID: p.Ingredient.ID, Location: p.Location}, Change: p.Quantity, Cause: Delivered}
	}
	return delivered
}

// AddPortions is the one Movement, written at `now`, that adds the Portions `portionIDs`
// to `location`, with the User's `note`.
func (l KitchenLedger) AddPortions(now time.Time, location StorageLocation, portionIDs []int64, note string) Movement {
	return Movement{
		At: l.writeAt(now), StockKey: StockKey{Location: location}, PortionIDs: portionIDs,
		Change: QuantityOf(float64(len(portionIDs))), Cause: Added, Note: note,
	}
}

// CountPortions is the one Movement, written at `now`, of a Count that `lot` holds
// `stated`, with the User's `note`, which keeps what was believed and stated. It lists
// the Portions `added` if `stated` is more than `lot` holds, which are added; those it
// takes if less, as `lot.takes` picks them from `slotTimes`; and all of `lot` if it is
// the same, so the Movement is still `lot`'s.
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

// MovePortions is the one Movement, written at `now`, that moves `moved` of the oldest
// Portions of `lot` to join the Portion Lot `target`, with the User's `note`. When
// CheckMove refuses it against what `lot` holds, or `target` can't fit them, `problem`
// says why and there is no move.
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

// LotMovements is the Movements of the Portion Lot `key` names, in the order they
// happened, with what it held before and after each, from when the oldest Portion it
// holds now arrived there; for one holding none, from when it last went from none
// to some.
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

// Move is the move, written at `now`, of `moved` from the Stock Item `key` to the Storage
// Location `to`, with the User's `note`. When CheckMove refuses it against what `key`
// holds then, `problem` says why and there is no move.
func (l KitchenLedger) Move(now time.Time, key StockKey, to StorageLocation, moved Quantity, note string) (_ Movement, problem Problem) {
	at := l.writeAt(now)
	if problem = CheckMove(l.StockItemsAt(at)[key].Held, moved); problem != "" {
		return Movement{}, problem
	}
	return Movement{At: at, StockKey: key, To: to, Change: moved, Cause: Moved, Note: note}, ""
}

// CountToNothing is the Count to nothing, written at `now`, that marking the Ingredient
// `ingredientID` a Staple makes of each Stock Item holding some of it, in Storage
// Location order: each keeps what it believed and states nothing.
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
