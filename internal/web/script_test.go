package web

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// scriptNotYetMoved are the templates whose script is still to move into app.js (#656). A
// file leaves the list as its script moves, and the list only shrinks.
var scriptNotYetMoved = map[string]bool{
	"ingredients/web_views.templ":  true,
	"planning/web_plan_grid.templ": true,
	"recipes/web_views.templ":      true,
	"runs/web_views.templ":         true,
	"today/web_views.templ":        true,
	"web/components.templ":         true,
	"web/layout.templ":             true,
}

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
		switch {
		case scriptNotYetMoved[file] && len(found) == 0:
			t.Errorf("%s holds no script any more: take it off scriptNotYetMoved", file)
		case !scriptNotYetMoved[file]:
			for _, line := range found {
				t.Errorf("%s holds script, which belongs in static/app.js, at %s", file, line)
			}
		}
	}
}
