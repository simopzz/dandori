package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The harness that starts the app for tests lives in apptest, which the production binary
// must never link: it brings the test database with it.
func TestTheBinaryDoesNotLinkTheTestHarness(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if dep == "github.com/simopzz/dandori/internal/apptest" {
			t.Fatalf("cmd/dandori depends on %s, which starts the app for tests", dep)
		}
	}
}
