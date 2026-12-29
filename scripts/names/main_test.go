package main

import (
	"slices"
	"testing"
)

func TestNamesIn(t *testing.T) {
	src := "package p\n\ntype T struct {\n\tOld int\n\tNew string\n}\n\n// f is told.\nfunc (t T) f(a int) (done bool) {\n\treturn a > 1\n}\n\nfunc untouched() {}\n\nconst x = 1\n"
	file := changedFiles("+++ b/p.go\n@@ -4,0 +5 @@\n+\tNew string\n@@ -9 +10 @@\n@@ -13,0 +15 @@\n")[0]
	want := []string{"5: T.New string", "9: func (t T) f(a int) (done bool)", "15: const x"}
	if got := namesIn(src, file); !slices.Equal(got, want) {
		t.Errorf("namesIn = %q, want %q", got, want)
	}
	templ := "package p\n\ntempl Row(id int) {\n\t<p></p>\n}\n"
	if got := namesIn(templ, changedFiles("+++ b/p.templ\n@@ -2,0 +3,3 @@\n")[0]); !slices.Equal(got, []string{"3: templ Row(id int)"}) {
		t.Errorf("a templ file's names = %q", got)
	}
}
