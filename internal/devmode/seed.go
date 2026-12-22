package devmode

import (
	"errors"
	"net/http"

	"github.com/simopzz/dandori/internal/story"
)

// Seed gives the User a kitchen ready to plan. It answers 204, 409 before the User has
// signed in and chosen a Language, and 422 naming the first post the app refused.
func Seed(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := story.ReadyKitchen(r.Context(), next, r.Cookies())
		switch {
		case errors.Is(err, story.ErrNotSignedUp):
			http.Error(w, "seed: "+err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, "seed: "+err.Error(), http.StatusUnprocessableEntity)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
