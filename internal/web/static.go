package web

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"time"
)

// staticFile is a file under /static/ as it is served.
type staticFile struct {
	body []byte
	etag string
}

// staticFiles reads every file of `files`, by its path.
func staticFiles(files fs.FS) (map[string]staticFile, error) {
	served := map[string]staticFile{}
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		if path == "app.css" {
			body = cutCSSComments(body)
		}
		// The ETag is weak because Caddy compresses text: it rewrites a strong one for
		// each encoding, and leaves a weak one as it is.
		served[path] = staticFile{body, fmt.Sprintf(`W/"%x"`, sha256.Sum256(body))}
		return nil
	})
	return served, err
}

// serveStatic serves `files` by the request's {path}. With no-cache the browser keeps a
// file but asks before each use whether it changed, so what a deploy changes shows at the
// next full page load.
func serveStatic(files map[string]staticFile) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.PathValue("path")
		file, ok := files[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", file.etag)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(file.body))
	}
}

// cssCommentOrLiteral matches a comment, or what can hold a /* or a quote that opens
// nothing: an escape, a string or an unquoted url(). A quoted url() is matched by
// its string.
var cssCommentOrLiteral = regexp.MustCompile(`(?is)/\*.*?\*/` +
	`|\\.` +
	`|"(?:\\.|[^"\\])*"` +
	`|'(?:\\.|[^'\\])*'` +
	`|url\(\s*(?:\\.|[^\s"')\\])(?:\\.|[^)\\])*\)`)

// cutCSSComments is `css` with its comments cut and the rest as it was. A comment that
// alone separates two words would join them: write a space beside it.
func cutCSSComments(css []byte) []byte {
	return cssCommentOrLiteral.ReplaceAllFunc(css, func(match []byte) []byte {
		if bytes.HasPrefix(match, []byte("/*")) {
			return nil
		}
		return match
	})
}
