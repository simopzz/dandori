package domain

// Profile is a User's stored settings: their Language, the time of day of each kind of
// Slot across their last change, their Targets and whether they have set them, the
// estimate of a Meal Out, the foods they exclude and are allergic to, and the appliances
// they own. Their Planning Brief isn't part of it.
type Profile struct {
	Language              Language
	SlotTimes             TimesChange
	Targets               Targets
	TargetsSet            bool
	MealOut               Nutrition
	Exclusions, Allergies []string
	Appliances            Appliances
}
