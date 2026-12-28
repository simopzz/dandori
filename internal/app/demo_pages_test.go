package app_test

import (
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
)

const firstItalianKitchenUserID = "00000000-0000-4000-9000-000000000002"

// runOf is the page of the kitchen's latest Run of `kind`, which the story left.
func runOf(t *testing.T, h *apptest.Harness, userID, kind string) string {
	t.Helper()
	var id int64
	h.Scan(t, &id, `SELECT max(id) FROM run WHERE user_id = $1 AND kind = $2 AND status = 'succeeded'`, userID, kind)
	return fmt.Sprintf("/runs/%d", id)
}

func TestTheDemoSaysAScriptStandsInForTheModel(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemo(2))
	for _, c := range []struct {
		language, userID                                    string
		standsIn, checks, model, took, tokens, longest, ran string
		thought, noteUnread, briefUnread                    string
	}{
		{
			"en", firstEnglishKitchenUserID,
			"In this demo a script stands in for the AI model.", "The checks on the plan are the real ones.",
			"Model Demo script", "Took", "Tokens", "Most output", "Tool calls", "Thought for",
			"The demo's script doesn't read notes. In the real app, the AI model does.",
			"The demo's script doesn't read these wishes. In the real app, the AI model does.",
		},
		{
			"it", firstItalianKitchenUserID,
			"In questa demo uno script fa le veci del modello di IA.", "I controlli sul piano sono quelli veri.",
			"Modello Script della demo", "Durata", "Token", "Massimo in uscita", "Chiamate agli strumenti", "Ha ragionato per",
			"Lo script della demo non legge le note. Nell'app vera, il modello di IA sì.",
			"Lo script della demo non legge questi desideri. Nell'app vera, il modello di IA sì.",
		},
	} {
		browser := another(t, h)
		tryTheDemo(t, h, browser, c.language)
		sees := func(path string, wanted []string, unwanted ...string) {
			t.Helper()
			text := apptest.Text(get(t, h, browser, path).Body)
			for _, want := range wanted {
				if !strings.Contains(text, want) {
					t.Errorf("%s in %s doesn't show %q:\n%s", path, c.language, want, text)
				}
			}
			for _, not := range unwanted {
				if strings.Contains(text, not) {
					t.Errorf("%s in %s shows %q", path, c.language, not)
				}
			}
		}
		sees(runOf(t, h, c.userID, "planning"), []string{c.standsIn + " " + c.checks, c.model, c.ran}, c.took, c.tokens, c.longest, c.thought)
		sees(runOf(t, h, c.userID, "parse"), []string{c.standsIn, c.model}, c.checks, c.took, c.tokens)
		sees("/recipes/paste", []string{c.standsIn}, c.checks)
		sees("/profile", []string{c.briefUnread}, "@demo.invalid")

		var cycleID int64
		h.Scan(t, &cycleID, `SELECT cr.cycle_id FROM plan_proposal p JOIN cycle_run cr ON cr.run_id = p.run_id WHERE p.user_id = $1 AND p.status = 'pending'`, c.userID)
		sees(fmt.Sprintf("/plan/cycles/%d", cycleID), []string{c.standsIn + " " + c.checks, c.noteUnread})
	}
}

func TestOutsideTheDemoNoPageSpeaksOfAScript(t *testing.T) {
	s := ruleBasedKitchen(t, "English")
	s.Open("/profile")
	s.DoesNotSee("script")
	s.Sees("Signed in as ada@example.com")
	s.PastesRecipe("Nonna's ragù\nSlow-cooked for hours.")
	s.DoesNotSee("script")
	s.Sees("Took")
	s.Sees("Tokens")
	if noindex := s.Page().Header.Get("X-Robots-Tag"); noindex != "" {
		t.Errorf("a page outside the demo sends X-Robots-Tag %q", noindex)
	}
	if strings.Contains(s.Page().Body, "og:title") {
		t.Error("a page outside the demo carries the demo's preview tags")
	}
}

func TestTheDemoReadsItsOwnExampleIntoARecipeDraft(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	for _, c := range []struct{ language, userID, name, why, check, add string }{
		{"en", firstEnglishKitchenUserID, "Shakshuka", "The demo reads only this example, so you can't edit it. In the real app you can paste any recipe.", "Check the Recipe", "red pepper"},
		{"it", firstItalianKitchenUserID, "Uova al pomodoro", "La demo legge solo questo esempio, quindi non si può modificare. Nell'app vera puoi incollare qualsiasi ricetta.", "Controlla la Ricetta", "peperone rosso"},
	} {
		s.Client = another(t, s.Harness)
		tryTheDemo(t, s.Harness, s.Client, c.language)
		for _, path := range []string{"/recipes/paste", "/recipes/paste/sheet"} {
			page := s.Get(t, path).Body
			if got := apptest.Form(t, page, "paste-form").Get("text"); !strings.HasPrefix(got, c.name+"\n") {
				t.Errorf("%s in %s is filled with %q, want the example %s", path, c.language, got, c.name)
			}
			if !regexp.MustCompile(`<textarea[^>]* readonly`).MatchString(page) {
				t.Errorf("%s in %s can be edited", path, c.language)
			}
			if !strings.Contains(apptest.Text(page), c.why) && path == "/recipes/paste" {
				t.Errorf("%s in %s doesn't say why it can't be edited", path, c.language)
			}
		}

		// A read-only box binds no one who posts by hand: the example is read all
		// the same.
		s.PastesRecipe("Something else\n\n1 kg of it")
		s.Follows(c.check)
		draft := apptest.Form(t, s.Page().Body, "recipe-form")
		if got := draft.Get("name"); got != c.name {
			t.Errorf("the Recipe Draft in %s is %q, want %q", c.language, got, c.name)
		}
		if !strings.Contains(s.Page().Body, `value="`+c.add+`"`) {
			t.Errorf("the Recipe Draft in %s has no %s, its new Ingredient", c.language, c.add)
		}
		s.Submits("recipe-form")
		if s.Page().StatusCode != http.StatusOK || !strings.HasPrefix(s.Page().Path, "/recipes/") {
			t.Fatalf("adding the Recipe Draft in %s landed on %s with %d:\n%s", c.language, s.Page().Path, s.Page().StatusCode, apptest.Text(s.Page().Body))
		}
		s.Open("/recipes")
		s.Sees(c.name)
	}
}

func TestADemoKitchenReadsOnePasteAtATime(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	tryTheDemo(t, s.Harness, nil, "en")
	s.Demo.Model.QueueModel(firstEnglishKitchenUserID, unansweringLLM{stopped: make(chan struct{})}, 1)
	s.StartsPastingRecipe("")
	going := apptest.Form(t, s.Page().Body, "cancel-run")

	s.StartsPastingRecipe("")
	if s.Page().StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("a second paste while one was going answered %d, want 422", s.Page().StatusCode)
	}
	s.Sees("A recipe is already being read. Wait for it to finish.")
	var parses int
	s.Scan(t, &parses, `SELECT count(*) FROM run WHERE user_id = $1 AND kind = 'parse' AND status = 'going'`, firstEnglishKitchenUserID)
	if parses != 1 {
		t.Errorf("%d parse Runs are going, want the first alone", parses)
	}

	s.CancelsRun(going)
	s.StartsPastingRecipe("")
	if !strings.HasPrefix(s.Page().Path, "/runs/") {
		t.Errorf("a paste once the first had ended landed on %s, want its Run", s.Page().Path)
	}
}

func TestADemoPasteThatFailedOffersNoTryAgain(t *testing.T) {
	s := apptest.NewScenario(t, apptest.WithDemo(2))
	tryTheDemo(t, s.Harness, nil, "en")
	s.Demo.Model.Queue(firstEnglishKitchenUserID, fakellm.Fail(errors.New("the model is unreachable")))
	s.PastesRecipe("")
	s.Sees("Failed")
	s.Sees("Start again")
	if strings.Contains(s.Page().Body, `id="try-again"`) {
		t.Error("the failed paste offers to try its text again, which the demo wouldn't read")
	}
}

func TestEveryDemoPageIsUnindexedAndPreviewsTheSameCard(t *testing.T) {
	h := apptest.Start(t, apptest.WithDemoStarting(2), apptest.WithConfig(func(c *app.Config) { c.FaroURL = "https://faro.invalid/collect" }))
	metas := regexp.MustCompile(`<meta (?:property="og:|name="twitter:)[^>]*>`)
	var card string
	check := func(what string, got apptest.Response) {
		t.Helper()
		if got.Header.Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s sends X-Robots-Tag %q, want noindex", what, got.Header.Get("X-Robots-Tag"))
		}
		if strings.Contains(got.Body, "faro") {
			t.Errorf("%s loads Faro", what)
		}
		tags := strings.Join(metas.FindAllString(got.Body, -1), "\n")
		if card == "" {
			card = tags
		}
		if tags != card {
			t.Errorf("%s previews as\n%s\nwant\n%s", what, tags, card)
		}
	}
	check("the starting page", h.Get(t, "/"))
	for _, want := range []string{
		`<meta property="og:title" content="Try Dandori">`,
		`<meta property="og:description" content="A private kitchen to try, with no sign-up. In this demo a script stands in for the AI model.">`,
		`<meta property="og:image" content="https://dandori.simopzz.com/static/social-preview.png">`,
		`<meta name="twitter:card" content="summary_large_image">`,
	} {
		if !strings.Contains(card, want) {
			t.Errorf("the preview tags lack %s:\n%s", want, card)
		}
	}

	h.PlayDemo(t)
	check("the entry", h.Get(t, "/"))
	check("Today in Italian", tryTheDemo(t, h, another(t, h), "it"))
	tryTheDemo(t, h, nil, "en")
	check("the Profile", h.Get(t, "/profile"))
	check("a page not found", h.Get(t, "/recipes/999999"))
	site, err := url.Parse(h.URL)
	if err != nil {
		t.Fatal(err)
	}
	cleared := another(t, h)
	cleared.Jar.SetCookies(site, []*http.Cookie{{Name: "demo", Value: "it-forgotten"}})
	check("the kitchen cleared page", get(t, h, cleared, "/plan"))
	check("the Language switch", apptest.Response{Header: get(t, h, staying(t, h), "/?lang=it").Header, Body: card})
	for _, path := range []string{"/static/app.css", "/healthz", "/sign-in"} {
		if got := h.Get(t, path); got.Header.Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s sends no noindex", path)
		}
	}
}

func TestThePreviewCardsPictureIsServed(t *testing.T) {
	h := apptest.Start(t)
	picture := h.Get(t, "/static/social-preview.png")
	size, err := png.DecodeConfig(strings.NewReader(picture.Body))
	if err != nil {
		t.Fatalf("the card's picture, answered %d: %v", picture.StatusCode, err)
	}
	if size.Width != 1280 || size.Height != 640 || len(picture.Body) >= 1_000_000 {
		t.Errorf("the card's picture is %d×%d in %d bytes, want 1280×640 under 1 MB", size.Width, size.Height, len(picture.Body))
	}
}
