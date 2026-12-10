// Command seeddoc writes docs/agents/seed.md from the dev seed's states table, in the
// directory it runs in: mise run seed-doc.
package main

import (
	"fmt"
	"os"

	"github.com/simopzz/dandori/internal/devmode"
)

func main() {
	if err := os.WriteFile("docs/agents/seed.md", []byte(devmode.SeedDoc()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
