package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// Throwaway (#551): fails on purpose, to show the evidence a failing test leaves in CI.
func TestBrowserZZFailsOnPurpose(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("a@example.com")
	b := h.Browser(t)
	b.SignUp(t, "a@example.com")
	other := h.Browser(t)
	other.Open(t, "/sign-in")
	b.Sees(t, "nothing like this")
}

// Throwaway (#551): fails on purpose, to show the evidence a failing test leaves in CI.
func TestZZHTTPFailsOnPurpose(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("a@example.com")
	h.SignUp(t, "a@example.com")
	h.HTMXGet(t, "/?x=1")
	t.Error("fails on purpose")
}
