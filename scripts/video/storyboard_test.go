package main

import (
	"bytes"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/landing"
	"github.com/simopzz/dandori/internal/web"
	"github.com/simopzz/dandori/scripts/devserver"
)

// The landing page tells the video's story to those who can't see it.
func TestTheLandingPageHasTheCaptionsWithTheirTimes(t *testing.T) {
	var page strings.Builder
	if err := landing.Page().Render(web.WithLanguage(t.Context(), domain.English), &page); err != nil {
		t.Fatal(err)
	}
	var captions []string
	for _, s := range storyboard {
		caption := s.caption
		switch {
		case s.timeLabel != "":
			caption = s.timeLabel + ": " + caption
		case s.at != "":
			at, err := time.Parse("2006-01-02T15:04", s.at)
			if err != nil {
				t.Fatal(err)
			}
			caption = at.Format("Monday, 3:04 pm: ") + caption
		}
		captions = append(captions, caption)
	}
	if err := devserver.MissingWords(html.UnescapeString(page.String()), captions); err != nil {
		t.Errorf("the landing page %v", err)
	}
}

// A third of a second is 10 frames, and three of 1/90 s share one.
func TestWriteFramesRepeatsEachForItsLength(t *testing.T) {
	var frames []frame
	for _, f := range []struct {
		picture string
		length  time.Duration
	}{{"a", time.Second / 3}, {"b", time.Second / 90}, {"c", time.Second / 90}, {"d", time.Second / 90}, {"e", time.Second / 15}} {
		file := filepath.Join(t.TempDir(), f.picture)
		if err := os.WriteFile(file, []byte(f.picture), 0o600); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, frame{file, f.length})
	}
	var written bytes.Buffer
	if err := writeFrames(&written, frames); err != nil {
		t.Fatal(err)
	}
	if got, want := written.String(), "aaaaaaaaaacee"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}
