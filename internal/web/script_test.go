package web

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	scriptTag = regexp.MustCompile(`<script\b[^>]*>`)
	hxOn      = regexp.MustCompile(`\bhx-on\b`)
)

// A template holds no script: no inline <script> body and no hx-on attribute. Script
// lives in static/app.js. See docs/agents/coding-standards.md.
func TestTemplatesHoldNoScript(t *testing.T) {
	for path, src := range ownFrontendSources(t) {
		if !strings.HasSuffix(path, ".templ") {
			continue
		}
		file := strings.TrimPrefix(path, "../")
		// The whole source, not each line: a tag can span lines.
		for _, at := range append(scriptTag.FindAllStringIndex(src, -1), hxOn.FindAllStringIndex(src, -1)...) {
			found := src[at[0]:at[1]]
			if strings.HasPrefix(found, "<script") && strings.Contains(found, "src=") {
				continue
			}
			line := strings.Count(src[:at[0]], "\n") + 1
			t.Errorf("%s holds script, which belongs in static/app.js, at line %d: %s", file, line, found)
		}
	}
}

func TestAppJSListensForCloseSheet(t *testing.T) {
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("addEventListener(%q", CloseSheet); !strings.Contains(string(js), want) {
		t.Errorf("static/app.js doesn't hold %s, so an answer's CloseSheet closes no sheet", want)
	}
}
