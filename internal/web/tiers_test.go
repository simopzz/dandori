package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// shared are the internal packages of shared machinery, not features: ADR-0006's tiers
// are a feature's. Every other package under internal is held to them.
var shared = []string{"agent", "app", "apptest", "clock", "db", "demo", "devmode", "domain", "htmlpage", "httpx", "landing", "story", "telemetry", "web"}

// sqlCalls are the pgx methods that reach the database. Each takes a context first, so a
// call without arguments, such as r.URL.Query(), is not one.
var sqlCalls = []string{"Exec", "Query", "QueryRow", "SendBatch", "CopyFrom"}

// sqlWrite is a word of SQL that writes or locks rows: FOR UPDATE ends in UPDATE.
var sqlWrite = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE)\b`)

// tier is one of ADR-0006's tiers, as the prefix naming a feature's file.
type tier string

const (
	tierWeb     tier = "web_"
	tierService tier = "service"
	tierStore   tier = "store"
)

// fileTier is the tier a file's `name` puts it in: web_*, service.go or service_*,
// store.go or store_*. `ok` is false for any other `name`.
func fileTier(name string) (t tier, ok bool) {
	if strings.HasPrefix(name, string(tierWeb)) {
		return tierWeb, true
	}
	for _, t := range []tier{tierService, tierStore} {
		if name == string(t)+".go" || strings.HasPrefix(name, string(t)+"_") {
			return t, true
		}
	}
	return "", false
}

// Each file of a feature holds one of ADR-0006's tiers, named by its prefix: web_ files
// are the only ones importing internal/web or internal/httpx, store files the only ones
// calling the database, and a store file's exported functions are reads.
func TestFeatureFilesKeepToTheirTier(t *testing.T) {
	packages, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		if !p.IsDir() || slices.Contains(shared, p.Name()) {
			continue
		}
		files, err := filepath.Glob(filepath.Join("..", p.Name(), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		var stores []*ast.File
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			if f := checkTier(t, fset, path); f != nil {
				stores = append(stores, f)
			}
		}
		checkExportsRead(t, fset, stores)
	}
}

// The flow runs from a feature's handlers to its Service to its store, never back: a
// store file calls no function its package declares in a service or web_ file (ADR-0006).
// A store loads; what to make of what it loaded is the Service's.
func TestStoresCallNoServiceOrHandler(t *testing.T) {
	packages, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packages {
		if !p.IsDir() || slices.Contains(shared, p.Name()) {
			continue
		}
		files, err := filepath.Glob(filepath.Join("..", p.Name(), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		above := map[string]bool{} // the package's functions declared in service and web_ files
		var stores []*ast.File
		for _, path := range files {
			tier, ok := fileTier(filepath.Base(path))
			if !ok || strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			if tier == tierStore {
				stores = append(stores, f)
				continue
			}
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
					above[fn.Name.Name] = true
				}
			}
		}
		for _, f := range stores {
			ast.Inspect(f, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Ident); ok && above[id.Name] {
						t.Errorf("%s: a store calls %s, a service or web_ function: the flow runs service to store, never back (ADR-0006)", fset.Position(call.Pos()), id.Name)
					}
				}
				return true
			})
		}
	}
}

// checkTier reports where the file at `path` breaks its tier's rules, and is the file,
// parsed into `fset`, if it is a store's.
func checkTier(t *testing.T, fset *token.FileSet, path string) (store *ast.File) {
	tier, ok := fileTier(filepath.Base(path))
	if !ok {
		t.Errorf("%s: a feature's file is named by its tier: web_*, service.go, service_*, store.go or store_* (ADR-0006)", path)
		return nil
	}
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if tier != tierWeb {
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasSuffix(p, "/internal/web") || strings.HasSuffix(p, "/internal/httpx") {
				t.Errorf("%s: imports %s, which only a web_ file does (ADR-0006)", fset.Position(imp.Pos()), p)
			}
		}
	}
	if tier == tierStore {
		return f
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains(sqlCalls, sel.Sel.Name) {
			t.Errorf("%s: calls %s, which only a store file does (ADR-0006)", fset.Position(call.Pos()), sel.Sel.Name)
		}
		return true
	})
	return nil
}

// checkExportsRead reports an exported function of a package's `stores` whose SQL writes
// or locks, its own or that of an unexported function of `stores` it calls, however deep:
// another feature, or app's wiring, calls it, and a write it may call belongs in a
// service file, holding every rule its owner holds for it.
//
// shortcut: it reads string literals in function bodies, not a package-level const;
// follow those if an exported write slips past.
func checkExportsRead(t *testing.T, fset *token.FileSet, stores []*ast.File) {
	funcs := map[string]*ast.FuncDecl{}
	for _, f := range stores {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	for name, fn := range funcs {
		if !fn.Name.IsExported() {
			continue
		}
		seen := map[string]bool{name: true}
		for todo := []*ast.FuncDecl{fn}; len(todo) > 0; todo = todo[1:] {
			ast.Inspect(todo[0].Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BasicLit:
					if w := sqlWrite.FindString(n.Value); n.Kind == token.STRING && w != "" {
						t.Errorf("%s: %s's SQL says %s, through %s, but an exported store function is a read: a write another feature may call lives in a service file, beside the rules it must hold (ADR-0006)", fset.Position(n.Pos()), name, w, todo[0].Name.Name)
					}
				case *ast.Ident:
					if callee, ok := funcs[n.Name]; ok && !seen[n.Name] && !callee.Name.IsExported() {
						seen[n.Name] = true
						todo = append(todo, callee)
					}
				}
				return true
			})
		}
	}
}
