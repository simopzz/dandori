package web

import "testing"

func TestCutCSSComments(t *testing.T) {
	for _, c := range []struct{ name, css, want string }{
		{"a comment", "a { b: c; } /* d */\ne { f: g; }", "a { b: c; } \ne { f: g; }"},
		{"a comment of several lines, with stars", "/** a\n * b **/c", "c"},
		{"two comments keep what is between them", "/* a */b/* c */", "b"},
		{"quotes and url( in a comment", `/* don't "url( */a/* ' */`, "a"},
		{"a double-quoted string", `a { content: "/* b */"; }`, `a { content: "/* b */"; }`},
		{"a single-quoted string", `a { content: '/* b */'; }`, `a { content: '/* b */'; }`},
		{"a string with an escaped quote", `"a\"/* b */"/* c */`, `"a\"/* b */"`},
		{"the other quote in a string", `"'"/* a */"'"`, `"'""'"`},
		{"an unquoted url", `url(//a/*/b.png)/* c */ url( a/*b*/ )`, `url(//a/*/b.png) url( a/*b*/ )`},
		{"an unquoted url opening with an escape", `url(\)/*a*/)/* b */`, `url(\)/*a*/)`},
		{"an escaped quote outside a string", `.a\"b/* c */ "d"`, `.a\"b "d"`},
		{"a quoted url with a parenthesis", `url("a)/*b*/")/* c */`, `url("a)/*b*/")`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := string(cutCSSComments([]byte(c.css))); got != c.want {
				t.Errorf("cutCSSComments(%q) = %q, want %q", c.css, got, c.want)
			}
		})
	}
}
