// Command tour screenshots every page and sheet of the dev seed's states table as its
// User sees it, at desktop and phone widths, from the dev server seeded with
// DANDORI_DEV_SEED=story, and writes an index of them grouped by page: mise run tour. It
// opens pages and sheets and posts no form, so the story's state is the same throughout.
// docs/agents/seed.md has how to start the server.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	base := flag.String("url", "http://"+devAddr(), "the seeded dev server")
	out := flag.String("out", ".tour", "the folder the screenshots and index.html go in, emptied first")
	flag.Parse()
	if err := run(*base, *out); err != nil {
		fmt.Fprintln(os.Stderr, "tour:", err)
		os.Exit(1)
	}
}

// devAddr is where `mise run dev` serves, as scripts/dev.sh picks it.
func devAddr() string {
	for _, name := range []string{"DANDORI_DEV_ADDR", "DANDORI_ADDR"} {
		if addr := os.Getenv(name); addr != "" {
			return addr
		}
	}
	return "127.0.0.1:8080"
}

func run(base, out string) error {
	if err := empty(out); err != nil {
		return err
	}
	t, err := tour(base, out)
	if err != nil {
		return err
	}
	index := filepath.Join(out, "index.html")
	if err := writeIndex(index, t); err != nil {
		return err
	}
	abs, err := filepath.Abs(index)
	if err != nil {
		return err
	}
	fmt.Printf("%d entries, %d screenshots: %s\n", len(t.Entries), 2*len(t.Entries), abs)
	missed := t.missedEntries()
	if len(missed) == 0 {
		return nil
	}
	fmt.Printf("%d not as the states table says:\n", len(missed))
	for _, e := range missed {
		fmt.Printf("  %s %s: %v\n", e.State.User.Email, e.State.Path, e.Problems)
	}
	return fmt.Errorf("%d entries didn't show their state", len(missed))
}

// empty makes the folder `dir`, or removes the screenshots and index an earlier tour left
// in it.
func empty(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		return err
	}
	for _, f := range append(old, filepath.Join(dir, "index.html")) {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
