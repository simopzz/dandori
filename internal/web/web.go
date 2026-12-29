// Package web is the app shell: the Document every page is, the Layout the app's pages
// render in, the shell's own pages, and the static assets. Each feature keeps its
// own pages.
package web

import (
	"context"
	"embed"
	"io/fs"
	"maps"
	"net/http"
	"sync"

	"github.com/simopzz/dandori/internal"
)

// static holds the vendored htmx.min.js, which is htmx 4.0.1 (BSD-2-Clause) from
// https://unpkg.com/htmx.org@4.0.1/dist/htmx.min.js. It boosts every page (ADR 0009).
// Next to it, hx-sse.min.js is its SSE extension, of the same version and licence, from
// https://unpkg.com/htmx.org@4.0.1/dist/ext/hx-sse.min.js: a Run's page follows its Trace
// live through it. The htmx-guidance and htmx-debugging skills in .agents/skills and
// .claude/skills come from the same package's dist/skills: upgrade them with htmx.
//
// static/faro-web-sdk.min.js is Grafana's Faro Web SDK 2.13.0 (Apache-2.0), from
// https://unpkg.com/@grafana/faro-web-sdk@2.13.0/dist/bundle/faro-web-sdk.iife.js
// (sha256-hXQcRf0f1IdcXyWpWnlA4RceoR4wioPYj9XzpdyrjBw=): Faro starts it, static/faro.js,
// in production only (ADR 0020).
//
// static/fonts holds Hanken Grotesk (variable, latin and latin-ext) and a subset of Zen
// Kaku Gothic New 700 holding only the kana and kanji the pages show (段取り and the pages'
// datelines), both SIL OFL 1.1 (static/fonts/OFL.txt), both from Google Fonts: the first
// fetched by `impeccable font-fetch "Hanken Grotesk"`, the second from css2's text=
// parameter, which subsets on the server. A dateline in new kanji needs it fetched again
// with them:
//
//	https://fonts.googleapis.com/css2?family=Zen+Kaku+Gothic+New:wght@700&text=段取り今日…
//
// static/icon-192.png and icon-512.png are drawn from icon.svg: 段 reversed, white on an
// ink block as the current tab is, inside the maskable safe zone. Its 段 is set in the
// same Zen Kaku Gothic New 700 subset, which rsvg-convert finds through fontconfig once
// woff2_decompress has made it a .ttf in a font directory; render it again with
// `rsvg-convert -w 512 -h 512 icon.svg -o static/icon-512.png`, and -w 192 -h 192
// for icon-192.png.
//
// static/favicon-16.png and favicon-32.png, the browser tab's at 1x and 2x, are drawn the
// same way from favicon.svg, at -w 16 -h 16 and -w 32 -h 32: the same 段 on ink, but
// nearly filling the square and centred by its ink, as a tab masks nothing and at 16px
// its strokes need every pixel.
//
// static/social-preview.png, the picture a shared link shows, is drawn the same way from
// social-preview.svg, with no -w or -h: the landing page's opening over the name. It
// needs hanken-grotesk-latin.woff2 made a .ttf too.
//
//go:embed static
var static embed.FS

// themeColour is the browser chrome's colour: the ground, --color-bg in app.css. The
// manifest's theme_color and background_color match it.
const themeColour = "#ffffff"

//go:embed root/manifest.webmanifest
var manifest []byte

//go:embed root/sw.js
var serviceWorker []byte

// The service worker must live at the root to control the whole app.
func Assets(mux *http.ServeMux) {
	files, err := servedStaticFiles()
	if err != nil {
		panic(err)
	}
	mux.HandleFunc("GET /static/{path...}", serveStatic(files))
	mux.HandleFunc("GET /manifest.webmanifest", serveBytes("application/manifest+json", manifest))
	mux.HandleFunc("GET /sw.js", serveBytes("text/javascript; charset=utf-8", serviceWorker))
}

// servedStaticFiles is the embedded static files as they are served. They can't change
// while the process runs, so it is built once: the tests start the app hundreds of times.
var servedStaticFiles = sync.OnceValues(func() (map[string]staticFile, error) {
	sub, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}
	files, err := staticFiles(sub)
	if err != nil {
		return nil, err
	}
	scripts, err := staticFiles(internal.Scripts)
	if err != nil {
		return nil, err
	}
	maps.Copy(files, scripts)
	return files, nil
})

// featureScripts are the features' scripts, by their paths under /static/.
var featureScripts = sync.OnceValue(func() []string {
	paths, err := fs.Glob(internal.Scripts, "*/*.js")
	if err != nil {
		panic(err)
	}
	return paths
})

func serveBytes(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Write(body)
	}
}

type faroKey struct{}

// Faro serves `next` with the Faro collector's `url`, which Document sends the browser's
// telemetry to (static/faro.js). Without one, as in `mise run dev` and the tests, the
// pages load no Faro at all.
func Faro(url string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if url == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), faroKey{}, url)))
		})
	}
}

// WithoutFaro keeps Faro off a page anyone can open, which promises it loads none.
func WithoutFaro(ctx context.Context) context.Context { return context.WithValue(ctx, faroKey{}, "") }

// faroURL is "" in the demo, whatever is configured: it watches no Visitor's browser.
func faroURL(ctx context.Context) string {
	if InDemo(ctx) {
		return ""
	}
	url, _ := ctx.Value(faroKey{}).(string)
	return url
}
