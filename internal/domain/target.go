package domain

import (
	"errors"
	"strconv"
	"strings"
)

const OutOfRange Problem = "out of range"

// The bounds of the Targets: no daily goal comes near MaxTarget, and the tolerance is
// a percent.
const (
	MaxTarget    = 10000
	MinTolerance = 1
	MaxTolerance = 20
)

// TargetKind is named as its field is typed.
type TargetKind string

const (
	TargetKcal    TargetKind = "kcal"
	TargetProtein TargetKind = "protein"
	TargetFibre   TargetKind = "fibre"
	TargetSugar   TargetKind = "sugar"
)

// TargetKinds are in the order they are shown.
var TargetKinds = []TargetKind{TargetKcal, TargetProtein, TargetFibre, TargetSugar}

// TargetTolerance is the field of the calorie tolerance.
const TargetTolerance = "tolerance"

var TargetFields = []string{string(TargetKcal), string(TargetProtein), string(TargetFibre), string(TargetSugar), TargetTolerance}

// Targets are a User's daily goals: calories within Tolerance percent either side of
// Kcal, protein and fibre in grams as floors, sugar in grams as a ceiling.
type Targets struct {
	Kcal, Protein, Fibre, Sugar, Tolerance int
}

// Saved reports whether the User has saved `t`: ParseTargets refuses a Target below 1, so
// only Targets never saved have no calories, and only their Tolerance.
func (t Targets) Saved() bool { return t.Kcal > 0 }

func (t Targets) ByField() map[string]int {
	return map[string]int{
		string(TargetKcal): t.Kcal, string(TargetProtein): t.Protein, string(TargetFibre): t.Fibre,
		string(TargetSugar): t.Sugar, TargetTolerance: t.Tolerance,
	}
}

func ParseTargets(typed map[string]string) (Targets, map[string]Problem) {
	problems := map[string]Problem{}
	read := func(field string, check func(int) Problem) int {
		n, problem := parseWhole(typed[field])
		if problem == "" {
			problem = check(n)
		}
		if problem != "" {
			problems[field] = problem
		}
		return n
	}
	t := Targets{
		Kcal: read(string(TargetKcal), checkTarget), Protein: read(string(TargetProtein), checkTarget),
		Fibre: read(string(TargetFibre), checkTarget), Sugar: read(string(TargetSugar), checkTarget),
		Tolerance: read(TargetTolerance, checkTolerance),
	}
	return t, problems
}

func checkTarget(n int) Problem {
	switch {
	case n < 1:
		return NotAboveZero
	case n >= MaxTarget:
		return TooLarge
	}
	return ""
}

func checkTolerance(n int) Problem {
	if n < MinTolerance || n > MaxTolerance {
		return OutOfRange
	}
	return ""
}

// parseWhole reads a whole number as `typed`. One too large for an int reads as the
// largest, or the smallest, int, for the caller's range to refuse.
func parseWhole(typed string) (int, Problem) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return 0, Required
	}
	n, err := strconv.Atoi(typed)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, NotWhole
	}
	return n, ""
}
