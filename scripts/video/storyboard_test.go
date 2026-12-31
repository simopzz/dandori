package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTheStoryboardLastsUnderAMinute(t *testing.T) {
	var length time.Duration
	for _, s := range storyboard {
		length += s.length
	}
	if length >= time.Minute {
		t.Errorf("the video lasts %v", length)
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
