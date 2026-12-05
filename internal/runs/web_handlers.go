package runs

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// KindPage is what the Runs pages tell of one kind of Run. Each feature that starts a
// kind of Run builds its own.
type KindPage struct {
	// Kind is the kind of Run this tells of, as the feature starts it.
	Kind Kind
	// Name names a Run of the kind, such as "Reading a Recipe": on the Runs page's kind
	// filter, and as a Run's title when Describe gives none.
	Name web.Message
	// Opening is Dandori's first message in a Run's conversation, saying what it asked
	// the model and what it sent: what it sent itself is a click away under it.
	Opening web.Message
	// Describe tells of each Run of `list`, all of the kind, by its ID: its title and
	// what it made. A Run of the Runs page holds only the first line of what it was
	// asked, and no Trace. Without one, a Run is titled by its Name and made nothing.
	Describe func(ctx context.Context, list []Run) (map[int64]Description, error)
	// Tools tell each exchange with a tool the kind's model calls, by the tool's name, in
	// plain words. A tool without lines is told by its name.
	Tools map[string]ToolLines
	// ResultURL is where what the Run runID left is, or "" if it left nothing: the page
	// of a Run that has just succeeded goes there.
	ResultURL func(ctx context.Context, runID int64) (string, error)
	// TryAgainURL is where a failed Run's "Try again" button posts what the Run was
	// asked, as the form field text, to start another. Without one, there is no button.
	TryAgainURL string
	// Tab is the shell tab a Run of the kind belongs to, marked as current on its page.
	// Without one, the Runs tab.
	Tab web.Tab
	// About is what the Run's page tells under its header beyond the Run, such as what to
	// do after it failed, or nothing.
	About func(ctx context.Context, run Run) (templ.Component, error)
	// Reasons are why a Run of the kind fails, as its Trace tells it, beside the reasons
	// every Run can fail for, such as agent.NoResult: the model ended without what the
	// Run is for. A %s in one is what the failure said more, verbatim.
	Reasons map[agent.FailureReason]web.Message
}

// Description is what the Runs pages tell of a Run beyond its Trace.
type Description struct {
	// Title names the Run by what it was about, such as the Cycle it planned or the
	// Recipe it read.
	Title string
	// Outputs are what the Run made, each kind of thing in the order told, such as its
	// Plan Proposal, then its Recipe Drafts.
	Outputs []Output
}

// Output is one kind of thing a Run made. Text counts it in the User's Language, such as
// "a Plan Proposal" or "3 Recipe Drafts", linking Href unless that is "". A Stamp, unless
// Word is the zero Message, says what became of it. Items name each, linking each Href
// unless "", for the Run's "In this Run" panel.
type Output struct {
	Text  string
	Href  string
	Stamp web.StampKind
	Word  web.Message
	Items []OutputItem
}

// OutputItem is one thing a Run made, named Name, at Href unless that is "".
type OutputItem struct{ Name, Href string }

// ToolLines tell an exchange with a tool in plain words.
type ToolLines struct {
	// Asks is what the model asks, from the `input` it sent the tool.
	Asks func(input string) templ.Component
	// Answers is Dandori's answer, from what the tool said, `answer`: what it answered,
	// or when `refused` why it sent the request back.
	Answers func(answer string, refused bool) ToolAnswer
}

// ToolAnswer is Dandori's answer to a tool call in plain words: a Stamp of Stamp's kind,
// its word Word, then Line.
type ToolAnswer struct {
	Stamp web.StampKind
	Word  web.Message
	Line  templ.Component
}

// Handlers serve the Runs page, a Run's page and its live Trace, and cancel a Run.
type Handlers struct {
	Engine *Engine
	// Kinds are what the pages tell of each kind of Run.
	Kinds []KindPage
	Clock clock.Clock
	Log   *slog.Logger
}

// page is what the pages tell of the kind of Run `k`: nothing, for a kind no feature
// tells of.
func (h Handlers) page(k Kind) KindPage {
	for _, p := range h.Kinds {
		if p.Kind == k {
			return p
		}
	}
	return KindPage{}
}

// Show is the signed-in User's Run and its Trace so far.
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	run, found, err := h.Engine.Find(ctx, id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Run", err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	kind := h.page(run.Kind)
	// The page fetches itself as its Run ends: a Run that left something goes on to it.
	if r.URL.Query().Has("ended") && kind.ResultURL != nil && run.Status == Succeeded {
		href, err := kind.ResultURL(ctx, id)
		if err != nil {
			httpx.ServerError(w, r, h.Log, "find what the Run left", err)
			return
		}
		if href != "" {
			w.Header().Set("HX-Location", href)
			return
		}
	}
	about, err := h.describe(ctx, []Run{run})
	if err != nil {
		httpx.ServerError(w, r, h.Log, "tell what the Run made", err)
		return
	}
	var more templ.Component
	if kind.About != nil {
		if more, err = kind.About(ctx, run); err != nil {
			httpx.ServerError(w, r, h.Log, "tell what the Run is about", err)
			return
		}
	}
	again := ""
	if run.Status == Failed {
		again = kind.TryAgainURL
	}
	httpx.Render(w, r, h.Log, http.StatusOK, runPage(h.Clock.Now(), run, kind, about[run.ID], again, more))
}

// describe tells of each of `list` as its kind does, by its ID: a Run whose kind tells
// nothing is titled by its kind's name, or by what it was asked.
func (h Handlers) describe(ctx context.Context, list []Run) (map[int64]Description, error) {
	byKind := map[Kind][]Run{}
	for _, r := range list {
		byKind[r.Kind] = append(byKind[r.Kind], r)
	}
	about := make(map[int64]Description, len(list))
	for k, rs := range byKind {
		if p := h.page(k); p.Describe != nil {
			told, err := p.Describe(ctx, rs)
			if err != nil {
				return nil, err
			}
			maps.Copy(about, told)
		}
	}
	for _, r := range list {
		if d := about[r.ID]; d.Title == "" {
			d.Title = cmp.Or(headline(r.AskedText), web.T(ctx, h.page(r.Kind).Name))
			about[r.ID] = d
		}
	}
	return about, nil
}

// runsFilter is what the Runs page is searched for: the query q, matched in each Run's
// title and what it made, and the kind, "" for every kind.
type runsFilter struct {
	Query string
	Kind  Kind
}

// filterOf is the runsFilter `r` asks for.
func filterOf(r *http.Request) runsFilter {
	return runsFilter{Query: strings.TrimSpace(r.URL.Query().Get("q")), Kind: Kind(r.URL.Query().Get("kind"))}
}

// listed is the signed-in User's Runs, newest first, as `f` searches them, each with what
// it tells of itself.
func (h Handlers) listed(ctx context.Context, f runsFilter) ([]listedRun, error) {
	list, err := h.Engine.List(ctx)
	if err != nil {
		return nil, err
	}
	about, err := h.describe(ctx, list)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(f.Query)
	var shown []listedRun
	for _, r := range list {
		if f.Kind != "" && r.Kind != f.Kind {
			continue
		}
		d := about[r.ID]
		if query != "" && !strings.Contains(strings.ToLower(searchText(d)), query) {
			continue
		}
		shown = append(shown, listedRun{Run: r, About: d})
	}
	return shown, nil
}

// searchText is what a search of the Runs page matches in a Run described by `d`: its
// title, and what it made, each thing named.
func searchText(d Description) string {
	parts := []string{d.Title}
	for _, m := range d.Outputs {
		parts = append(parts, m.Text)
		for _, it := range m.Items {
			parts = append(parts, it.Name)
		}
	}
	return strings.Join(parts, "\n")
}

// listedRun is a Run on the Runs page with what it tells of itself.
type listedRun struct {
	Run
	About Description
}

// List is the signed-in User's Runs, newest first, searched as the query asks.
func (h Handlers) List(w http.ResponseWriter, r *http.Request) {
	f := filterOf(r)
	shown, err := h.listed(r.Context(), f)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Runs", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, runsPage(h.Clock.Now(), shown, h.Kinds, f))
}

// ShowList is the list of the Runs page alone, searched as the query asks, which the
// search swaps in as the User types, with the choice of kinds searched the same.
func (h Handlers) ShowList(w http.ResponseWriter, r *http.Request) {
	f := filterOf(r)
	shown, err := h.listed(r.Context(), f)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Runs", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, searchedList(h.Clock.Now(), shown, h.Kinds, f))
}

// Cancel cancels the signed-in User's Run if it is going, and goes back to its page,
// which shows how it ended.
func (h Handlers) Cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	found, err := h.Engine.Cancel(r.Context(), id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "cancel the Run", err)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, runURL(id), http.StatusSeeOther)
}

// Stream sends the signed-in User's Run's Trace Events as server-sent events: the stored
// ones after the last the browser has (Last-Event-ID, else ?after=), then each as it
// happens until the Run ends, then an "end" event. Trace Events are unnamed messages, the
// only ones htmx's hx-sse swaps in.
func (h Handlers) Stream(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	k, _, found, err := h.Engine.Status(ctx, id)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Run", err)
		return
	}
	kind := h.page(k)
	if !found {
		http.NotFound(w, r)
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	if last := r.Header.Get("Last-Event-ID"); last != "" {
		after, _ = strconv.Atoi(last)
	}
	// Follow before reading what is stored, so no Trace Event falls between.
	live, stop, following := h.Engine.Follow(id)
	if following {
		defer stop()
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher := http.NewResponseController(w)
	zone := h.Clock.Now().Location()
	send := func(ev StoredTraceEvent) bool {
		if ev.Seq <= after {
			return true
		}
		var b bytes.Buffer
		if err := traceEvent(ev, zone, kind).Render(ctx, &b); err != nil {
			h.Log.ErrorContext(ctx, "render a Trace Event", "err", err)
			return false
		}
		writeSSE(w, strconv.Itoa(ev.Seq), "", b.String())
		after = ev.Seq
		return true
	}
	catchUp := func() bool {
		stored, err := h.Engine.TraceAfter(ctx, id, after)
		if err != nil {
			h.Log.ErrorContext(ctx, "load the Trace", "err", err)
			return false
		}
		for _, ev := range stored {
			if !send(ev) {
				return false
			}
		}
		return flusher.Flush() == nil
	}
	if !catchUp() {
		return
	}
	for following {
		select {
		case ev, open := <-live:
			if !open { // the Run ended, or this fell behind: catch up from what is stored
				if !catchUp() {
					return
				}
				following = false
				continue
			}
			if !send(ev) || flusher.Flush() != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
	_, status, _, err := h.Engine.Status(ctx, id)
	if err != nil || status == Going {
		// It fell behind, or nothing here is running it: hang up without an end, and the
		// browser reconnects.
		return
	}
	writeSSE(w, "", "end", string(status))
	_ = flusher.Flush()
}

// writeSSE writes one server-sent event; one without a name is a message.
func writeSSE(w io.Writer, id, name, data string) {
	if id != "" {
		fmt.Fprintf(w, "id: %s\n", id)
	}
	if name != "" {
		fmt.Fprintf(w, "event: %s\n", name)
	}
	data = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(data)
	for line := range strings.SplitSeq(data, "\n") {
		fmt.Fprintf(w, "data: %s\n", line)
	}
	fmt.Fprint(w, "\n")
}

// Failure is why `run`, of the kind `k` tells of, failed, in the Language of `ctx`, as
// its Trace tells it: "" for a Run that didn't.
func (k KindPage) Failure(ctx context.Context, run Run) string {
	for _, ev := range run.Trace {
		if ev.Kind == agent.RunFailed {
			return failureLine(ctx, ev.TraceEvent, k)
		}
	}
	return ""
}
