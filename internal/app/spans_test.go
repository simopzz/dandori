package app_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/telemetry"
)

// startWithSpans sends the app's spans to an in-memory exporter, in place of Grafana
// Cloud, under the resource production's spans have.
func startWithSpans(t *testing.T) (*apptest.Harness, *recordedSpans) {
	t.Helper()
	opt, spans := withSpans(t)
	return apptest.Start(t, opt), spans
}

func withSpans(t *testing.T) (apptest.Option, *recordedSpans) {
	t.Helper()
	spans := &recordedSpans{InMemoryExporter: tracetest.NewInMemoryExporter(), t: t}
	res, err := telemetry.Resource(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// The exporter first, so a request span is recorded before it counts as ended.
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans), sdktrace.WithSpanProcessor(spans), sdktrace.WithResource(res))
	t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })
	return apptest.WithConfig(func(c *app.Config) { c.TracerProvider = tp }), spans
}

// recordedSpans are the spans the app ended. A request's span ends only once its handler
// returns, which can be after the client has the response, so GetSpans first waits for
// every request span begun to end.
type recordedSpans struct {
	*tracetest.InMemoryExporter
	t            *testing.T
	mu           sync.Mutex
	openRequests int
	// ended is closed once no request span is open, and replaced as the next begins.
	ended chan struct{}
}

// GetSpans waits until no request span is still open.
func (r *recordedSpans) GetSpans() tracetest.SpanStubs {
	r.t.Helper()
	r.mu.Lock()
	ended := r.ended
	if r.openRequests == 0 {
		ended = nil
	}
	r.mu.Unlock()
	if ended != nil {
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			r.t.Fatal("a request span is still open after 5s")
		}
	}
	return r.InMemoryExporter.GetSpans()
}

func (r *recordedSpans) OnStart(_ context.Context, s sdktrace.ReadWriteSpan) {
	if s.SpanKind() != trace.SpanKindServer {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.openRequests == 0 {
		r.ended = make(chan struct{})
	}
	r.openRequests++
}

func (r *recordedSpans) OnEnd(s sdktrace.ReadOnlySpan) {
	if s.SpanKind() != trace.SpanKindServer {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.openRequests--; r.openRequests == 0 {
		close(r.ended)
	}
}

func (r *recordedSpans) ForceFlush(context.Context) error { return nil }

// A request is a span named for its route, with a span for each database query it runs
// under it.
func TestARequestIsASpanWithItsQueriesUnderIt(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	spans.Reset()

	h.Get(t, "/profile")

	request := onlySpan(t, spans.GetSpans(), "server", func(s tracetest.SpanStub) bool {
		return s.SpanKind == trace.SpanKindServer
	})
	if request.Name != "GET /profile" {
		t.Errorf("request span is named %q, want %q", request.Name, "GET /profile")
	}
	if !hasQueryUnder(spans.GetSpans(), request) {
		t.Errorf("no query span under the request's span; spans: %s", spanNames(spans.GetSpans()))
	}
}

// As Caddy forwards it, and as the connection has it.
func TestNoRequestSpanHoldsTheClientsAddress(t *testing.T) {
	h, spans := startWithSpans(t)
	responseHeader(t, h, "/sign-in", http.Header{"X-Forwarded-For": {"203.0.113.9"}, "User-Agent": {"a browser"}})

	request := requestSpan(t, spans)
	for _, a := range request.Attributes {
		if a.Key == "client.address" || strings.HasPrefix(string(a.Key), "network.peer.") || strings.Contains(a.Value.String(), "203.0.113.9") {
			t.Errorf("the request span's %s = %q tells the client's address", a.Key, a.Value.String())
		}
	}
	hasAttrs(t, "request span", request, map[attribute.Key]attribute.Value{"user_agent.original": attribute.StringValue("a browser")})
}

func TestTheLandingPagesSpanHoldsTheReferringHostAlone(t *testing.T) {
	h, spans := startWithSpans(t)
	for _, c := range []struct{ name, referrer, want string }{
		{"another site", "https://www.linkedin.com/in/ada?trk=secret", "www.linkedin.com"},
		{"none", "", "direct"},
		{"no address", "://", "direct"},
		{"the demo", strings.Replace(h.URL, "://", "://demo.", 1) + "/profile", "direct"},
	} {
		spans.Reset()
		responseHeader(t, h, "/", http.Header{"Referer": {c.referrer}})
		landing := onlySpan(t, spans.GetSpans(), "GET /{$}", func(s tracetest.SpanStub) bool { return s.Name == "GET /{$}" })
		hasAttrs(t, "from "+c.name+", the landing page's span", landing, map[attribute.Key]attribute.Value{"dandori.referring_host": attribute.StringValue(c.want)})
		for _, a := range landing.Attributes {
			if strings.Contains(a.Value.String(), "secret") || strings.Contains(a.Value.String(), "/in/ada") {
				t.Errorf("the landing page's span holds the referring address in %s = %q", a.Key, a.Value.String())
			}
		}
	}
}

func TestOnlyAVisitToTheLandingPageHoldsAReferringHost(t *testing.T) {
	h, spans := startWithSpans(t)
	from := http.Header{"Referer": {"https://www.linkedin.com/"}}
	refresh := from.Clone()
	refresh.Set("HX-Request", "true")
	holdsNone := func(what, path string, header http.Header) {
		t.Helper()
		spans.Reset()
		responseHeader(t, h, path, header)
		for _, s := range spans.GetSpans() {
			if v, ok := attr(s, "dandori.referring_host"); ok {
				t.Errorf("%s: %s holds the referring host %q", what, s.Name, v.AsString())
			}
		}
	}
	holdsNone("the sign-in page", "/sign-in", from)
	holdsNone("Today refreshed without a session", "/", refresh)
	holdsNone("a Language switch on the page itself", "/", http.Header{"Referer": {h.URL + "/"}})
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	holdsNone("a signed-in User's Today", "/", from)
}

// The container's health check asks every ten seconds, and every page loads the static
// assets, the service worker and the manifest: their requests are not spans.
func TestTheHealthCheckAndAssetsAreNotSpans(t *testing.T) {
	h, spans := startWithSpans(t)
	spans.Reset()

	for _, path := range []string{"/healthz", "/static/htmx.min.js", "/sw.js", "/manifest.webmanifest"} {
		if res := h.Get(t, path); res.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, res.StatusCode)
		}
		if got := spans.GetSpans(); len(got) > 0 {
			t.Errorf("GET %s made spans: %s", path, spanNames(got))
		}
		spans.Reset()
	}
}

// A signed-in request's span says who the User was, by their id, the Language the page
// spoke, what the browser asked for, whether htmx sent it, boosted, and which build
// served it: never their email. Its response gives its trace id.
func TestARequestSpanSaysWhoAndInWhatLanguage(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.ChooseLanguage(t, h.SignIn(t, "ada@example.com"), "Italiano")
	var userID string
	h.Scan(t, &userID, "SELECT user_id::text FROM profile")
	spans.Reset()

	answered := responseHeader(t, h, "/profile", http.Header{
		"Accept-Language": {"it-IT,it;q=0.9,en;q=0.8"}, "Hx-Request": {"true"}, "Hx-Boosted": {"true"},
	})

	request := requestSpan(t, spans)
	want := map[attribute.Key]attribute.Value{
		"dandori.user.id":                     attribute.StringValue(userID),
		"dandori.signed_in":                   attribute.BoolValue(true),
		"dandori.language":                    attribute.StringValue("it"),
		"http.request.header.accept-language": attribute.StringSliceValue([]string{"it-IT,it;q=0.9,en;q=0.8"}),
		"dandori.htmx":                        attribute.BoolValue(true),
		"dandori.htmx.boosted":                attribute.BoolValue(true),
	}
	hasAttrs(t, "request span", request, want)
	for _, s := range spans.GetSpans() {
		for _, a := range s.Attributes {
			if strings.Contains(a.Value.String(), "ada@example.com") {
				t.Errorf("%s span's %s holds the User's email", s.Name, a.Key)
			}
		}
	}
	// A test binary isn't stamped with a commit at build, as the image is.
	if v, _ := request.Resource.Set().Value("service.version"); v.AsString() != "dev" {
		t.Errorf("service.version = %q, want dev", v.AsString())
	}
	if got := answered.Get("X-Trace-Id"); got != request.SpanContext.TraceID().String() {
		t.Errorf("X-Trace-Id = %q, want the request span's trace id %s", got, request.SpanContext.TraceID())
	}
}

// A request from no one signed in says so, with no User, in the Language the pages were
// switched to, and not through htmx; one with no Accept-Language records none.
func TestASignedOutRequestSpanHasNoUser(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Get(t, "/sign-in?lang=it")
	spans.Reset()

	h.Get(t, "/sign-in")

	request := requestSpan(t, spans)
	for _, key := range []attribute.Key{"dandori.user.id", "http.request.header.accept-language"} {
		if v, ok := attr(request, key); ok {
			t.Errorf("%s = %q, want none", key, v.String())
		}
	}
	want := map[attribute.Key]attribute.Value{
		"dandori.signed_in":    attribute.BoolValue(false),
		"dandori.language":     attribute.StringValue("it"),
		"dandori.htmx":         attribute.BoolValue(false),
		"dandori.htmx.boosted": attribute.BoolValue(false),
	}
	hasAttrs(t, "request span", request, want)
}

// A request the app refuses says why on its span, naming the fields a form refused, and
// is no error: the User is told why, and nothing went wrong.
func TestARefusalSaysWhyAndIsNoError(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignIn(t, "ada@example.com")
	used := h.Auth.LastLink(t, "ada@example.com")
	refused := func(what string, res apptest.Response, want string) {
		t.Helper()
		request := requestSpan(t, spans)
		spans.Reset()
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s answered %d, want 422", what, res.StatusCode)
		}
		if got, _ := attr(request, "dandori.refusal"); got.AsString() != want {
			t.Errorf("%s: dandori.refusal = %q, want %q", what, got.AsString(), want)
		}
		if request.Status.Code != codes.Unset {
			t.Errorf("%s: span status %s, want unset", what, request.Status.Code)
		}
	}
	spans.Reset()

	page := h.Get(t, "/language")
	spans.Reset()
	form := apptest.Form(t, page.Body, "language")
	form.Values.Set("language", "fr")
	refused("choosing fr", h.HTMXPostForm(t, form.Action, form.Values), "no Language chosen")

	h.ChooseLanguage(t, h.Get(t, "/language"), "English")
	spans.Reset()
	refused("adding a nameless Ingredient", h.HTMXPostForm(t, "/ingredients", url.Values{
		"name": {""}, "unit": {"g"}, "kcal": {"70"}, "protein": {"6"}, "carbs": {"0.5"}, "fat": {"5"}, "usual": {"fridge"},
	}), "Ingredient refused: name")

	link, ok := strings.CutPrefix(used, h.URL)
	if !ok {
		t.Fatalf("the emailed link %s does not lead to the app at %s", used, h.URL)
	}
	confirm := apptest.Form(t, h.Get(t, link).Body, "confirm")
	spans.Reset()
	refused("a used sign-in link", h.HTMXPostForm(t, confirm.Action, confirm.Values), "sign-in link expired or used")
}

// A Recipe refused names the fields of its Ingredient rows it refused; one whose new
// Ingredient is only asked to be confirmed says so, with no field refused.
func TestARefusedRecipeSaysWhy(t *testing.T) {
	opt, spans := withSpans(t)
	s := apptest.NewScenario(t, opt)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.AddsIngredient(rice)
	noQuantity := riceBowl()
	noQuantity.Ingredients[0].Quantity = "0"
	newTofu := riceBowl()
	newTofu.Ingredients = append(newTofu.Ingredients, apptest.RecipeIngredientFormValues{IngredientFormValues: apptest.IngredientFormValues{Name: "tofu"}, Quantity: "300"})

	for _, c := range []struct {
		name   string
		recipe apptest.RecipeFormValues
		want   string
	}{
		{"a quantity of 0", noQuantity, "Recipe refused: ingredient quantity"},
		{"a new Ingredient", newTofu, "Recipe's new Ingredient to confirm"},
	} {
		s.Open("/recipes/new")
		spans.Reset()
		s.PostsRecipeForm(c.recipe)
		s.IsRefused()
		if got, _ := attr(requestSpan(t, spans), "dandori.refusal"); got.AsString() != c.want {
			t.Errorf("%s: dandori.refusal = %q, want %q", c.name, got.AsString(), c.want)
		}
	}
}

// A request that fails on the server is an error, and its page gives the trace id to
// quote in a report.
func TestAServerErrorIsAnErrorAndShowsItsTraceID(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	h.Exec(t, "REVOKE SELECT ON profile FROM authenticated")
	spans.Reset()

	res := h.Get(t, "/profile")

	request := requestSpan(t, spans)
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("GET /profile = %d, want 500", res.StatusCode)
	}
	if request.Status.Code != codes.Error {
		t.Errorf("span status %s, want error", request.Status.Code)
	}
	if id := request.SpanContext.TraceID().String(); !strings.Contains(res.Body, id) {
		t.Errorf("the error page %q doesn't show the trace id %s", res.Body, id)
	}
}

// A line the app logs in a signed-in request says whose it was, by their id.
func TestALogLineInARequestSaysWho(t *testing.T) {
	h, _ := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	var userID string
	h.Scan(t, &userID, "SELECT user_id::text FROM profile")
	h.Exec(t, "REVOKE SELECT ON profile FROM authenticated")

	h.Get(t, "/profile")

	var line string
	for l := range strings.Lines(h.Logged()) {
		if strings.Contains(l, "load the User's Language") {
			line = l
		}
	}
	if !strings.Contains(line, "dandori.user.id="+userID) {
		t.Errorf("the error logged = %q, want it with dandori.user.id=%s", line, userID)
	}
}

// A scheduler beat is a span, with the queries that bring each User's kitchen up to now
// under it.
func TestABeatIsASpanWithItsQueriesUnderIt(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	spans.Reset()

	h.Clock.Set(h.Clock.Now().Add(5 * time.Minute))

	beat := onlySpan(t, spans.GetSpans(), "kitchen beat", func(s tracetest.SpanStub) bool {
		return s.Name == "kitchen beat"
	})
	if !hasQueryUnder(spans.GetSpans(), beat) {
		t.Errorf("no query span under the beat's span; spans: %s", spanNames(spans.GetSpans()))
	}
}

// A signed-in request whose session has expired renews it with Supabase Auth: a client
// span under the request's.
func TestRenewingASessionIsASpanUnderTheRequest(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	h.Clock.Set(h.Clock.Now().Add(2 * time.Hour))
	spans.Reset()

	h.Get(t, "/profile")

	request := onlySpan(t, spans.GetSpans(), "server", func(s tracetest.SpanStub) bool {
		return s.SpanKind == trace.SpanKindServer
	})
	renew := onlySpan(t, spans.GetSpans(), "supabase renew session", func(s tracetest.SpanStub) bool {
		return s.Name == "supabase renew session"
	})
	if renew.SpanKind != trace.SpanKindClient || renew.Parent.SpanID() != request.SpanContext.SpanID() {
		t.Errorf("supabase renew session is a %s span under %s, want a client span under the request's", renew.SpanKind, renew.Parent.SpanID())
	}
}

// A fresh server fetches the JWKS from Supabase Auth to check the first access token it
// sees: a client span under that request's.
func TestFetchingTheJWKSIsASpanUnderTheFirstCheckedRequest(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")

	h.SignUp(t, "ada@example.com")

	fetch := onlySpan(t, spans.GetSpans(), "supabase fetch JWKS", func(s tracetest.SpanStub) bool {
		return s.Name == "supabase fetch JWKS"
	})
	parent := onlySpan(t, spans.GetSpans(), "parent", func(s tracetest.SpanStub) bool {
		return s.SpanContext.SpanID() == fetch.Parent.SpanID()
	})
	if fetch.SpanKind != trace.SpanKindClient || parent.SpanKind != trace.SpanKindServer {
		t.Errorf("supabase fetch JWKS is a %s span under %q, want a client span under a request's", fetch.SpanKind, parent.Name)
	}
}

// No span of a call to Supabase Auth holds a secret: the access or refresh tokens, the
// API key, or the User's email.
func TestSupabaseSpansHoldNoSecret(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	secrets := []string{"ada@example.com", "sb_publishable_test"}
	keepTokens := func() {
		for _, c := range h.Client.Jar.Cookies(mustParse(t, h.URL)) {
			if c.Name == "dandori_access" || c.Name == "dandori_refresh" {
				secrets = append(secrets, c.Value)
			}
		}
	}
	keepTokens()
	h.Clock.Set(h.Clock.Now().Add(2 * time.Hour))
	profile := h.Get(t, "/profile") // renews the session
	keepTokens()
	form := apptest.Form(t, profile.Body, "sign-out")
	h.PostForm(t, form.Action, form.Values)

	var called []string
	for _, s := range spans.GetSpans() {
		if !strings.HasPrefix(s.Name, "supabase ") {
			continue
		}
		called = append(called, s.Name)
		recorded := s.Name + " " + s.Status.Description
		for _, a := range s.Attributes {
			recorded += " " + a.Value.String()
		}
		for _, e := range s.Events {
			for _, a := range e.Attributes {
				recorded += " " + a.Value.String()
			}
		}
		for _, secret := range secrets {
			if secret != "" && strings.Contains(recorded, secret) {
				t.Errorf("%s span holds the secret %q: %s", s.Name, secret, recorded)
			}
		}
	}
	want := []string{"supabase send magic link", "supabase verify link", "supabase fetch JWKS", "supabase renew session", "supabase sign out"}
	for _, name := range want {
		if !slices.Contains(called, name) {
			t.Errorf("no %s span to check; supabase spans: %v", name, called)
		}
	}
}

// Supabase Auth is not told the spans' ids: no call to it sends a traceparent header,
// even with a propagator set for the whole process.
func TestSupabaseIsSentNoTraceparent(t *testing.T) {
	was := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(was) })
	h, _ := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	h.Clock.Set(h.Clock.Now().Add(2 * time.Hour))
	h.Get(t, "/profile")

	if got := h.Auth.Traceparents(); len(got) > 0 {
		t.Errorf("the fake Supabase Auth was sent traceparent headers: %v", got)
	}
}

// onlySpan fails the test for none or several.
func onlySpan(t *testing.T, spans tracetest.SpanStubs, what string, match func(tracetest.SpanStub) bool) tracetest.SpanStub {
	t.Helper()
	var found []tracetest.SpanStub
	for _, s := range spans {
		if match(s) {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		t.Fatalf("found %d %s spans, want 1; spans: %s", len(found), what, spanNames(spans))
	}
	return found[0]
}

// hasQueryUnder leaves out calls to Supabase Auth.
func hasQueryUnder(spans tracetest.SpanStubs, parent tracetest.SpanStub) bool {
	for _, s := range spans {
		if s.Parent.SpanID() == parent.SpanContext.SpanID() && s.SpanKind == trace.SpanKindClient && !strings.HasPrefix(s.Name, "supabase ") {
			return true
		}
	}
	return false
}

func spanNames(spans tracetest.SpanStubs) string {
	var n []string
	for _, s := range spans {
		n = append(n, s.Name)
	}
	return strings.Join(n, ", ")
}

func responseHeader(t *testing.T, h *apptest.Harness, path string, header http.Header) http.Header {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, h.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	res, err := h.Client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	res.Body.Close()
	return res.Header
}

func requestSpan(t *testing.T, spans *recordedSpans) tracetest.SpanStub {
	t.Helper()
	return onlySpan(t, spans.GetSpans(), "server", func(s tracetest.SpanStub) bool {
		return s.SpanKind == trace.SpanKindServer
	})
}

func attr(s tracetest.SpanStub, key attribute.Key) (attribute.Value, bool) {
	for _, a := range s.Attributes {
		if a.Key == key {
			return a.Value, true
		}
	}
	return attribute.Value{}, false
}

// parseWithSpans is a User who knows rice and has pasted pastedLasagne, for a parse Run
// the model answers with `steps`.
func parseWithSpans(t *testing.T, steps ...fakellm.Step) (*apptest.Scenario, *recordedSpans) {
	t.Helper()
	opt, spans := withSpans(t)
	s := apptest.NewScenario(t, opt)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.AddsIngredient(rice)
	s.Model.Script(steps...)
	spans.Reset()
	s.StartsPastingRecipe(pastedLasagne)
	return s, spans
}

// runAndCallSpans' `calls` are in order.
func runAndCallSpans(t *testing.T, spans *recordedSpans) (run tracetest.SpanStub, calls tracetest.SpanStubs) {
	t.Helper()
	all := spans.GetSpans()
	run = onlySpan(t, all, "run parse", func(s tracetest.SpanStub) bool { return s.Name == "run parse" })
	for _, s := range all {
		if strings.HasPrefix(s.Name, "chat ") {
			if s.Parent.SpanID() != run.SpanContext.SpanID() {
				t.Errorf("%s span is not under the Run's", s.Name)
			}
			calls = append(calls, s)
		}
	}
	return run, calls
}

// Each call a Run makes to the model is a client span under the Run's span, itself under
// the request that started it: the model, the tokens and why the model stopped, never
// what it was asked or said. A call that failed is an error span, and so is retried.
func TestEachCallToTheModelIsASpanUnderItsRun(t *testing.T) {
	s, spans := parseWithSpans(t,
		fakellm.Overloaded(),
		fakellm.CallTool("submit_recipe", submittedLasagne()),
		fakellm.Respond(agent.Response{
			StopReason: agent.StopEndTurn,
			Content:    []agent.Block{{Type: agent.BlockText, Text: "Parsed the lasagne."}},
			Usage:      agent.Usage{Input: 1200, Output: 300, Thinking: 250, CacheRead: 4000, CacheWrite: 900},
		}))
	runID, err := strconv.ParseInt(strings.TrimPrefix(s.Page().Path, "/runs/"), 10, 64)
	if err != nil {
		t.Fatalf("the paste landed on %s, not a Run's page", s.Page().Path)
	}
	var userID string
	s.Scan(t, &userID, "SELECT user_id::text FROM profile")
	s.Settle()

	run, calls := runAndCallSpans(t, spans)
	onlySpan(t, spans.GetSpans(), "POST /recipes/paste over the Run's", func(st tracetest.SpanStub) bool {
		return st.Name == "POST /recipes/paste" && st.SpanContext.SpanID() == run.Parent.SpanID()
	})
	hasAttrs(t, "run span", run, map[attribute.Key]attribute.Value{
		"dandori.run.id":     attribute.Int64Value(runID),
		"dandori.run.kind":   attribute.StringValue("parse"),
		"dandori.run.status": attribute.StringValue("succeeded"),
		"dandori.user.id":    attribute.StringValue(userID),
	})
	if run.Status.Code != codes.Unset {
		t.Errorf("a succeeded Run's span status is %s, want unset", run.Status.Code)
	}

	if len(calls) != 3 {
		t.Fatalf("%d spans of calls to the model, want 3: %s", len(calls), spanNames(spans.GetSpans()))
	}
	for _, c := range calls {
		if c.Name != "chat claude-opus-5-5" || c.SpanKind != trace.SpanKindClient {
			t.Errorf("a call to the model is a %s span named %q, want a client span named chat claude-opus-5-5", c.SpanKind, c.Name)
		}
		hasAttrs(t, "call span", c, map[attribute.Key]attribute.Value{
			"gen_ai.operation.name": attribute.StringValue("chat"),
			"gen_ai.request.model":  attribute.StringValue("claude-opus-5-5"),
			"dandori.run.id":        attribute.Int64Value(runID),
			"dandori.run.kind":      attribute.StringValue("parse"),
		})
	}
	if failed := calls[0]; failed.Status.Code != codes.Error || !strings.Contains(failed.Status.Description, "overloaded") {
		t.Errorf("the overloaded call's span status = %s %q, want an error saying overloaded", failed.Status.Code, failed.Status.Description)
	}
	hasAttrs(t, "the tool call's span", calls[1], map[attribute.Key]attribute.Value{
		"gen_ai.response.finish_reasons": attribute.StringSliceValue([]string{"tool_use"}),
	})
	hasAttrs(t, "the last call's span", calls[2], map[attribute.Key]attribute.Value{
		"gen_ai.response.finish_reasons":           attribute.StringSliceValue([]string{"end_turn"}),
		"gen_ai.usage.input_tokens":                attribute.Int64Value(6100), // the uncached 1200, with the cache's
		"gen_ai.usage.cache_read.input_tokens":     attribute.Int64Value(4000),
		"gen_ai.usage.cache_creation.input_tokens": attribute.Int64Value(900),
		"gen_ai.usage.output_tokens":               attribute.Int64Value(300),
		"gen_ai.usage.reasoning.output_tokens":     attribute.Int64Value(250),
	})
	if calls[2].Status.Code != codes.Unset {
		t.Errorf("the last call's span status is %s, want unset", calls[2].Status.Code)
	}

	for _, sp := range append(calls, run) {
		for _, a := range sp.Attributes {
			for _, said := range []string{"Lasagne for 4", "Parsed the lasagne.", "Brown the mince."} {
				if strings.Contains(a.Value.String(), said) {
					t.Errorf("%s span's %s holds what the model was asked or said: %q", sp.Name, a.Key, said)
				}
			}
		}
	}
}

// A failed Run's span is an error, saying why; a cancelled one's is not, nor is the span
// of the call it cut off.
func TestAFailedRunIsAnErrorSpanAndACancelledOneIsNot(t *testing.T) {
	s, spans := parseWithSpans(t, fakellm.Respond(agent.Response{StopReason: agent.StopRefusal, Refusal: "bio"}))
	s.Settle()
	run, _ := runAndCallSpans(t, spans)
	if run.Status.Code != codes.Error || run.Status.Description != "model_refused" {
		t.Errorf("a failed Run's span status = %s %q, want an error saying model_refused", run.Status.Code, run.Status.Description)
	}

	asked := make(chan struct{})
	s.Model.Script(asksAgain(asked, fakellm.Hang()))
	spans.Reset()
	s.StartsPastingRecipe(pastedLasagne)
	<-asked
	s.Open(s.Page().Path)
	s.CancelsRun(apptest.Form(t, s.Page().Body, "cancel-run"))
	s.Settle()
	run, calls := runAndCallSpans(t, spans)
	hasAttrs(t, "a cancelled Run's span", run, map[attribute.Key]attribute.Value{"dandori.run.status": attribute.StringValue("cancelled")})
	if run.Status.Code != codes.Unset {
		t.Errorf("a cancelled Run's span status is %s, want unset", run.Status.Code)
	}
	if len(calls) != 1 || calls[0].Status.Code != codes.Unset {
		t.Errorf("the cut-off call's span = %v, want one, with no error", calls)
	}
}

// A Run cut off by Dandori stopping is an error span, interrupted; its call is not.
func TestARunInterruptedByAStopIsAnErrorSpanButNotItsCall(t *testing.T) {
	asked := make(chan struct{})
	s, spans := parseWithSpans(t, asksAgain(asked, fakellm.Hang()))
	<-asked

	s.Restarts()

	run, calls := runAndCallSpans(t, spans)
	if run.Status.Code != codes.Error || run.Status.Description != "interrupted" {
		t.Errorf("an interrupted Run's span status = %s %q, want an error saying interrupted", run.Status.Code, run.Status.Description)
	}
	if len(calls) != 1 || calls[0].Status.Code != codes.Unset {
		t.Errorf("the cut-off call's span = %v, want one, with no error", calls)
	}
}

func hasAttrs(t *testing.T, what string, s tracetest.SpanStub, want map[attribute.Key]attribute.Value) {
	t.Helper()
	for key, value := range want {
		if got, ok := attr(s, key); !ok || got != value {
			t.Errorf("%s's %s = %q, want %q", what, key, got.String(), value.String())
		}
	}
}

// A signed-in request's transaction is set up, as the User, in one statement before its
// first query: one round trip to Supabase per transaction.
func TestActingAsTheUserTakesOneStatement(t *testing.T) {
	h, spans := startWithSpans(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	spans.Reset()

	h.Get(t, "/profile")

	request := requestSpan(t, spans)
	var begun, setUp int
	for _, s := range spans.GetSpans() {
		if s.Parent.SpanID() != request.SpanContext.SpanID() {
			continue
		}
		text, _ := attr(s, "db.query.text")
		switch q := strings.ToLower(text.AsString()); {
		case q == "begin":
			begun++
		case strings.Contains(q, "set local role") || strings.Contains(q, "set_config("):
			setUp++
		}
	}
	if begun == 0 || setUp != begun {
		t.Errorf("%d setup statements over %d transactions, want one each; spans: %s", setUp, begun, spanNames(spans.GetSpans()))
	}
}
