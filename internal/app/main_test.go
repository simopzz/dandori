package app_test

import (
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// TestMain stops, once every test has run, the Chromium the browser tests shared, and
// drops the played demos the others copied.
func TestMain(m *testing.M) { apptest.Main(m) }
