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

// KindPage is built by each feature that starts a kind of Run.
type KindPage struct {
	Kind Kind
	// Name is a Run's title when Describe gives none.
	Name web.Message
	// Opening says what Dandori asked the model and what it sent: what it sent itself is
	// a click away under it.
	Opening web.Message
	// Describe is given Runs all of the kind, each with only the first line of what it
	// was asked, and no Trace. Without one, a Run is titled by its Name and made nothing.
	Describe func(ctx context.Context, list []Run) (map[int64]Description, error)
	// Tools are by the tool's name. A tool without lines is told by its name.
	Tools map[string]ToolLines
	// ResultURL is "" if the Run left nothing: the page of a Run that has just succeeded
	// goes there.
	ResultURL func(ctx context.Context, runID int64) (string, error)
	// TryAgainURL is posted what the Run was asked, as the form field text. Without one,
	// there is no button.
	TryAgainURL string
	// Tab is the Runs tab when unset.
	Tab web.Tab
	// About may be nothing.
	About func(ctx context.Context, run Run) (templ.Component, error)
	// Reasons are beside the reasons every Run can fail for, such as agent.NoResult. A %s
	// in one is what the failure said more, verbatim.
	Reasons map[agent.FailureReason]web.Message
}

type Description struct {
	Title string
	// Outputs are in the order told.
	Outputs []Output
}

// Output's Text counts it in the User's Language, linking Href unless that is "". A
// Stamp, unless Word is the zero Message, says what became of it. Items name each,
// linking each Href unless "", for the Run's "In this Run" panel.
type Output struct {
	Text  string
	Href  string
	Stamp web.StampKind
	Word  web.Message
	Items []OutputItem
}

type OutputItem struct{ Name, Href string }

type ToolLines struct {
	Asks func(input string) templ.Component
	// Answers says why the request was sent back when `refused`.
	Answers func(answer string, refused bool) ToolAnswer
}

type ToolAnswer struct {
	Stamp web.StampKind
	Word  web.Message
	Line  templ.Component
}

type Handlers struct {
	Engine *Engine
	Kinds  []KindPage
	Clock  clock.Clock
	Log    *slog.Logger
}

// page is nothing for a kind no feature tells of.
func (h Handlers) page(k Kind) KindPage {
	for _, p := range h.Kinds {
		if p.Kind == k {
			return p
		}
	}
	return KindPage{}
}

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

// describe titles a Run whose kind tells nothing by its kind's name, or by what it
// was asked.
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

// runsFilter's Query is matched in each Run's title and what it made; Kind is "" for
// every kind.
type runsFilter struct {
	Query string
	Kind  Kind
}

func filterOf(r *http.Request) runsFilter {
	return runsFilter{Query: strings.TrimSpace(r.URL.Query().Get("q")), Kind: Kind(r.URL.Query().Get("kind"))}
}

// listed is newest first.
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

type listedRun struct {
	Run
	About Description
}

func (h Handlers) List(w http.ResponseWriter, r *http.Request) {
	f := filterOf(r)
	shown, err := h.listed(r.Context(), f)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "list the Runs", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, runsPage(h.Clock.Now(), shown, h.Kinds, f))
}

// ShowList is the list alone, swapped in as the User types, with the choice of kinds
// searched the same.
func (h Handlers) ShowList(w http.ResponseWriter, r *http.Request) {
	f := filterOf(r)
	shown, err := h.listed(r.Context(), f)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "search the Runs", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, searchedList(h.Clock.Now(), shown, h.Kinds, f))
}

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

// Stream sends the stored Trace Events after the last the browser has (Last-Event-ID,
// else ?after=), then each as it happens until the Run ends, then an "end" event. Trace
// Events, and the model's thinking as it streams, are unnamed messages, the only ones
// htmx's hx-sse swaps in; a phaseEvent follows each, saying what the Run is doing.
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
	// show sends no id, so a reconnect goes on from the last Trace Event stored. It
	// clears the thinking shown once the model is no longer thinking.
	thinkingShown := false
	show := func(p Phase) bool {
		if p.Thinking != "" || thinkingShown {
			var b bytes.Buffer
			if err := liveThought(lastParagraph(p.Thinking)).Render(ctx, &b); err != nil {
				h.Log.ErrorContext(ctx, "render the model's thinking", "err", err)
				return false
			}
			writeSSE(w, "", "", b.String())
			thinkingShown = p.Thinking != ""
		}
		if p.Kind != "" {
			writeSSE(w, "", phaseEvent, phaseData(ctx, h.Clock.Now(), p))
		}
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
		case u, open := <-live:
			if !open { // the Run ended, or this fell behind: catch up from what is stored
				if !catchUp() {
					return
				}
				following = false
				continue
			}
			if u.Stored != nil && !send(*u.Stored) || !show(u.Phase) || flusher.Flush() != nil {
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

// writeSSE's event without a name is a message.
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

// Failure is "" for a Run that didn't fail.
func (k KindPage) Failure(ctx context.Context, run Run) string {
	for _, ev := range run.Trace {
		if ev.Kind == agent.RunFailed {
			return failureLine(ctx, ev.TraceEvent, k)
		}
	}
	return ""
}
