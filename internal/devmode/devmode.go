// Package devmode is the dev server's time travel: DANDORI_DEV_NOW runs the app on a
// manual clock, with a fake Supabase Auth and a mailbox under /_test/, so that a driver
// can move the app's time without waiting for it.
package devmode

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/story"
)

// Dev records what the app assumed as the clock passes it.
type Dev struct {
	// Clock stands one beat before the dev time until Wake.
	Clock *clock.Manual
	Auth  *story.FakeAuth

	now      time.Time
	invitees string
	// model is nil until Route makes it, which answers what the story queued first, then
	// the configured model.
	model *story.Router
	// invitesCast and playsStory act once serving.
	invitesCast, playsStory bool
}

// New invites `invitees` once the dev server's address is known, each an email or an
// email and the User's id, as "ada@example.com" or "ada@example.com:<uuid>".
func New(now time.Time, beatInterval time.Duration, invitees string) (*Dev, error) {
	c := clock.NewManual(now.Add(-beatInterval))
	fake, err := story.NewFakeAuth(c)
	if err != nil {
		return nil, err
	}
	return &Dev{Clock: c, Auth: fake, now: now, invitees: invitees}, nil
}

// Start sets the fake Auth's URL, which its tokens name as their issuer, and the address
// its links lead to; it invites then, as an invitation links to the app.
func (d *Dev) Start(baseURL string) {
	d.Auth.URL = baseURL + "/_test/supabase"
	d.Auth.SiteURL = baseURL
	for _, user := range strings.Split(d.invitees, ",") {
		email, id, _ := strings.Cut(strings.TrimSpace(user), ":")
		switch {
		case email == "":
		case id == "":
			d.Auth.Invite(email)
		default:
			d.Auth.InviteAs(email, id)
		}
	}
	if d.invitesCast {
		story.InviteCast(d.Auth)
	}
}

// Wake's beat records what the app assumed up to the dev time.
func (d *Dev) Wake() { d.Clock.Set(d.now) }

// Handler's routes are all under /_test/. The app's pages carry the dev panel.
func (d *Dev) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /_test/clock", ClockSwitch(d.Clock))
	mux.Handle("POST /_test/as", SwitchUser(next, d.Auth))
	mux.Handle("POST /_test/seed", Seed(next))
	mux.Handle("GET /_test/mail", Mailbox(d.Auth))
	mux.Handle("/_test/supabase/", http.StripPrefix("/_test/supabase", d.Auth.Handler()))
	mux.Handle("/", WithPanel(next, d.Clock, d.Auth))
	return mux
}

// ClockSwitch is for a driver that can't reach the app's clock, such as a browser. Posted
// with beat=false, it moves the clock without beating, so the next request is the first
// to bring the kitchen up to now.
func ClockSwitch(c *clock.Manual) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now, err := ParseDevTime(r.FormValue("now"), c.Now().Location())
		if err != nil {
			http.Error(w, "now: "+err.Error(), http.StatusBadRequest)
			return
		}
		if r.FormValue("beat") == "false" {
			c.SkipTo(now)
		} else {
			c.Set(now)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ParseDevTime reads RFC 3339, as 2026-11-25T08:00:00Z, or local time, as
// 2026-11-25T08:00, in `loc`.
func ParseDevTime(raw string, loc *time.Location) (time.Time, error) {
	if at, err := time.Parse(time.RFC3339, raw); err == nil {
		return at.In(loc), nil
	}
	if at, err := time.ParseInLocation("2006-01-02T15:04", raw, loc); err == nil {
		return at, nil
	}
	return time.Time{}, fmt.Errorf("%q is not a time: an RFC 3339 one (2026-11-25T08:00:00Z) or a local one (2026-11-25T08:00)", raw)
}

// Mailbox's links are oldest first: the driver follows the last one.
func Mailbox(f *story.FakeAuth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := r.URL.Query().Get("email")
		if email == "" {
			http.Error(w, "email is needed", http.StatusBadRequest)
			return
		}
		links := f.EmailedLinks(email)
		if links == nil {
			links = []string{}
		}
		if f.SiteURL != "" {
			// The links lead to the app as this request reached it, so the driver's
			// browser signs in on the same host.
			for i, link := range links {
				links[i] = strings.Replace(link, f.SiteURL, "http://"+r.Host, 1)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(links)
	}
}
