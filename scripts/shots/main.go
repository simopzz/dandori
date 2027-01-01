// Command shots retakes every picture the landing page and the README show, in both
// Languages and at both widths, from a freshly seeded server of its own: mise run shots.
// It writes none when a screen no longer shows what the page's words say of it.
// docs/agents/seed.md has how to use it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/simopzz/dandori/scripts/devserver"
)

const (
	landingDir = "internal/web/static/landing"
	readmeFile = "assets/today.webp"
	// addr isn't mise run dev's, so its server can stay up.
	addr = "127.0.0.1:8097"
)

func main() {
	trial := flag.String("trial", "", "write the pictures to this folder instead, from any checkout, with no manifest, even those that miss their words")
	flag.Parse()
	if err := run(*trial); err != nil {
		fmt.Fprintln(os.Stderr, "shots:", err)
		os.Exit(1)
	}
}

func run(trial string) error {
	var taken devserver.Commit
	if trial == "" {
		var err error
		if taken, err = devserver.CleanCommit(landingDir, readmeFile); err != nil {
			return err
		}
	}
	fmt.Println("seeding a server of its own…")
	stop, err := devserver.StartServer(addr)
	if err != nil {
		return err
	}
	defer stop()
	browser, closeBrowser, err := devserver.Browser()
	if err != nil {
		return err
	}
	defer closeBrowser()

	pictures, still, missed := takeAll(browser, "http://"+addr)
	if trial == "" && missed != nil {
		return fmt.Errorf("no picture written:\n%w", missed)
	}
	landing, readme := landingDir, readmeFile
	if trial != "" {
		landing, readme = trial, filepath.Join(trial, "readme-today.webp")
	}
	if still != nil {
		if err := write(readme, still); err != nil {
			return errors.Join(missed, err)
		}
	}
	for name, picture := range pictures {
		if err := write(filepath.Join(landing, name), picture); err != nil {
			return errors.Join(missed, err)
		}
	}
	if trial == "" {
		if err := devserver.RecordCommit("screenshots", taken); err != nil {
			return err
		}
	}
	return missed
}

func write(file string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	fmt.Printf("%4d kB %s\n", len(content)/1000, file)
	return os.WriteFile(file, content, 0o644)
}
