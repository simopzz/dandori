package web

import (
	"fmt"
	"regexp"
	"slices"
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
		var found []string
		for i, line := range strings.Split(src, "\n") {
			inline := slices.ContainsFunc(scriptTag.FindAllString(line, -1), func(tag string) bool {
				return !strings.Contains(tag, "src=")
			})
			if inline || hxOn.MatchString(line) {
				found = append(found, fmt.Sprintf("line %d: %s", i+1, strings.TrimSpace(line)))
			}
		}
		for _, line := range found {
			t.Errorf("%s holds script, which belongs in static/app.js, at %s", file, line)
		}
	}
}
