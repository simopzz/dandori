// Package internal holds only the features' scripts: an embed can't reach outside its own
// folder, so internal/web, which serves them, can't embed them itself.
package internal

import "embed"

//go:embed */web_*.js
var Scripts embed.FS
