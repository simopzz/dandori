package rulellm

import (
	"fmt"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
)

// planningWords is what the rules say in the User's Language: what they did, never a
// model's reasoning. No Italian verb agrees with a dish's name, which may be plural.
type planningWords struct{ language domain.Language }

func (w planningWords) in(en, it string) string {
	if w.language == domain.Italian {
		return it
	}
	return en
}

var italianDays = [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"}

var italianSlots = map[domain.SlotKind]struct{ name, at string }{
	domain.Breakfast: {"colazione", "alla colazione"},
	domain.Lunch:     {"pranzo", "al pranzo"},
	domain.Snack:     {"spuntino", "allo spuntino"},
	domain.Dinner:    {"cena", "alla cena"},
}

// slot is "Thursday's lunch", or "pranzo di giovedì".
func (w planningWords) slot(s domain.Slot) string {
	if w.language == domain.Italian {
		return italianSlots[s.Kind].name + " di " + italianDays[s.On.Weekday()]
	}
	return s.On.Weekday().String() + "'s " + string(s.Kind)
}

// toSlot is "to Thursday's lunch", or "al pranzo di giovedì".
func (w planningWords) toSlot(s domain.Slot) string {
	if w.language == domain.Italian {
		return italianSlots[s.Kind].at + " di " + italianDays[s.On.Weekday()]
	}
	return "to " + w.slot(s)
}

func (w planningWords) readsLibrary(recipes, slots int) string {
	return fmt.Sprintf(w.in("Recipes in the library: %d. Slots to fill: %d.", "Ricette nel ricettario: %d. Pasti da riempire: %d."), recipes, slots)
}

func (w planningWords) batches() string {
	return w.in("The library's Recipes take turns. Each dinner makes two Portions, the second for a later lunch or the freezer.",
		"Le Ricette del ricettario si alternano. Ogni cena fa due Porzioni, la seconda per un altro pranzo o per il congelatore.")
}

func (w planningWords) startsFromAnotherRecipe() string {
	return w.in("They start from another Recipe than in the Plan rejected.", "Si comincia da un'altra Ricetta rispetto al Piano rifiutato.")
}

func (w planningWords) newRecipe(name string) string {
	return w.in(fmt.Sprintf("%s is a new Recipe: approving the Plan adds it to the Recipe Library.", name),
		fmt.Sprintf("Ricetta nuova: %s. Approvando il Piano entra nel Ricettario.", uncapitalised(name)))
}

func (w planningWords) noLonger(name string, s domain.Slot) string {
	slot := capitalised(w.slot(s))
	return w.in(fmt.Sprintf("%s: no longer %s.", slot, name), fmt.Sprintf("%s: non più %s.", slot, uncapitalised(name)))
}

func (w planningWords) readsPlan(kept int, empty []domain.Slot) string {
	said := fmt.Sprintf(w.in("Slots of the Plan that stay as they are: %d.", "Pasti del Piano che restano come sono: %d."), kept)
	if len(empty) == 0 {
		return said + " " + w.in("None is left empty.", "Nessuno resta vuoto.")
	}
	names := make([]string, len(empty))
	for i, s := range empty {
		names[i] = w.slot(s)
	}
	return said + " " + fmt.Sprintf(w.in("Left empty: %s.", "Restano vuoti: %s."), strings.Join(names, ", "))
}

// italianFoodInSlot is "Al pranzo di giovedì: lasagne".
func (w planningWords) italianFoodInSlot(name string, s domain.Slot) string {
	return capitalised(w.toSlot(s)) + ": " + uncapitalised(name)
}

func (w planningWords) cooks(name string, s domain.Slot, stockFixed bool) string {
	if stockFixed {
		return w.in(fmt.Sprintf("%s goes %s: the kitchen still holds everything for it.", name, w.toSlot(s)),
			w.italianFoodInSlot(name, s)+". In cucina c'è ancora tutto il necessario.")
	}
	return w.in(fmt.Sprintf("%s goes %s: the Delivery brings what it needs.", name, w.toSlot(s)),
		w.italianFoodInSlot(name, s)+". La Consegna porta il necessario.")
}

func (w planningWords) eats(h heldPortion, s domain.Slot) string {
	if h.location == domain.Freezer {
		return w.in(fmt.Sprintf("%s from the freezer goes %s.", h.name, w.toSlot(s)),
			w.italianFoodInSlot(h.name, s)+" dal congelatore.")
	}
	return w.in(fmt.Sprintf("%s: a Portion already made goes %s.", h.name, w.toSlot(s)),
		w.italianFoodInSlot(h.name, s)+", una Porzione già pronta.")
}

func (w planningWords) setsOut(name string, s domain.Slot) string {
	return w.in(fmt.Sprintf("%s, as it is, goes %s.", capitalised(name), w.toSlot(s)),
		w.italianFoodInSlot(name, s)+", al naturale.")
}

func (w planningWords) excluded(name string) string {
	return w.in(fmt.Sprintf("%s comes out: the Profile excludes a food in it.", capitalised(name)),
		fmt.Sprintf("Fuori dal Piano: %s, per un alimento che il Profilo esclude.", uncapitalised(name)))
}

func (w planningWords) cantCook(name string) string {
	return w.in(fmt.Sprintf("%s comes out: the kitchen can't cook it any more.", capitalised(name)),
		fmt.Sprintf("Fuori dal Piano: %s, che la cucina non può più preparare.", uncapitalised(name)))
}

func (w planningWords) findsNothing(s domain.Slot) string {
	return fmt.Sprintf(w.in("Nothing the kitchen holds can go %s.", "Niente di ciò che c'è in cucina può andare %s."), w.toSlot(s))
}

func (w planningWords) nothingMoves() string {
	return w.in("No other Slot has to change.", "Nessun altro Pasto deve cambiare.")
}

func (w planningWords) triesAgain() string {
	return w.in("That draft breaks a hard rule. Another way:", "Quella bozza viola una regola rigida. Un altro modo:")
}

func (w planningWords) submits() string {
	return w.in("The draft keeps every hard rule, so it becomes the Plan Proposal.", "La bozza rispetta tutte le regole rigide: diventa la Proposta di Piano.")
}

func (w planningWords) list(moves []string) string { return "- " + strings.Join(moves, "\n- ") }

func (w planningWords) sumsUp(moves []string) string {
	return strings.Join(moves, " ") + " " + w.in("Everything else in the Plan stays.", "Il resto del Piano resta com'è.")
}

// shortcut: "BBQ" becomes "bBQ", keep an acronym's capitals when a demo Recipe has one.
func uncapitalised(name string) string {
	r := []rune(name)
	return strings.ToLower(string(r[:1])) + string(r[1:])
}

func capitalised(name string) string {
	r := []rune(name)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
