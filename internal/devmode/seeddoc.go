package devmode

import (
	"fmt"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// SeedDoc is docs/agents/seed.md: how to start the seeded dev server, the cast, and
// States, by CastMember. `mise run seed-doc` writes it, and TestTheSeedDocIsUpToDate
// fails when it is stale.
func SeedDoc() string {
	var b strings.Builder
	b.WriteString(`<!-- Generated from internal/devmode/states.go by mise run seed-doc: edit there, not here. -->

# The dev seed: a cast with weeks of history

` + "`DANDORI_DEV_SEED=story`" + ` starts the dev server with a fixed cast of Users, each at a different place in their use of Dandori, played through the app's own forms, clock jumps and scripted planning Runs. The story is static: the same pages, ids included, on every run, so screenshots compare across branches. Dev mode itself is ` + "`dev-mode.md`" + `.

## Starting it

` + "```" + `
DANDORI_DEV_SEED=story mise run dev
` + "```" + `

- **The clock**: the story starts on ` + storyStart + ` and leaves the clock at its "now", **` + StoryNow(time.UTC).Format("Monday 2 January 2006, 15:04") + `** (lunch is now, dinner later), where the server then stands. ` + "`DANDORI_DEV_NOW`" + ` isn't needed, and is refused beside the seed.
- **When it is ready**: the server serves while it seeds, in a few seconds, and logs ` + "`msg=\"the dev story is seeded\"`" + `. Wait for that line before opening a page.
- **The users**: the cast is invited by the seed. ` + "`DANDORI_DEV_USERS`" + ` still invites more Users, with empty kitchens.
- **The model**: the story's planning Runs are scripted; any other Run asks the configured model (` + "`DANDORI_DEMO_LLM`" + ` or Claude), so planning works after seeding, for a User with nothing pending.
- **Resuming**: ` + "`DANDORI_DEV_SEED=story DANDORI_DEV_KEEP=1 mise run dev`" + ` restarts on a rebuilt app without seeding again, the clock where the kitchens are up to. The stress User's Run left going fails at the restart.
- **What a visit changes**: opening Today moves its "Since you last looked"; any form posted changes the story's state for the rest of the run.

## Signing in

In a browser, the dev panel at the corner of every page signs in as any User of the cast: choose them and Switch. A driver signs in as ` + "`dev-mode.md`" + ` tells: the sign-in page, then the last link of ` + "`/_test/mail?email=<email>`" + `. Every User but the one never signed in lands on Today.

## The cast

| User | Language | At "now" |
|---|---|---|
`)
	for _, m := range Cast {
		l := map[domain.Language]string{domain.English: "English", domain.Italian: "Italian", "": "not chosen"}[m.Language]
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", m.Email, l, m.Where)
	}
	b.WriteString(`
## The states

Each page and sheet the screenshot tour visits, as its User sees it at "now". A path ending in ` + "`/sheet`" + ` is a sheet's body, as htmx loads it over its page. An issue that adds a page, a sheet or a new state of one adds it to the story and to this table (` + "`internal/devmode/states.go`" + `).
`)
	var user string
	for _, s := range States {
		if s.User.Email != user {
			user = s.User.Email
			fmt.Fprintf(&b, "\n### `%s`\n\n| Page | Shows |\n|---|---|\n", user)
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", s.Path, s.Shows)
	}
	return b.String()
}
