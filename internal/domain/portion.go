package domain

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxPortions bounds how many Portions are added at once: each is a row of its own.
const maxPortions = 99

// Portion's Storage Location, and whether the kitchen still holds it, are what its
// Movements add up to (ADR-0013).
type Portion struct {
	ID        int64
	Name      string
	Nutrition Nutrition
}

// AddedPortions are HowMany alike the User adds without a Prep Session.
type AddedPortions struct {
	Name      string
	Nutrition Nutrition
	HowMany   int
	Location  StorageLocation
	Note      string
}

func ParsePortions(typed map[string]string) (AddedPortions, map[string]Problem) {
	nutrition, problems := ParseNutrition(typed)
	name := strings.TrimSpace(typed["name"])
	if name == "" {
		problems["name"] = Required
	}
	howMany, problem := ParseHowMany(typed["how_many"])
	if problem != "" {
		problems["how_many"] = problem
	}
	location := StorageLocation(typed["location"])
	if !slices.Contains(StorageLocations, location) {
		problems["location"] = Required
	}
	return AddedPortions{
		Name: name, Nutrition: nutrition, HowMany: howMany, Location: location, Note: strings.TrimSpace(typed["note"]),
	}, problems
}

func ParseHowMany(typed string) (int, Problem) {
	n, problem := parseWhole(typed)
	switch {
	case problem != "":
		return 0, problem
	case n < 1:
		return 0, NotWhole
	case n > maxPortions:
		return 0, TooLarge
	}
	return n, ""
}

// PortionLot is alike Portions the kitchen holds: the same name, ignoring case and
// surrounding space, nutritional values and Storage Location. Name is as its oldest
// Portion spells it.
type PortionLot struct {
	Name      string
	Nutrition Nutrition
	Location  StorageLocation
	// IDs are oldest first.
	IDs []int64
}

// PortionUnit is the Unit Portions are told in, whole and shown bare. No Ingredient
// has it.
const PortionUnit Unit = "portion"

func (g PortionLot) Count() int { return len(g.IDs) }

func (g PortionLot) held() Quantity { return portionCount(len(g.IDs)) }

func (g PortionLot) CheckFits(more int) Problem {
	if g.Count()+more > maxPortions {
		return TooManyAlike
	}
	return ""
}

func portionCount(n int) Quantity { return QuantityOf(float64(n)) }

// MoreAlike are the Portions a Count of `stated` adds to `g`, above what it holds.
func (g PortionLot) MoreAlike(stated Quantity) AddedPortions {
	return AddedPortions{Name: g.Name, Nutrition: g.Nutrition, HowMany: int((stated - g.held()).Number()), Location: g.Location}
}

// takes is the `n` Portions of `g` a Count down takes: those without a Slot, oldest
// first, then the latest by `slotTimes`, the time of each one's Slot.
func (g PortionLot) takes(n int, slotTimes map[int64]time.Time) []int64 {
	order := slices.Clone(g.IDs)
	slices.SortStableFunc(order, func(a, b int64) int {
		slotA, slotB := slotTimes[a], slotTimes[b]
		if slotA.IsZero() != slotB.IsZero() {
			if slotA.IsZero() {
				return -1
			}
			return 1
		}
		return slotB.Compare(slotA)
	})
	return order[:n]
}

func ParsePortionCount(location StorageLocation, stated string) (Quantity, map[string]Problem) {
	q, problems := ParseCount(PortionUnit, location, stated)
	if q > portionCount(maxPortions) {
		problems["stated"] = TooLarge
	}
	return q, problems
}

// LotKey identifies a Portion Lot, which has no id of its own, by one Portion alike it.
type LotKey struct {
	PortionID int64
	Location  StorageLocation
}

// Key takes a `g` that holds one Portion at least.
func (g PortionLot) Key() LotKey { return LotKey{PortionID: g.IDs[0], Location: g.Location} }

func (k LotKey) String() string {
	return strconv.FormatInt(k.PortionID, 10) + ":" + string(k.Location)
}

// ParseLotKey reads what String writes. PortionID is 0 when `value` starts with no id.
func ParseLotKey(value string) LotKey {
	id, location, _ := strings.Cut(value, ":")
	portionID, _ := strconv.ParseInt(id, 10, 64)
	return LotKey{PortionID: portionID, Location: StorageLocation(location)}
}

// LotOf is the Portion Lot `key` names, empty if its Storage Location holds none. `ok` is
// false if `portions`, oldest first, has no such Portion.
func LotOf(portions []Portion, where map[int64]StorageLocation, key LotKey) (_ PortionLot, ok bool) {
	i := slices.IndexFunc(portions, func(p Portion) bool { return p.ID == key.PortionID })
	if i < 0 {
		return PortionLot{}, false
	}
	return LotLike(portions, where, portions[i], key.Location), true
}

// LotLike is empty, and named as `like` is, if `location` holds none alike. `portions`
// are oldest first.
func LotLike(portions []Portion, where map[int64]StorageLocation, like Portion, location StorageLocation) PortionLot {
	lot := PortionLot{Name: like.Name, Nutrition: like.Nutrition, Location: location}
	for _, p := range portions {
		if where[p.ID] == location && like.alike(p) {
			if lot.Count() == 0 {
				lot.Name = p.Name
			}
			lot.IDs = append(lot.IDs, p.ID)
		}
	}
	return lot
}

func (p Portion) alike(other Portion) bool {
	return portionName(p.Name) == portionName(other.Name) && p.Nutrition == other.Nutrition
}

func (g PortionLot) alike(other PortionLot) bool {
	return g.Location == other.Location && Portion{Name: g.Name, Nutrition: g.Nutrition}.alike(Portion{Name: other.Name, Nutrition: other.Nutrition})
}

// joinLot adds `lot`'s Portions to the one of `lots` alike, or `lot` itself if none is.
func joinLot(lots []PortionLot, lot PortionLot) []PortionLot {
	i := slices.IndexFunc(lots, lot.alike)
	if i < 0 {
		return append(lots, lot)
	}
	lots[i].IDs = append(lots[i].IDs, lot.IDs...)
	return lots
}

// portionName is the key two alike Portions' names share.
func portionName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// PortionLots groups `portions`, oldest first, by Storage Location and then by name. One
// `where` leaves out isn't held, so is in no Lot.
func PortionLots(portions []Portion, where map[int64]StorageLocation) []PortionLot {
	var lots []PortionLot
	for _, p := range portions {
		if location, held := where[p.ID]; held {
			lots = joinLot(lots, PortionLot{Name: p.Name, Nutrition: p.Nutrition, Location: location, IDs: []int64{p.ID}})
		}
	}
	slices.SortStableFunc(lots, func(a, b PortionLot) int {
		return cmp.Or(
			cmp.Compare(slices.Index(StorageLocations, a.Location), slices.Index(StorageLocations, b.Location)),
			cmp.Compare(portionName(a.Name), portionName(b.Name)),
		)
	})
	return lots
}
