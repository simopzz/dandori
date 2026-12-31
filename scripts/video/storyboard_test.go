package main

import (
	"testing"
	"time"
)

// The landing page says "Under a minute".
func TestTheStoryboardLastsUnderAMinute(t *testing.T) {
	var length time.Duration
	for _, s := range storyboard {
		length += s.length
	}
	if length >= time.Minute {
		t.Errorf("the video lasts %v", length)
	}
}
