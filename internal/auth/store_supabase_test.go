package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	"github.com/simopzz/dandori/internal/clock"
)

// Supabase hangs while the app asks for a key it doesn't know, then fails.
func TestAJWKSFetchThatFailsHoldsUpNoKnownKeyAndIsntRepeatedAtOnce(t *testing.T) {
	var fetches int
	asked, answer := make(chan struct{}), make(chan struct{})
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches++
		if fetches > 1 {
			close(asked)
			<-answer
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		// RFC 7517's example P-256 key.
		fmt.Fprint(w, `{"keys":[{"kid":"known","kty":"EC","crv":"P-256","x":"MKBCTNIcKUSDii11ySs3526iDZ8AiTo7Tu6KPAqv7D4","y":"4Etl6SRW2YiLUrN5vfvVHuhp7x8PxltmWWlbbM4IFyM"}]}`)
	}))
	defer jwks.Close()
	c := clock.NewManual(time.Date(2026, time.November, 2, 12, 0, 0, 0, time.UTC))
	s := newSupabase(Config{SupabaseURL: jwks.URL}, c, noop.NewTracerProvider())
	if _, err := s.key(t.Context(), "known"); err != nil {
		t.Fatal(err)
	}
	c.Set(c.Now().Add(2 * keyRefetch))

	unknown := make(chan error)
	go func() {
		_, err := s.key(t.Context(), "made up")
		unknown <- err
	}()
	<-asked
	known := make(chan error, 1)
	go func() {
		_, err := s.key(t.Context(), "known")
		known <- err
	}()
	select {
	case err := <-known:
		if err != nil {
			t.Errorf("the known key: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the known key waited on the fetch")
	}
	close(answer)
	if err := <-unknown; !errors.Is(err, errNoKeys) {
		t.Errorf("the unknown key = %v, want errNoKeys", err)
	}
	if _, err := s.key(t.Context(), "made up"); !errors.Is(err, errNoKeys) || fetches != 2 {
		t.Errorf("asked again at once = %v after %d fetches, want errNoKeys after 2", err, fetches)
	}
}
