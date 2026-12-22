package apptest

import (
	"testing"

	"github.com/simopzz/dandori/internal/story"
)

type FakeAuth struct {
	*story.FakeAuth
}

func (f *FakeAuth) LastLink(t testing.TB, email string) string {
	t.Helper()
	link, ok := f.FakeAuth.LastLink(email)
	if !ok {
		t.Fatalf("no email was sent to %s", email)
	}
	return link
}
