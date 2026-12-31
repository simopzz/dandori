package clock

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// readsTheTime reads the machine's time instead of the app's Clock, called or passed as
// a function.
var readsTheTime = regexp.MustCompile(`\btime\.(Now|Since|Until)\b`)

var readsRealTime = regexp.MustCompile(`\bclock\.Real\b`)

// realTimeReaders are the only code, tests aside, given real time: production's clock;
// the demo's lending, which counts how long a Visitor has been away while the demo's own
// clock stands still; and the video's camera, which times the frames of a Run going.
var realTimeReaders = map[string]bool{
	filepath.Join("..", "..", "cmd", "dandori", "main.go"):     true,
	filepath.Join("..", "..", "cmd", "dandori", "demo.go"):     true,
	filepath.Join("..", "..", "scripts", "video", "camera.go"): true,
}

// Time is an input (ADR-0014): nothing outside this package reads the machine's time, in
// Go code, tests or templates, so tests can set and step it. Take a Clock instead.
func TestOnlyTheClockReadsTheTime(t *testing.T) {
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// This package reads the time, and .claude holds other branches' worktrees.
			if path == filepath.Join("..", "..", "internal", "clock") || d.Name() == ".git" || d.Name() == ".claude" {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext != ".go" && ext != ".templ" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(src), "\n") {
			if readsTheTime.MatchString(line) {
				t.Errorf("%s line %d reads the machine's time; take a clock.Clock: %s", path, i+1, strings.TrimSpace(line))
			}
			if readsRealTime.MatchString(line) && !realTimeReaders[path] && !strings.HasSuffix(path, "_test.go") {
				t.Errorf("%s line %d gives real time to code other than realTimeReaders: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
