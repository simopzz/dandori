package devmode

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/story"
)

// SeedDoc is docs/agents/seed.md. `mise run seed-doc` writes it, and
// TestTheSeedDocIsUpToDate fails when it is stale.
func SeedDoc() string {
	var b strings.Builder
	b.WriteString(`<!-- Generated from internal/story/states.go by mise run seed-doc: edit there, not here. -->

# The dev seed: a cast with weeks of history

` + "`DANDORI_DEV_SEED=story`" + ` starts the dev server with a fixed cast of Users, each at a different place in their use of Dandori, played through the app's own forms, clock jumps and planning Runs. The story is static: the same pages, ids included, on every run, so screenshots compare across branches. Dev mode itself is ` + "`dev-mode.md`" + `.

## Starting it

` + "```" + `
DANDORI_DEV_SEED=story mise run dev
` + "```" + `

- **The clock**: the story starts on ` + story.Start(time.UTC).Format("2006-01-02 15:04") + ` and leaves the clock at its "now", **` + story.Now(time.UTC).Format("Monday 2 January 2006, 15:04") + `** (lunch is now, dinner later), where the server then stands. ` + "`DANDORI_DEV_NOW`" + ` isn't needed, and is refused beside the seed.
- **When it is ready**: the server serves while it seeds, in a few seconds, and logs ` + "`msg=\"the dev story is seeded\"`" + `. Wait for that line before opening a page.
- **The users**: the cast is invited by the seed. ` + "`DANDORI_DEV_USERS`" + ` still invites more Users, with empty kitchens.
- **The model**: the rule-based model answers the story's planning Runs; any other Run asks the configured model (` + "`DANDORI_LLM`" + `), so planning works after seeding, for a User with nothing pending.
- **Resuming**: ` + "`DANDORI_DEV_SEED=story DANDORI_DEV_KEEP=1 mise run dev`" + ` restarts on a rebuilt app without seeding again, the clock where the kitchens are up to. The stress User's Run left going fails at the restart.
- **What a visit changes**: opening Today moves its "Since you last looked"; any form posted changes the story's state for the rest of the run.

## Signing in

In a browser, the dev panel at the corner of every page signs in as any User of the cast: choose them and Switch. A driver signs in as ` + "`dev-mode.md`" + ` tells: the sign-in page, then the last link of ` + "`/_test/mail?email=<email>`" + `. Every User but the one never signed in lands on Today.

## The screenshot tour

` + "`mise run tour`" + `, against the seeded server just started, screenshots every entry of the states table below as its User, at desktop (1280px) and phone (390px) width, in a headless Chromium: ` + "`mise run browsers`" + ` installs it. It writes ` + "`.tour/`" + `, which git ignores: the screenshots, named by number, User, page and width, and ` + "`index.html`" + `, which groups them by page to compare across Users, each with the state the table says, and lists first every entry that didn't show it. An entry shows its state when the text to look for is visible: one inside a closed fold doesn't count. An entry with no text to look for is marked not checked, to judge by eye. The tour refuses a server whose clock isn't the story's "now", and fails, after writing everything, when an entry didn't show its state.

It changes nothing it doesn't have to: it signs in through ` + "`/_test/as`" + ` without opening Today, posts no form, and loads each page once, the phone width replaying what the desktop width got. Opening Today still moves "Since you last looked", so a second tour of the same run sees Today a visit later: restart the seed before it. ` + "`-url`" + ` points it at another server (` + "`mise run tour -- -url http://127.0.0.1:8081`" + `), ` + "`-out`" + ` at another folder.

## The landing page's pictures

` + "`mise run shots`" + ` retakes every picture the landing page and the README show, in about 20 seconds: both Languages, desktop and phone widths, into ` + "`internal/web/static/landing/`" + `, and the README's still into ` + "`assets/today.webp`" + `. It starts a freshly seeded server of its own on port 8097 and stops it after, so no server need be up and yours can stay. No Run asks a paid model.

- **Commit first**: it refuses a checkout with changes, as ` + "`manifest.json`" + ` beside the pictures names the commit they were taken from, and its date. Then commit the pictures.
- **To try a change**: ` + "`mise run shots -- -trial <folder>`" + ` works on any checkout, writes to that folder with no manifest, and writes the pictures that fail too.
- **When it fails**: it names each picture and the words the page says of it that the picture doesn't show, or shows and mustn't, and writes nothing. Change the page's words or the story, and ` + "`shots`" + ` in ` + "`scripts/shots/shots.go`" + `, which holds the crops and the words.

## The landing page's video

` + "`mise run video`" + ` records the video, silent and captioned in English, in about two minutes: a dinner out changes the regular User's week, in the shots of ` + "`storyboard`" + ` in ` + "`scripts/video/storyboard.go`" + `. It writes ` + "`.video/dandori-<short hash>-desktop.mp4`" + ` and ` + "`-phone.mp4`" + `, which git ignores, for the owner to watch. It starts two freshly seeded servers of its own, on ports 8097 and 8087, so ` + "`mise run shots`" + ` can't run beside it. It needs ` + "`ffmpeg`" + `, and no Run asks a paid model.

- **Commit first**: it refuses a checkout with changes, as the files' names and ` + "`manifest.json`" + `, beside the pictures, carry the commit. Then commit the manifest.
- **To try a change**: ` + "`mise run video -- -trial <folder>`" + ` works on any checkout and leaves the manifest as it is.
- **When it fails**: it names the shot and the words its screen doesn't show, and writes nothing. Change the shot's caption and words, or the story.
- **What the recording adds**: the band with the time and the caption, the pointer and the close-ups are on a page of the command's own around pictures of the app's (` + "`scripts/video/stage.go`" + `). ` + "`scripts/video/camera.go`" + ` takes those pictures first, so a slow drawing can't miss a Run.
- **When a caption changes**: the landing page tells the same story as text, in both Languages (` + "`internal/landing/messages.go`" + `). ` + "`TestTheLandingPageHasTheCaptionsWithTheirTimes`" + ` fails until its English matches.

To put a new recording on the landing page:

1. Commit the manifest. The owner watches both files.
2. The owner runs ` + "`mise run upload-video`" + ` (` + "`scripts/video/upload.sh`" + `), on the machine that recorded them: the key, ` + "`R2_`" + ` in ` + "`.env`" + `, is there only, never in CI or on the server. It sends the files of the manifest's recording to ` + "`https://media.dandori.simopzz.com/`" + ` and prints each address. It refuses a checkout with changes, and leaves a file already in the bucket as it is, saying so: a page rolled back, or an old link, still plays it.
3. Set ` + "`videoCommit`" + ` in ` + "`internal/landing/landing.go`" + ` to the recording's short hash, and open both addresses before merging.

Both commands take their server, clock and sign-in from ` + "`scripts/devserver`" + `, for another that plays the story to use.

## The cast

| User | Language | At "now" |
|---|---|---|
`)
	for _, m := range story.Cast {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", m.Email, cmp.Or(m.Language.EnglishName(), "not chosen"), m.Where)
	}
	b.WriteString(`
## The states

Each page and sheet the screenshot tour visits, as its User sees it at "now". A path ending in ` + "`/sheet`" + ` is a sheet's body, as htmx loads it over the page and any sheet named beside it, which the tour opens it from, a link at a time. A page with a button named beside it is shown with the sheet that button opens, which the page already holds. An issue that adds a page, a sheet or a new state of one adds it to the story and to this table (` + "`internal/story/states.go`" + `).
`)
	var user string
	for _, s := range story.States {
		if s.User.Email != user {
			user = s.User.Email
			fmt.Fprintf(&b, "\n### `%s`\n\n| Page | Shows |\n|---|---|\n", user)
		}
		page := "`" + s.Path + "`"
		for i, on := range s.Openers {
			if i == 0 {
				page += ", over"
			} else {
				page += " and"
			}
			page += " `" + on + "`"
		}
		if s.SheetButton != "" {
			page += ", \"" + s.SheetButton + "\" pressed"
		}
		fmt.Fprintf(&b, "| %s | %s |\n", page, s.Shows)
	}
	return b.String()
}
