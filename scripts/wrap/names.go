package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// words are the short names in use that are also words, which a comment may use as the
// word: a name of five letters or fewer is checked unless it is one of them. id is one,
// as prose names a Run's or a Cycle's id beside an id of something else.
var words = strings.Fields(`a added again all asked at back beat block body brief call
	calls cause class code codes cycle day days eaten eats edit email ended ends fibre field
	file find first floor focus form forms found from going got group held hint holds hour
	id ids index input item items kept key kind kinds known label last like line lines link list
	logs lot lots meta month more moved name named names need next note notes now on only
	open own owned page past path per plan query reply rest rice root row rows run send set
	sheet show shown side size slots spans step steps stock stop store sugar tag terms text
	times title to today tone tool typed under unit until value view want wants what when
	where why words write zone`)

// checked reports whether `name` is unlike a word: with a capital or a digit, as runID,
// or short and not one of words, as ctx.
func checked(name string) bool {
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.IsUpper(r) || unicode.IsDigit(r) }) {
		return true
	}
	return len(name) <= 5 && !slices.Contains(words, name)
}

// bareNames are the checked names `src`'s comments write bare, as "line: name", each in
// the doc comment of the function it names, or in a comment inside it.
func bareNames(src string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		var lists []*ast.FieldList
		var doc *ast.CommentGroup
		var body *ast.BlockStmt
		switch fn := n.(type) {
		case *ast.FuncDecl:
			lists = []*ast.FieldList{fn.Recv, fn.Type.TypeParams, fn.Type.Params, fn.Type.Results}
			doc, body = fn.Doc, fn.Body
		case *ast.FuncLit:
			lists = []*ast.FieldList{fn.Type.Params, fn.Type.Results}
			body = fn.Body
		default:
			return true
		}
		var groups []*ast.CommentGroup
		if doc != nil {
			groups = append(groups, doc)
		}
		for _, g := range f.Comments {
			if body != nil && g.Pos() > body.Lbrace && g.End() < body.Rbrace {
				groups = append(groups, g)
			}
		}
		for _, l := range lists {
			for _, field := range fieldsOf(l) {
				for _, name := range field.Names {
					if !checked(name.Name) {
						continue
					}
					for _, g := range groups {
						for _, c := range g.List {
							if isBare(c.Text, name.Name) {
								found = append(found, fmt.Sprintf("%d: %s", fset.Position(c.Pos()).Line, name.Name))
							}
						}
					}
				}
			}
		}
		return true
	})
	slices.Sort(found)
	return slices.Compact(found), nil
}

// fieldsOf is `l`'s fields, none when `l` is nil.
func fieldsOf(l *ast.FieldList) []*ast.Field {
	if l == nil {
		return nil
	}
	return l.List
}

// isBare reports whether `comment`, unless a directive, writes `name` as a word outside
// backticks: not part of a selector, a path or a string, nor the end of "don't".
func isBare(comment, name string) bool {
	return isComment(comment) && backtickName(comment, name) != comment
}

// backtickName is `comment` with `name`, and a field or method on it, in backticks
// wherever it is bare.
func backtickName(comment, name string) string {
	re := regexp.MustCompile("(^|[^\\w.'’\"{/=$#*@`-])(" + regexp.QuoteMeta(name) + "(?:\\.\\w+(?:\\(\\))?)*)($|[^\\w\"}/=(`-])")
	parts := strings.Split(comment, "`")
	for i := 0; i < len(parts); i += 2 {
		// Twice, as two of them one space apart share it.
		for range 2 {
			parts[i] = re.ReplaceAllString(parts[i], "$1`$2`$3")
		}
	}
	return strings.Join(parts, "`")
}

// backtickBareNames is `src` with the names bareNames finds in backticks, or as it is
// when it doesn't parse.
func backtickBareNames(src string) string {
	found, err := bareNames(src)
	if err != nil {
		return src
	}
	lines := strings.Split(src, "\n")
	for _, f := range found {
		n, name, _ := strings.Cut(f, ": ")
		i, _ := strconv.Atoi(n)
		code, comment, _ := strings.Cut(lines[i-1], "//")
		lines[i-1] = code + backtickName("//"+comment, name)
	}
	return strings.Join(lines, "\n")
}
