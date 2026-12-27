// Command shots retakes every picture the landing page and the README show, in both
// Languages and at both widths, from a freshly seeded server of its own: mise run shots.
// It writes none when a screen no longer shows what the page's words say of it.
// docs/agents/seed.md has how to use it.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/simopzz/dandori/scripts/stage"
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
	var commit string
	if trial == "" {
		var err error
		if commit, err = cleanCommit(); err != nil {
			return err
		}
	}
	fmt.Println("seeding a server of its own…")
	stop, err := stage.StartServer(addr)
	if err != nil {
		return err
	}
	defer stop()
	browser, closeBrowser, err := stage.Browser()
	if err != nil {
		return err
	}
	defer closeBrowser()

	pictures, missed := take(browser, "http://"+addr)
	if trial == "" && missed != nil {
		return fmt.Errorf("no picture written:\n%w", missed)
	}
	landing, readme := landingDir, readmeFile
	if trial != "" {
		landing, readme = trial, filepath.Join(trial, "readme-today.webp")
	}
	if still, ok := pictures[readmeStill]; ok {
		delete(pictures, readmeStill)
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
		manifest, err := json.MarshalIndent(map[string]string{"screenshots": commit}, "", "  ")
		if err != nil {
			return err
		}
		if err := write(filepath.Join(landing, "manifest.json"), append(manifest, '\n')); err != nil {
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

// cleanCommit fails when the checkout differs from its commit in anything but the
// pictures: the manifest would name a commit they weren't taken from.
func cleanCommit() (string, error) {
	changed, err := git("status", "--porcelain", "--", ".", ":!"+landingDir, ":!"+readmeFile)
	if err != nil {
		return "", err
	}
	if changed != "" {
		return "", fmt.Errorf("commit first, or try with -trial <folder>: the manifest names the commit the pictures are of, and the checkout has changes:\n%s", changed)
	}
	return git("rev-parse", "HEAD")
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}
