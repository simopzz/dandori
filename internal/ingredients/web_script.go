package ingredients

import (
	_ "embed"

	"github.com/simopzz/dandori/internal/web"
)

//go:embed web_views.js
var script []byte

func init() { web.AddScript("ingredients.js", script) }
