package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

func TestPagesShowTheClocksDay(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")

	s.At("Tue 10:00")
	s.Open("/")
	s.IsAt("/")
	s.Sees("Tue, Nov 3")

	s.NextDay()
	s.Open("/")
	s.Sees("Wed, Nov 4")
}
