package app_test

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// A browser asks about every static file on each full page load, so it never shows a
// stale one, and downloads again only what changed.
func TestStaticFilesAreDownloadedOnceWhileUnchanged(t *testing.T) {
	h := apptest.Start(t)

	root := os.DirFS("../web/static")
	files := 0
	fileOf := map[string]string{}
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		path := "/static/" + name
		first := h.Get(t, path)
		if first.StatusCode != http.StatusOK || first.Body == "" {
			t.Errorf("GET %s status = %d with %d bytes, want 200 and the file", path, first.StatusCode, len(first.Body))
		}
		etag := first.Header.Get("ETag")
		if etag == "" {
			t.Errorf("%s has no ETag", path)
			return nil
		}
		if other, ok := fileOf[etag]; ok {
			t.Errorf("%s and %s have the same ETag %s: two copies of one file, or an ETag that ignores the content", path, other, etag)
		}
		fileOf[etag] = path
		if cc := first.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s Cache-Control = %q, want no-cache, so the browser asks before using its copy", path, cc)
		}

		again := h.GetIfNoneMatch(t, path, etag)
		if again.StatusCode != http.StatusNotModified || again.Body != "" {
			t.Errorf("GET %s with its ETag: status = %d with %d bytes, want 304 and no body", path, again.StatusCode, len(again.Body))
		}
		changed := h.GetIfNoneMatch(t, path, `W/"an-older-one"`)
		if changed.StatusCode != http.StatusOK || changed.Body != first.Body {
			t.Errorf("GET %s with an older ETag: status = %d with %d bytes, want 200 and the file", path, changed.StatusCode, len(changed.Body))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no static files found")
	}

	if res := h.Get(t, "/static/missing.css"); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET a missing static file: status = %d, want 404", res.StatusCode)
	}
}

// Each feature's script sits beside its templates and is handed to web.AddScript: every
// page loads them all, in the head and blocking, after app.js, whose whenParsed they use.
func TestEveryPageLoadsEachFeaturesScript(t *testing.T) {
	h := apptest.Start(t)

	written, err := filepath.Glob("../*/*.js")
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 {
		t.Fatal("no feature script found")
	}
	head, _, _ := strings.Cut(h.Get(t, "/sign-in").Body, "</head>")
	shared := []string{
		`<script src="/static/htmx.min.js"></script>`,
		`<script src="/static/hx-sse.min.js"></script>`,
		`<script src="/static/app.js"></script>`,
	}
	_, features, ok := strings.Cut(head, strings.Join(shared, ""))
	if !ok {
		t.Fatalf("the head doesn't load %v in this order: %s", shared, head)
	}
	loaded := map[string]string{}
	for _, tag := range regexp.MustCompile(`<script src="([^"]+)"></script>`).FindAllStringSubmatch(features, -1) {
		res := h.Get(t, tag[1])
		loaded[res.Body] = tag[1]
		if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s Cache-Control = %q, want no-cache", tag[1], cc)
		}
		if again := h.GetIfNoneMatch(t, tag[1], res.Header.Get("ETag")); again.StatusCode != http.StatusNotModified {
			t.Errorf("GET %s with its ETag: status = %d, want 304", tag[1], again.StatusCode)
		}
	}
	for _, path := range written {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := loaded[string(src)]; !ok {
			t.Errorf("no page loads %s: embed it and hand it to web.AddScript", path)
		}
	}
}

func TestStylesheetIsServedWithoutItsComments(t *testing.T) {
	h := apptest.Start(t)

	res := h.Get(t, "/static/app.css")
	if ct := res.Header.Get("Content-Type"); ct != "text/css; charset=utf-8" {
		t.Errorf("app.css Content-Type = %q", ct)
	}
	if _, comment, ok := strings.Cut(res.Body, "/*"); ok {
		t.Errorf("app.css is served with a comment: /*%.60s", comment)
	}
	for _, kept := range []string{
		`url(fonts/hanken-grotesk-latin.woff2) format("woff2")`,
		`url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'%3E`,
		`content: "! "`,
	} {
		if !strings.Contains(res.Body, kept) {
			t.Errorf("app.css is served without %s", kept)
		}
	}
}
