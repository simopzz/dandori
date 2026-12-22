package web

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// order is ADR-0006's feature order: each feature imports only those before it.
var order = []string{"ledger", "ingredients", "recipes", "profile", "kitchen", "planning", "today"}

// machinery are all the packages under internal that are shared machinery, not features:
// shared, which tiers_test exempts from the tiers, and auth and runs, which keep a
// feature's tiers.
var machinery = append([]string{"auth", "runs"}, shared...)

const internalPkg = "github.com/simopzz/dandori/internal/"

// Every package under internal is shared machinery or a feature in order, a feature
// imports no feature after it, and shared machinery none but in app, which wires them
// (ADR-0006): a feature reaches one above it by URL, by a foreign key, or by a function
// app wires in.
func TestFeaturesKeepTheirOrder(t *testing.T) {
	packages, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		if !p.IsDir() || p.Name() == "app" {
			continue
		}
		place := slices.Index(order, p.Name()) // -1 for machinery, before every feature
		if place < 0 && !slices.Contains(machinery, p.Name()) {
			t.Errorf("internal/%s is neither shared machinery nor a feature in ADR-0006's order: give it a place in both", p.Name())
			continue
		}
		files, err := filepath.Glob(filepath.Join("..", p.Name(), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		nested, err := filepath.Glob(filepath.Join("..", p.Name(), "*", "*.go")) // agent's models
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, nested...)
		fset := token.NewFileSet()
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				pkg, _ := strconv.Unquote(imp.Path.Value)
				name, ok := strings.CutPrefix(pkg, internalPkg)
				if ok && slices.Index(order, name) > place {
					t.Errorf("%s: %s imports %s, after it in ADR-0006's order, where shared machinery comes first: reach it by URL, a foreign key or a function app wires in", fset.Position(imp.Pos()), p.Name(), name)
				}
			}
		}
	}
}

// The dev mode's clock switch and User switch must never be deployed, and the demo is.
func TestTheDemoDoesNotDependOnTheDevMode(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "../demo").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	if slices.Contains(strings.Fields(string(out)), internalPkg+"devmode") {
		t.Error("internal/demo depends on internal/devmode: what both need belongs in internal/story")
	}
}
