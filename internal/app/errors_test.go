package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/apptest"
)

// An address that leads nowhere answers 404 with a page in the shell, not the mux's bare
// text: signed out, it leads to sign in, with no tabs to lead anywhere else.
func TestANotFoundPageSignedOutLeadsToSignIn(t *testing.T) {
	h := apptest.Start(t)

	page := h.Get(t, "/nowhere")

	if page.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /nowhere answered %d, want 404", page.StatusCode)
	}
	text := apptest.Text(page.Body)
	for _, want := range []string{"Nothing here", "404", "Not found", "Sign in"} {
		if !strings.Contains(text, want) {
			t.Errorf("the 404 page doesn't say %q:\n%s", want, text)
		}
	}
	if strings.Contains(page.Body, `class="tab`) {
		t.Errorf("the 404 page signed out shows the tabs:\n%s", page.Body)
	}
}

// Signed in, the same page keeps the tabs, none of them current, and leads to Today.
func TestANotFoundPageSignedInKeepsTheTabs(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")

	page := h.Get(t, "/recipes/99999")

	if page.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /recipes/99999 answered %d, want 404", page.StatusCode)
	}
	if !strings.Contains(apptest.Text(page.Body), "Go to Today") {
		t.Errorf("the 404 page doesn't lead to Today:\n%s", apptest.Text(page.Body))
	}
	if !strings.Contains(page.Body, `href="/plan"`) {
		t.Errorf("the 404 page signed in doesn't show the tabs:\n%s", page.Body)
	}
	if strings.Contains(page.Body, `aria-current="page"`) {
		t.Errorf("the 404 page marks a tab as current:\n%s", page.Body)
	}
}

// Signed in on a session whose access token has expired, a 404 still keeps the tabs, both
// on a route for the signed-in and at an address no route takes: the session is renewed
// as any page renews it.
func TestANotFoundPageKeepsTheTabsOnAnExpiredSession(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/recipes/99999", "/nowhere"} {
		t.Run(path, func(t *testing.T) {
			h := apptest.Start(t)
			h.Invite("ada@example.com")
			h.SignUp(t, "ada@example.com")
			h.Clock.Set(h.Clock.Now().Add(2 * time.Hour))

			page := h.Get(t, path)

			if page.StatusCode != http.StatusNotFound {
				t.Fatalf("GET %s answered %d, want 404", path, page.StatusCode)
			}
			if !strings.Contains(page.Body, `href="/plan"`) || !strings.Contains(apptest.Text(page.Body), "Go to Today") {
				t.Errorf("the 404 page on an expired session isn't a signed-in one:\n%s", apptest.Text(page.Body))
			}
		})
	}
}

// A 404 speaks the signed-in User's Language, not the one this browser was switched to.
func TestANotFoundPageSpeaksTheUsersLanguage(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/recipes/99999", "/nowhere"} {
		t.Run(path, func(t *testing.T) {
			h := apptest.Start(t)
			h.Invite("ada@example.com")
			h.ChooseLanguage(t, h.SignIn(t, "ada@example.com"), "Italiano")
			// A new browser, signed in, that was never switched to Italian.
			h.Client.Jar.SetCookies(mustParse(t, h.URL), []*http.Cookie{{Name: "dandori_language", Value: "en", Path: "/"}})

			page := h.Get(t, path)

			if text := apptest.Text(page.Body); !strings.Contains(text, "Qui non c'è niente") {
				t.Errorf("the 404 page isn't in Italian:\n%s", text)
			}
		})
	}
}

// Signed in before choosing a Language, a 404 shows no tabs, each of which would lead to
// choosing it, but leads on as for the signed-in.
func TestANotFoundPageBeforeChoosingALanguageShowsNoTabs(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignIn(t, "ada@example.com")

	page := h.Get(t, "/nowhere")

	if strings.Contains(page.Body, `class="tab`) {
		t.Errorf("the 404 page before choosing a Language shows the tabs:\n%s", page.Body)
	}
	if !strings.Contains(apptest.Text(page.Body), "Go to Today") {
		t.Errorf("the 404 page before choosing a Language doesn't lead on as signed in:\n%s", apptest.Text(page.Body))
	}
}

// A request the app refuses as it was sent, such as a post to a page that only shows,
// answers its status with the refused page.
func TestARefusedRequestAnswersTheRefusedPage(t *testing.T) {
	h := apptest.Start(t)

	page := h.PostForm(t, "/sign-in/sent", url.Values{})

	if page.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /sign-in/sent answered %d, want 405", page.StatusCode)
	}
	text := apptest.Text(page.Body)
	for _, want := range []string{"Refused", "405", "Sent back", "nothing was saved"} {
		if !strings.Contains(text, want) {
			t.Errorf("the refused page doesn't say %q:\n%s", want, text)
		}
	}
}

// A request swapping part of a page keeps the bare error, so a whole page never lands
// inside the part.
func TestAPartialRequestKeepsTheBareError(t *testing.T) {
	h := apptest.Start(t)

	page := h.HTMXGet(t, "/nowhere")

	if page.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /nowhere answered %d, want 404", page.StatusCode)
	}
	if strings.Contains(page.Body, "<html") {
		t.Errorf("a partial request got a whole page:\n%s", page.Body)
	}
}
