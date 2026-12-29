package app_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/simopzz/dandori/internal/apptest"
)

// The app's own pages need a signed-in User: the magic link signs them in, and signing
// out sends them back to sign-in.
func TestPagesNeedASignedInUser(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")

	s.Open("/plan")
	s.IsAt("/sign-in")
	s.Open("/language")
	s.IsAt("/sign-in")

	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/")
	s.IsAt("/")
	s.Open("/profile")
	s.Sees("Signed in as ada@example.com")

	s.SignsOut()
	s.IsAt("/sign-in")
	s.Open("/plan")
	s.IsAt("/sign-in")
}

// Users share nothing, and row-level security is what enforces it: the Profile reads the
// signed-in User's email with no WHERE, and still shows only theirs.
func TestEachUserSeesOnlyTheirOwnRows(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.Invite("bea@example.com")

	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/profile")
	s.SignsOut()

	s.SignsIn("bea@example.com")
	s.ChoosesLanguage("English")
	s.Open("/profile")
	s.Sees("Signed in as bea@example.com")
	s.DoesNotSee("ada@example.com")
}

// An email that wasn't invited gets no link, and the page says the same as for one that
// was: it tells no one who has been invited.
func TestAnEmailNotInvitedGetsNoLink(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")

	s.AsksForALink("ada@example.com")
	invited := apptest.Text(s.Page().Body)
	s.AsksForALink("eve@example.com")
	s.Sees(invited)

	if mail := s.Auth.EmailedLinks("eve@example.com"); len(mail) > 0 {
		t.Errorf("eve@example.com, not invited, was sent %q", mail)
	}
}

// Signing in lasts until signing out: a day later, past the hour Supabase's access token
// lasts, the User is still signed in.
func TestSigningInLastsUntilSigningOut(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.At("Mon 10:00")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")

	s.NextDay()
	s.Open("/")
	s.IsAt("/")
	s.NextDay()
	s.Open("/profile")
	s.IsAt("/profile")
	s.Sees("Signed in as ada@example.com")
}

// A magic link signs in once: opened again, it asks for a new one.
func TestAMagicLinkSignsInOnce(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignIn(t, "ada@example.com")
	link := h.Auth.LastLink(t, "ada@example.com")

	page := h.OpenLink(t, link)
	if page.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("a used link answered %d, want 422:\n%s", page.StatusCode, page.Body)
	}
	if got := apptest.Text(page.Body); !strings.Contains(got, "expired or was already used") {
		t.Errorf("a used link does not say so: %s", got)
	}
}

// The invitation's own link signs the User in for the first time.
func TestTheInvitationSignsIn(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")

	page := h.OpenLink(t, h.Auth.LastLink(t, "ada@example.com"))
	if page.StatusCode != http.StatusOK || page.Path != "/language" {
		t.Fatalf("the invitation landed on %s with %d, want /language and 200:\n%s", page.Path, page.StatusCode, page.Body)
	}
}

// An invited User who never opened the invitation signs in by asking for a link: Supabase
// sends its signup confirmation in place of a magic link.
func TestAnInvitedUserCanIgnoreTheInvitation(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")

	page := h.SignIn(t, "ada@example.com")
	if page.StatusCode != http.StatusOK || page.Path != "/language" {
		t.Fatalf("signing in landed on %s with %d, want /language and 200:\n%s", page.Path, page.StatusCode, page.Body)
	}
}

// An email that isn't one is rejected with what was typed.
func TestSignInRejectsWhatIsNotAnEmail(t *testing.T) {
	h := apptest.Start(t)

	form := apptest.Form(t, h.Get(t, "/sign-in").Body, "sign-in")
	form.Values.Set("email", "ada")
	page := h.PostForm(t, form.Action, form.Values)
	if page.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", page.StatusCode)
	}
	if got := apptest.Form(t, page.Body, "sign-in").Get("email"); got != "ada" {
		t.Errorf("the form shows %q, want what was typed", got)
	}
}

// Signing out ends the session at Supabase, not only in this browser: its cookies, kept
// from before, sign no one in. It does so after the access token has expired, too.
func TestSigningOutEndsTheSession(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	profile := h.Get(t, "/profile")
	signedIn := h.Client.Jar.Cookies(mustParse(t, h.URL))

	// The Profile was left open past the hour its access token lasts.
	h.Clock.Set(h.Clock.Now().Add(2 * time.Hour))
	form := apptest.Form(t, profile.Body, "sign-out")
	h.PostForm(t, form.Action, form.Values)

	h.Client.Jar.SetCookies(mustParse(t, h.URL), signedIn)
	if page := h.Get(t, "/"); page.Path != "/sign-in" {
		t.Errorf("the session's cookies still open %s after signing out", page.Path)
	}
}

// An access token the project didn't sign as it should signs no one in, though it names a
// User who signed up: it lands on sign-in, and its cookies are cleared.
func TestAForgedSessionTokenIsRefused(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	set := func(claim string, v any) func(jwt.MapClaims) { return func(c jwt.MapClaims) { c[claim] = v } }

	for _, tc := range []struct {
		name   string
		method jwt.SigningMethod
		key    any
		change func(jwt.MapClaims)
	}{
		{"signed by another key", jwt.SigningMethodES256, other, nil},
		{"a wrong issuer", jwt.SigningMethodES256, nil, set("iss", "https://elsewhere.supabase.co/auth/v1")},
		{"a wrong audience", jwt.SigningMethodES256, nil, set("aud", "elsewhere")},
		{"a role other than authenticated", jwt.SigningMethodES256, nil, set("role", "service_role")},
		{"alg none", jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := mustParse(t, h.URL)
			h.Client.Jar, _ = cookiejar.New(nil)
			h.Client.Jar.SetCookies(u, []*http.Cookie{{Name: "dandori_access", Value: h.Auth.Forge("ada@example.com", tc.method, tc.key, tc.change)}})

			if page := h.Get(t, "/"); page.Path != "/sign-in" {
				t.Errorf("the token opened %s, want /sign-in", page.Path)
			}
			if kept := h.Client.Jar.Cookies(u); len(kept) > 0 {
				t.Errorf("the session's cookies were kept: %v", kept)
			}
		})
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// A key in the JWKS the app can't read, the fake's Ed25519 standby key, doesn't stop a
// User signing in: the app skips it.
func TestSigningInPastAKeyTheAppCantRead(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.IsAt("/")
	s.Sees("Mon, Nov 2")
}

// A JWKS with no key the app can read is Supabase failing, not the User's session ending:
// the page fails instead of sending them to sign in.
func TestAJWKSWithNoUsableKeyFails(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.Auth.DropSigningKey()
	if page := h.SignIn(t, "ada@example.com"); page.StatusCode != http.StatusInternalServerError {
		t.Errorf("signing in with no usable key in the JWKS landed on %s with status %d, want 500", page.Path, page.StatusCode)
	}
	if logged := h.Logged(); !strings.Contains(logged, "signing keys unavailable") {
		t.Errorf("the app logged no unavailable signing keys:\n%s", logged)
	}
}

func TestARateLimitSignsNoOneOut(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	h.SignUp(t, "ada@example.com")
	h.Clock.Set(h.Clock.Now().Add(2 * time.Hour)) // past the hour the access token lasts

	h.Auth.RateLimit(true)
	if page := h.Get(t, "/"); page.Path != "/" || page.StatusCode != http.StatusInternalServerError {
		t.Errorf("refreshing past the rate limit landed on %s with status %d, want / with 500", page.Path, page.StatusCode)
	}
	h.Auth.RateLimit(false)
	if page := h.Get(t, "/"); page.Path != "/" || page.StatusCode != http.StatusOK {
		t.Errorf("once the limit passed, / landed on %s with status %d, want / with 200", page.Path, page.StatusCode)
	}
}

func TestARateLimitLeavesAMagicLinkGood(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	link := h.Auth.LastLink(t, "ada@example.com")

	h.Auth.RateLimit(true)
	if page := h.OpenLink(t, link); page.StatusCode != http.StatusInternalServerError {
		t.Errorf("redeeming past the rate limit answered %d, want 500, not that the link is bad", page.StatusCode)
	}
	h.Auth.RateLimit(false)
	if page := h.OpenLink(t, link); page.StatusCode != http.StatusOK {
		t.Errorf("redeeming once the limit passed answered %d, want 200", page.StatusCode)
	}
}
