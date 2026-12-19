package devmode

import (
	"net/http"
	"net/url"
	"os"
	"os/exec"
)

// PROTOTYPE, throwaway: what "Try the demo" and "Start again" do. It puts every kitchen
// back as prototype/demo-arrival/run.sh dumped it, signs in as the Language's regular
// User and opens the variant's first page.
func arrive(next http.Handler, f *FakeAuth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if dump := os.Getenv("PROTOTYPE_DUMP"); dump != "" {
			out, err := exec.CommandContext(r.Context(), "psql", os.Getenv("DANDORI_DATABASE_URL"), "-qw1", "-v", "ON_ERROR_STOP=1", "-f", dump).CombinedOutput()
			if err != nil {
				http.Error(w, string(out), http.StatusInternalServerError)
				return
			}
		}
		email, variant := "regular@example.com", r.FormValue("variant")
		if r.FormValue("lang") == "it" {
			email = "italiano@example.com"
		}
		v := newVisitor(r.Context(), next, email)
		if err := v.signIn(f); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		for _, c := range v.cookies {
			http.SetCookie(w, c)
		}
		to := url.Values{"variant": {variant}}
		if variant == "B" {
			to.Set("welcome", "1")
		}
		http.Redirect(w, r, "/?"+to.Encode(), http.StatusSeeOther)
	}
}
