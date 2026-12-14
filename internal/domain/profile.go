package domain

// Profile is a User's stored settings, but for their Planning Brief.
type Profile struct {
	Language              Language
	SlotTimes             SlotTimesChange
	Targets               Targets
	MealOutEstimate       Nutrition
	Exclusions, Allergies []string
	Appliances            Appliances
}
