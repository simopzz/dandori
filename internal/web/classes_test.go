package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// unwrittenClasses are app.css's classes that no source writes whole, each with
// the reason.
var unwrittenClasses = map[string]string{
	"htmx-request":        "htmx sets it while a request is in flight",
	"slot-breakfast":      `"slot-" and a domain.SlotKind`,
	"slot-lunch":          `"slot-" and a domain.SlotKind`,
	"slot-snack":          `"slot-" and a domain.SlotKind`,
	"slot-dinner":         `"slot-" and a domain.SlotKind`,
	"slot-lane-breakfast": `"slot-lane-" and a domain.SlotKind`,
	"slot-lane-lunch":     `"slot-lane-" and a domain.SlotKind`,
	"slot-lane-snack":     `"slot-lane-" and a domain.SlotKind`,
	"slot-lane-dinner":    `"slot-lane-" and a domain.SlotKind`,
	"stamp-assumed":       `"stamp-" and a StampKind`,
	"stamp-tentative":     `"stamp-" and a StampKind`,
	"stamp-sent-back":     `"stamp-" and a StampKind`,
	"stamp-succeeded":     `"stamp-" and a StampKind`,
	"stamp-void":          `"stamp-" and a StampKind`,
}

// Dead CSS goes with the markup it served: every class app.css styles is one a template
// or non-test Go code gives an element. A class without CSS is fine, as a hook for a
// script or a test.
func TestEveryStyledClassIsUsed(t *testing.T) {
	css, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	used := usedClasses(t)
	seen, unwritten := map[string]bool{}, map[string]bool{}
	for _, class := range styledClasses(string(css)) {
		if seen[class.text] {
			continue
		}
		seen[class.text] = true
		switch {
		case used[class.text]:
		case unwrittenClasses[class.text] != "":
			unwritten[class.text] = true
		default:
			t.Errorf("app.css line %d styles .%s, which no template or Go code uses: delete its rules, or list it in unwrittenClasses if its name is built at runtime. A class passed through Go is read only from a parameter or variable named class or cls", class.line, class.text)
		}
	}
	checkAllowedUsed(t, unwrittenClasses, unwritten)
}

var (
	cssPrelude  = regexp.MustCompile(`[^{}]+\{`)
	cssClass    = regexp.MustCompile(`\.([a-zA-Z_][\w-]*)`)
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	classAttr   = regexp.MustCompile(`(?:^|\s)class="([^"]*)"`)
)

// styledClasses are the classes in the selectors of `css`, each with its line.
func styledClasses(css string) []literal {
	css = withoutCSSComments(css)
	var found []literal
	for _, p := range cssPrelude.FindAllStringIndex(css, -1) {
		for _, c := range cssClass.FindAllStringSubmatchIndex(css[p[0]:p[1]], -1) {
			found = append(found, literal{strings.Count(css[:p[0]+c[0]], "\n") + 1, css[p[0]+c[2] : p[0]+c[3]]})
		}
	}
	return found
}

// usedClasses are the classes our Go code gives elements, the code templ generates from
// the templates included, tests and their harness left out. It reads them only where a
// class is given, so the same word in a comment, a prompt or a key is no use of it: in a
// class="…" attribute, in a template's class={ … }, and in what is passed to a parameter,
// or assigned to a variable, named class or cls.
func usedClasses(t *testing.T) map[string]bool {
	t.Helper()
	var files []*ast.File
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "apptest" {
			return filepath.SkipDir
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		files = append(files, file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// Where each function that takes a class takes it, by its package and name.
	classParams := map[string]int{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			i := 0
			for _, field := range fn.Type.Params.List {
				for _, name := range field.Names {
					if holdsClass(name) {
						classParams[file.Name.Name+"."+fn.Name.Name] = i
					}
					i++
				}
			}
		}
	}

	used := map[string]bool{}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				markup := htmlComment.ReplaceAllString(stringValue(n), "")
				for _, attr := range classAttr.FindAllStringSubmatch(markup, -1) {
					addClasses(used, attr[1])
				}
			case *ast.ValueSpec:
				// templ puts a class={ … } in a variable of its own, a list.
				for i, value := range n.Values {
					list, ok := value.(*ast.CompositeLit)
					if !ok || !strings.HasPrefix(n.Names[i].Name, "templ_") {
						continue
					}
					for _, e := range list.Elts {
						addClassesIn(used, e)
					}
				}
			case *ast.AssignStmt:
				for i, to := range n.Lhs {
					if name, ok := to.(*ast.Ident); ok && holdsClass(name) && len(n.Lhs) == len(n.Rhs) {
						addClassesIn(used, n.Rhs[i])
					}
				}
			case *ast.CallExpr:
				if i, ok := classParams[calledName(file, n)]; ok && i < len(n.Args) {
					addClassesIn(used, n.Args[i])
				}
			}
			return true
		})
	}
	return used
}

// holdsClass reports whether the parameter or variable `name` is named as one that
// holds classes.
func holdsClass(name *ast.Ident) bool { return name.Name == "class" || name.Name == "cls" }

// calledName is the package and name of the function `call` calls in `file`, or "".
func calledName(file *ast.File, call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return file.Name.Name + "." + fn.Name
	case *ast.SelectorExpr:
		if pkg, ok := fn.X.(*ast.Ident); ok {
			return pkg.Name + "." + fn.Sel.Name
		}
	}
	return ""
}

// addClassesIn adds to `used` the classes `e` writes: a string, strings joined with +, or
// what a templ.KV gives when its condition holds.
func addClassesIn(used map[string]bool, e ast.Expr) {
	switch e := e.(type) {
	case *ast.BasicLit:
		addClasses(used, stringValue(e))
	case *ast.BinaryExpr:
		addClassesIn(used, e.X)
		addClassesIn(used, e.Y)
	case *ast.CallExpr:
		if fn, ok := e.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "KV" && len(e.Args) > 0 {
			addClassesIn(used, e.Args[0])
		}
	}
}

// addClasses adds to `used` each of `classes`, separated by spaces.
func addClasses(used map[string]bool, classes string) {
	for _, class := range strings.Fields(classes) {
		used[class] = true
	}
}

// stringValue is the string `lit` writes, or "" when it isn't one.
func stringValue(lit *ast.BasicLit) string {
	if lit.Kind != token.STRING {
		return ""
	}
	s, _ := strconv.Unquote(lit.Value)
	return s
}
