// Command names lists every name a diff adds in Go and templ, and every function whose
// body it changes, with their signatures and without their comments, for judging each
// name as a caller reads it: mise run names [base], the base being origin/main if none is
// given. Uncommitted changes count, untracked files don't.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func main() {
	base := "origin/main"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	mergeBase, err := git("merge-base", base, "HEAD")
	if err != nil {
		fail(err)
	}
	diff, err := git("diff", "-U0", "--no-ext-diff", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "--diff-filter=d",
		strings.TrimSpace(mergeBase), "--", "*.go", "*.templ", ":!*_templ.go")
	if err != nil {
		fail(err)
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		fail(err)
	}
	for _, file := range changedFiles(diff) {
		src, err := os.ReadFile(strings.TrimSpace(root) + "/" + file.path)
		if err != nil {
			fail(err)
		}
		for _, line := range namesIn(string(src), file) {
			fmt.Printf("%s:%s\n", file.path, line)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "names:", err)
	os.Exit(1)
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return string(out), err
}

// changedFile's changedLines are those the diff adds or changes.
type changedFile struct {
	path         string
	changedLines map[int]bool
}

var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

func changedFiles(diff string) []changedFile {
	var files []changedFile
	for line := range strings.Lines(diff) {
		if path, ok := strings.CutPrefix(line, "+++ b/"); ok {
			files = append(files, changedFile{path: strings.TrimSpace(path), changedLines: map[int]bool{}})
		}
		if m := hunkHeader.FindStringSubmatch(line); m != nil && len(files) > 0 {
			first, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			for i := range count {
				files[len(files)-1].changedLines[first+i] = true
			}
		}
	}
	return files
}

var templDeclaration = regexp.MustCompile(`^(templ|func|type|var|const) .*`)

// namesIn is each name as "line: declaration". A templ file, or a Go one that doesn't
// parse, gives only the declarations at its left margin.
func namesIn(src string, file changedFile) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		var found []string
		for i, line := range strings.Split(src, "\n") {
			if file.changedLines[i+1] && templDeclaration.MatchString(line) {
				found = append(found, fmt.Sprintf("%d: %s", i+1, strings.TrimSuffix(line, " {")))
			}
		}
		return found
	}
	lineOf := func(p token.Pos) int { return fset.Position(p).Line }
	var found []string
	add := func(at token.Pos, declaration string) {
		found = append(found, fmt.Sprintf("%d: %s", lineOf(at), declaration))
	}
	text := func(n any) string {
		var b strings.Builder
		_ = printer.Fprint(&b, fset, n)
		return strings.Join(strings.Fields(b.String()), " ")
	}
	fields := func(owner string, list *ast.FieldList) {
		for _, field := range list.List {
			for _, name := range field.Names {
				if file.changedLines[lineOf(name.Pos())] {
					add(name.Pos(), fmt.Sprintf("%s.%s %s", owner, name.Name, text(field.Type)))
				}
			}
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			for l := lineOf(d.Pos()); l <= lineOf(d.End()); l++ {
				if file.changedLines[l] {
					add(d.Pos(), text(&ast.FuncDecl{Recv: d.Recv, Name: d.Name, Type: d.Type}))
					break
				}
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if file.changedLines[lineOf(s.Pos())] {
						add(s.Pos(), "type "+s.Name.Name)
					}
					if st, ok := s.Type.(*ast.StructType); ok {
						fields(s.Name.Name, st.Fields)
					}
				case *ast.ValueSpec:
					for _, name := range s.Names {
						if name.Name != "_" && file.changedLines[lineOf(name.Pos())] {
							add(name.Pos(), d.Tok.String()+" "+name.Name)
						}
					}
				}
			}
		}
	}
	return slices.Compact(found)
}
