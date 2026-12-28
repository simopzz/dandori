package web

import "context"

const (
	// LandingURL is the landing page's one address, in either Language.
	LandingURL     = "https://dandori.simopzz.com/"
	RepoURL        = "https://github.com/simopzz/dandori"
	HowItsBuiltURL = RepoURL + "#how-its-built"
	ContactURL     = "https://simopzz.dev"
)

// DemoURL is the public demo's entry, opened in the page's Language.
func DemoURL(ctx context.Context) string {
	return "https://demo.dandori.simopzz.com/?" + languageParam + "=" + string(LanguageOf(ctx))
}
