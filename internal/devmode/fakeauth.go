package devmode

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/simopzz/dandori/internal/auth"
	"github.com/simopzz/dandori/internal/clock"
)

// apiKey is the publishable key the app is given for the fake Auth, which it checks
// it sends.
const apiKey = "sb_publishable_test"

// FakeAuth stands in for Supabase Auth, over HTTP as the app reaches it: it emails magic
// links only to invited Users, into a mailbox the driver reads, redeems them for sessions
// it signs with its own key, and refreshes and revokes them. Its tokens expire an hour
// after they are issued by the app's clock, which a dev server's clock stands where the
// driver puts it.
type FakeAuth struct {
	// URL is where the app reaches it, which its tokens name as their issuer.
	URL string
	// SiteURL is the app's address, which an invitation links to, as Supabase's Site URL.
	SiteURL string

	clock clock.Clock
	key   *ecdsa.PrivateKey

	mu           sync.Mutex
	userIDs      map[string]string      // the invited Users' ids by email
	invitees     []string               // the invited emails, in the order first invited
	confirmed    map[string]bool        // the invited emails that have redeemed a link
	links        map[string]link        // the unredeemed links by token hash
	sessions     map[string]fakeSession // the session each live refresh token renews
	revoked      map[string]bool        // the signed-out session ids
	emailedLinks map[string][]string
	traceparents []string // the traceparent headers the app sent, which it shouldn't

	signingKeyDropped bool
}

type link struct{ email, linkType string }

type fakeSession struct{ email, sessionID string }

// NewFakeAuth makes a fake Supabase Auth, which signs with a key of its own and tells the
// time by `c`.
func NewFakeAuth(c clock.Clock) (*FakeAuth, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &FakeAuth{
		clock: c, key: key,
		userIDs: map[string]string{}, confirmed: map[string]bool{}, links: map[string]link{}, sessions: map[string]fakeSession{},
		revoked: map[string]bool{}, emailedLinks: map[string][]string{},
	}, nil
}

// AuthConfig is where the app finds the fake Supabase Auth: at its URL, with its
// publishable key.
func (f *FakeAuth) AuthConfig() auth.Config {
	return auth.Config{SupabaseURL: f.URL, PublishableKey: apiKey}
}

// Handler serves the fake Auth's API, as Supabase's is reached: under the /auth/v1 prefix
// the app's URL ends with.
func (f *FakeAuth) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/v1/.well-known/jwks.json", f.jwks)
	mux.HandleFunc("POST /auth/v1/otp", f.withKey(f.otp))
	mux.HandleFunc("POST /auth/v1/verify", f.withKey(f.verify))
	mux.HandleFunc("POST /auth/v1/token", f.withKey(f.token))
	mux.HandleFunc("POST /auth/v1/logout", f.withKey(f.logout))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tp := r.Header.Get("traceparent"); tp != "" {
			f.mu.Lock()
			f.traceparents = append(f.traceparents, tp)
			f.mu.Unlock()
		}
		mux.ServeHTTP(w, r)
	})
}

// Invite invites `email`, as from Supabase's dashboard: it can sign in from then on, and
// its mailbox gets an invitation linking to the app.
func (f *FakeAuth) Invite(email string) { f.invite(email, "") }

// InviteAs invites `email` as the User `userID`, which the app signs in as: the User of a
// database built under real Supabase.
func (f *FakeAuth) InviteAs(email, userID string) { f.invite(email, userID) }

// invite invites `email`, as the User `userID`, or as one of its own when `userID`
// is empty.
func (f *FakeAuth) invite(email, userID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.userIDs[email]; !ok {
		f.invitees = append(f.invitees, email)
	}
	switch {
	case userID != "":
		f.userIDs[email] = userID
	case f.userIDs[email] == "":
		f.userIDs[email] = randomUUID()
	}
	f.sendLink(email, f.SiteURL+"/auth/confirm", "invite")
}

// Invitees are the invited emails, in the order they were first invited.
func (f *FakeAuth) Invitees() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.invitees...)
}

// LastLink is the link in the last email sent to `email`, if there is one.
func (f *FakeAuth) LastLink(email string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mail := f.emailedLinks[email]
	if len(mail) == 0 {
		return "", false
	}
	return mail[len(mail)-1], true
}

// EmailedLinks is every link emailed to `email`, oldest first.
func (f *FakeAuth) EmailedLinks(email string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.emailedLinks[email]...)
}

// Traceparents is every traceparent header the app sent, oldest first.
func (f *FakeAuth) Traceparents() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.traceparents...)
}

// sendLink emails `email` a link to `redirectTo` with a new token hash, as Supabase's
// email templates for Dandori write it.
func (f *FakeAuth) sendLink(email, redirectTo, linkType string) {
	hash := randomToken()
	f.links[hash] = link{email: email, linkType: linkType}
	f.emailedLinks[email] = append(f.emailedLinks[email], redirectTo+"?"+url.Values{"token_hash": {hash}, "type": {linkType}}.Encode())
}

func (f *FakeAuth) withKey(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != apiKey {
			apiError(w, http.StatusUnauthorized, "no_api_key")
			return
		}
		h(w, r)
	}
}

func (f *FakeAuth) otp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email      string `json:"email"`
		CreateUser bool   `json:"create_user"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apiError(w, http.StatusBadRequest, "bad_json")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.userIDs[body.Email]; !ok {
		// Public sign-ups are off.
		apiError(w, http.StatusUnprocessableEntity, "otp_disabled")
		return
	}
	kind := "email"
	if !f.confirmed[body.Email] {
		// Supabase confirms an invited User's email at the first link they redeem; until
		// then it sends the signup confirmation.
		kind = "signup"
	}
	f.sendLink(body.Email, r.URL.Query().Get("redirect_to"), kind)
	writeJSON(w, map[string]any{})
}

func (f *FakeAuth) verify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TokenHash string `json:"token_hash"`
		Type      string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apiError(w, http.StatusBadRequest, "bad_json")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[body.TokenHash]
	if !ok || l.linkType != body.Type {
		apiError(w, http.StatusForbidden, "otp_expired")
		return
	}
	delete(f.links, body.TokenHash)
	f.confirmed[l.email] = true
	writeJSON(w, f.newSession(fakeSession{email: l.email, sessionID: randomUUID()}))
}

func (f *FakeAuth) token(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if r.URL.Query().Get("grant_type") != "refresh_token" || json.NewDecoder(r.Body).Decode(&body) != nil {
		apiError(w, http.StatusBadRequest, "bad_request")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	sess, ok := f.sessions[body.RefreshToken]
	if !ok || f.revoked[sess.sessionID] {
		apiError(w, http.StatusBadRequest, "refresh_token_not_found")
		return
	}
	delete(f.sessions, body.RefreshToken)
	writeJSON(w, f.newSession(sess))
}

func (f *FakeAuth) logout(w http.ResponseWriter, r *http.Request) {
	var c struct {
		jwt.RegisteredClaims
		SessionID string `json:"session_id"`
	}
	bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	_, err := jwt.ParseWithClaims(bearer, &c, func(*jwt.Token) (any, error) { return &f.key.PublicKey, nil },
		jwt.WithTimeFunc(f.clock.Now))
	if err != nil {
		apiError(w, http.StatusUnauthorized, "bad_jwt")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked[c.SessionID] = true
	w.WriteHeader(http.StatusNoContent)
}

// Forge mints an access token for a new session of `email`, as the fake Auth would, with
// `change` made to its claims, and signs it with `method` and `key`, the fake Auth's own
// when nil, under its kid.
func (f *FakeAuth) Forge(email string, method jwt.SigningMethod, key any, change func(jwt.MapClaims)) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key == nil {
		key = f.key
	}
	return f.accessToken(fakeSession{email: email, sessionID: randomUUID()}, method, key, change)
}

// accessToken is `sess`'s access token, for an hour, with `change` made to its claims,
// signed with `method` and `key`.
func (f *FakeAuth) accessToken(sess fakeSession, method jwt.SigningMethod, key any, change func(jwt.MapClaims)) string {
	now := f.clock.Now()
	claims := jwt.MapClaims{
		"iss":        f.URL + "/auth/v1",
		"aud":        "authenticated",
		"sub":        f.userIDs[sess.email],
		"email":      sess.email,
		"role":       "authenticated",
		"session_id": sess.sessionID,
		"iat":        now.Unix(),
		"exp":        now.Add(time.Hour).Unix(),
	}
	if change != nil {
		change(claims)
	}
	tok := jwt.NewWithClaims(method, claims)
	tok.Header["kid"] = "fake"
	signed, err := tok.SignedString(key)
	if err != nil {
		panic(err)
	}
	return signed
}

// newSession issues `sess` a new access token and a refresh token that renews it once.
func (f *FakeAuth) newSession(sess fakeSession) map[string]any {
	userID, email := f.userIDs[sess.email], sess.email
	access := f.accessToken(sess, jwt.SigningMethodES256, f.key, nil)
	refresh := randomToken()
	f.sessions[refresh] = sess
	return map[string]any{
		"access_token":  access,
		"token_type":    "bearer",
		"expires_in":    3600,
		"refresh_token": refresh,
		"user":          map[string]string{"id": userID, "email": email},
	}
}

// DropSigningKey takes the key the fake Auth signs with out of its JWKS, which then lists
// only its Ed25519 standby key: one the app can't read.
func (f *FakeAuth) DropSigningKey() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signingKeyDropped = true
}

// jwks lists a standby key beside the signing key: an Ed25519 one, a kind the app
// can't read.
func (f *FakeAuth) jwks(w http.ResponseWriter, r *http.Request) {
	keys := []map[string]string{{
		"kid": "standby", "kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig",
		"x": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo", // RFC 8037's example key: the app never reads it
	}}
	f.mu.Lock()
	dropped := f.signingKeyDropped
	f.mu.Unlock()
	if !dropped {
		pub, err := f.key.PublicKey.Bytes() // 0x04, then x and y
		if err != nil {
			panic(err)
		}
		keys = append(keys, map[string]string{
			"kid": "fake", "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(pub[1:33]),
			"y": base64.RawURLEncoding.EncodeToString(pub[33:]),
		})
	}
	writeJSON(w, map[string]any{"keys": keys})
}

func apiError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"code": status, "error_code": code, "msg": code})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func randomToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func randomUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
