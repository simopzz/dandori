package web

import "context"

const (
	RepoURL        = "https://github.com/simopzz/dandori"
	HowItsBuiltURL = RepoURL + "#how-its-built"
	// ContactURL is the one way the pages give to get in touch.
	ContactURL = "https://simopzz.dev"
)

// DemoURL is the public demo's entry, opened in the page's Language.
func DemoURL(ctx context.Context) string {
	return "https://demo.dandori.simopzz.com/?" + languageParam + "=" + string(LanguageOf(ctx))
}
