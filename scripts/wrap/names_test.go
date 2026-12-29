package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// A Go comment writes its function's parameters, named results and receiver as `name`
// (docs/agents/coding-standards.md). Only a name that isn't a word can be told from the
// prose around it, so only those are checked; templ files aren't.
func TestCommentNames(t *testing.T) {
	err := walk("../..", func(path, src string) error {
		if filepath.Ext(path) != ".go" {
			return nil
		}
		found, err := bareNames(src)
		for _, f := range found {
			t.Errorf("%s:%s: write it as `name` (mise run format does)", path, f)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The check itself: what it finds, and what it leaves alone.
func TestBareNames(t *testing.T) {
	// Each source follows "package p", so its first line is 2.
	cases := []struct {
		name, src string
		want      []string
	}{
		{"marked", "// f is `p` as is.\nfunc f(p int) {}", nil},
		{"bare", "// f is p as is.\nfunc f(p int) {}", []string{"2: p"}},
		{"a selector, marked", "// f is `p.X`.\nfunc f(p T) {}", nil},
		{"a word", "// f starts from now.\nfunc f(from, now int) {}", nil},
		{"a long name is a word", "// f is the normalised one.\nfunc f(normalised string) {}", nil},
		{"camel case", "// f runs runID.\nfunc f(runID int) {}", []string{"2: runID"}},
		{"a fragment", "// f links to #p.\nfunc f(p int) {}", nil},
		{"don't", "// f doesn't fail.\nfunc f(t T) {}", nil},
		{"a receiver", "// f is s.\nfunc (s S) f() {}", []string{"2: s"}},
		{"a result", "// f is n.\nfunc f() (n int) { return }", []string{"2: n"}},
		{"in the body", "func f(p int) {\n\t// p again\n\t_ = p\n}", []string{"3: p"}},
		{"a closure's", "var f = func(q int) {\n\t// with q\n\t_ = q\n}", []string{"3: q"}},
		{"another function's", "// g has p.\nfunc g() {}\nfunc f(p int) {}", nil},
		{"a directive", "func f(p int) {\n\t//nolint:p\n\t_ = p\n}", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := bareNames("package p\n" + c.src)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("bareNames = %q, want %q", got, c.want)
			}
		})
	}
}

func TestBacktickBareNames(t *testing.T) {
	src := "package p\n\n// f is p, not `p` or p.X().\nfunc f(p, now int) {\n\t// from now p\n}\n"
	want := "package p\n\n// f is `p`, not `p` or `p.X()`.\nfunc f(p, now int) {\n\t// from now `p`\n}\n"
	if got := backtickBareNames(src); got != want {
		t.Errorf("backtickBareNames = %q, want %q", got, want)
	}
	if broken := "package p\nfunc f(p {"; backtickBareNames(broken) != broken {
		t.Error("backtickBareNames changed a file that doesn't parse")
	}
}
