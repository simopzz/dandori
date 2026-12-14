package domain

import "strings"

// ApplianceKind is from a fixed list (ADR-0020).
type ApplianceKind string

const (
	Oven           ApplianceKind = "oven"
	Hob            ApplianceKind = "hob"
	Microwave      ApplianceKind = "microwave"
	AirFryer       ApplianceKind = "air_fryer"
	PressureCooker ApplianceKind = "pressure_cooker"
	SlowCooker     ApplianceKind = "slow_cooker"
	Blender        ApplianceKind = "blender"
	FoodProcessor  ApplianceKind = "food_processor"
	StandMixer     ApplianceKind = "stand_mixer"
	Grill          ApplianceKind = "grill"
	Toaster        ApplianceKind = "toaster"
	Steamer        ApplianceKind = "steamer"
)

// ApplianceKinds lists every ApplianceKind in the order pages show them.
var ApplianceKinds = []ApplianceKind{
	Oven, Hob, Microwave, AirFryer, PressureCooker, SlowCooker,
	Blender, FoodProcessor, StandMixer, Grill, Toaster, Steamer,
}

func ParseApplianceKind(code string) (ApplianceKind, bool) {
	for _, k := range ApplianceKinds {
		if string(k) == code {
			return k, true
		}
	}
	return "", false
}

// Appliances are the kinds a User owns, each with a free-text note on its model ("Instant
// Pot Duo 6 L"), which nothing compares.
type Appliances map[ApplianceKind]string

// ParseAppliances drops a note on a kind left unticked, and ignores a code that isn't
// a kind.
func ParseAppliances(ticked []string, notes map[ApplianceKind]string) Appliances {
	owned := Appliances{}
	for _, code := range ticked {
		if k, ok := ParseApplianceKind(code); ok {
			owned[k] = strings.Join(strings.Fields(notes[k]), " ")
		}
	}
	return owned
}
