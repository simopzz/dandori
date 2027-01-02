package rulellm

import (
	"fmt"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
)

// planningWords is what the rules say in the User's Language: what they did, never a
// model's reasoning. No verb agrees with a dish's name, which may be plural.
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
	return fmt.Sprintf(w.in("New Recipe: %s. Approving the Plan adds it to the Recipe Library.", "Ricetta nuova: %s. Approvando il Piano entra nel Ricettario."), uncapitalised(name))
}

func (w planningWords) noLonger(name string, s domain.Slot) string {
	return fmt.Sprintf(w.in("%s: no longer %s.", "%s: non più %s."), capitalised(w.slot(s)), uncapitalised(name))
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

// foodInSlot is "Thursday's lunch: lasagne", or "Al pranzo di giovedì: lasagne".
func (w planningWords) foodInSlot(name string, s domain.Slot) string {
	return capitalised(w.in(w.slot(s), w.toSlot(s))) + ": " + uncapitalised(name)
}

func (w planningWords) cooks(name string, s domain.Slot, stockFixed bool) string {
	if stockFixed {
		return w.foodInSlot(name, s) + w.in(". The kitchen still holds everything needed.", ". In cucina c'è ancora tutto il necessario.")
	}
	return w.foodInSlot(name, s) + w.in(". The Delivery brings what's needed.", ". La Consegna porta il necessario.")
}

func (w planningWords) eats(h heldPortion, s domain.Slot) string {
	if h.location == domain.Freezer {
		return w.foodInSlot(h.name, s) + w.in(" from the freezer.", " dal congelatore.")
	}
	return w.foodInSlot(h.name, s) + w.in(", a Portion already made.", ", una Porzione già pronta.")
}

func (w planningWords) setsOut(name string, s domain.Slot) string {
	return w.foodInSlot(name, s) + w.in(", with nothing added.", ", al naturale.")
}

func (w planningWords) excluded(name string) string {
	return fmt.Sprintf(w.in("Out of the Plan: %s, for a food the Profile excludes.", "Fuori dal Piano: %s, per un alimento che il Profilo esclude."), uncapitalised(name))
}

func (w planningWords) cantCook(name string) string {
	return fmt.Sprintf(w.in("Out of the Plan: %s, which the kitchen can't cook any more.", "Fuori dal Piano: %s, che la cucina non può più preparare."), uncapitalised(name))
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
