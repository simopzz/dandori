package main

import (
	"html/template"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
)

// Group is a page of the app and every entry that showed it, one per User and state, to
// compare across Users.
type Group struct {
	Page    string
	Entries []Entry
}

// groups are `entries` by the page each shows, in the order the pages first come.
func groups(entries []Entry) []Group {
	var gs []Group
	at := map[string]int{}
	for _, e := range entries {
		p := pagePattern(e.State.Path)
		i, ok := at[p]
		if !ok {
			i = len(gs)
			at[p] = i
			gs = append(gs, Group{Page: p})
		}
		gs[i].Entries = append(gs[i].Entries, e)
	}
	return gs
}

var (
	id  = regexp.MustCompile(`^[0-9]+$`)
	day = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// pagePattern is the page `path` shows, whatever its User: each id is {id} and each day
// {day}, in the path and the query.
func pagePattern(path string) string {
	general := func(s string) string {
		switch {
		case id.MatchString(s):
			return "{id}"
		case day.MatchString(s):
			return "{day}"
		}
		return s
	}
	p, query, _ := strings.Cut(path, "?")
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = general(s)
	}
	p = strings.Join(segments, "/")
	if query == "" {
		return p
	}
	var params []string
	for pair := range strings.SplitSeq(query, "&") {
		k, v, _ := strings.Cut(pair, "=")
		if v, err := url.QueryUnescape(v); err == nil {
			params = append(params, k+"="+general(v))
		}
	}
	return p + "?" + strings.Join(params, "&")
}

// writeIndex writes `t` as the HTML page `file`: the entries that didn't show their state
// first, then every page with its entries.
func writeIndex(file string, t Tour) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	data := struct {
		Tour
		Missed []Entry
		Groups []Group
	}{t, t.missedEntries(), groups(t.Entries)}
	if err := index.Execute(f, data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

var index = template.Must(template.New("index").Funcs(template.FuncMap{
	"language": func(l domain.Language) string {
		return map[domain.Language]string{domain.English: "English", domain.Italian: "Italian", "": "no Language"}[l]
	},
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Screenshot tour of the dev seed</title>
<style>
  body { font: 15px/1.45 system-ui, sans-serif; margin: 2rem; color: #111; background: #f4f2ee; }
  h1 { margin: 0 0 .25rem; }
  h2 { margin: 3rem 0 1rem; font-family: ui-monospace, monospace; font-size: 1.1rem; border-bottom: 2px solid #111; }
  code { font-family: ui-monospace, monospace; }
  nav ul { columns: 3; padding-left: 1.2rem; }
  .missed { background: #fff; border: 2px solid #b00; padding: .5rem 1rem; }
  .entry { background: #fff; padding: 1rem; margin: 0 0 1.5rem; }
  .entry header { margin-bottom: .75rem; }
  .who { font-weight: 600; }
  .verdict { font-size: .9em; }
  .ok { color: #070; } .unchecked { color: #666; } .bad { color: #b00; font-weight: 600; }
  .shots { display: flex; gap: 1rem; align-items: flex-start; }
  .shots a { display: block; border: 1px solid #ccc; }
  .shots img { display: block; }
  .desktop img { width: 640px; } .phone img { width: 195px; }
</style>
</head>
<body>
<h1>Screenshot tour of the dev seed</h1>
<p>{{len .Entries}} entries of <code>docs/agents/seed.md</code>'s states table, from <code>{{.Base}}</code> at <strong>{{.Clock}}</strong>, each at desktop (1280px) and phone (390px) width: a page whole, a sheet as the window it opens over shows it. Grouped by page to compare it across Users. A screenshot opens full size.</p>

{{if .Missed}}
<section class="missed">
<h3>{{len .Missed}} didn't show the state the table says</h3>
<ul>{{range .Missed}}<li><a href="#e{{.N}}"><code>{{.State.Path}}</code></a> as {{.State.User.Email}}: {{range $i, $p := .Problems}}{{if $i}}; {{end}}{{$p}}{{end}}</li>{{end}}</ul>
</section>
{{else}}
<p class="ok">Every entry with a text to look for shows it. The others are marked <em>not checked</em>: judge them by eye.</p>
{{end}}

<nav><h3>Pages</h3><ul>{{range .Groups}}<li><a href="#{{.Page}}"><code>{{.Page}}</code></a> ({{len .Entries}})</li>{{end}}</ul></nav>

{{range .Groups}}
<h2 id="{{.Page}}">{{.Page}}</h2>
{{range .Entries}}
<article class="entry" id="e{{.N}}">
<header>
  <div><span class="who">{{.State.User.Email}}</span> ({{language .State.User.Language}}) · <code>{{.State.Path}}</code>{{range $i, $o := .State.Openers}}{{if $i}} and{{else}}, opened from{{end}} <code>{{$o}}</code>{{end}}{{with .State.Fold}}, “{{.}}” opened{{end}} · #{{.N}}</div>
  <div>{{.State.Shows}}</div>
  <div class="verdict">{{if .Problems}}<span class="bad">Not as the table says: {{range $i, $p := .Problems}}{{if $i}}; {{end}}{{$p}}{{end}}</span>{{else if .IsChecked}}<span class="ok">Shows “{{.State.Sees}}”.</span>{{else}}<span class="unchecked">Not checked: the table gives no text to look for.</span>{{end}}</div>
</header>
<div class="shots">
  <a class="desktop" href="{{.Desktop}}"><img src="{{.Desktop}}" alt="{{.State.Path}} at desktop width" loading="lazy"></a>
  <a class="phone" href="{{.Phone}}"><img src="{{.Phone}}" alt="{{.State.Path}} at phone width" loading="lazy"></a>
</div>
</article>
{{end}}
{{end}}
</body>
</html>
`))
