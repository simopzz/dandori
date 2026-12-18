package planning

import (
	_ "embed"

	"github.com/simopzz/dandori/internal/web"
)

//go:embed web_plan_grid.js
var script []byte

func init() { web.AddScript("planning.js", script) }
