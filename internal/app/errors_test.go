package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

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
