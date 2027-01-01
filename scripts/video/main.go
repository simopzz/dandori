// Command video records the landing page's video from the seeded app, at desktop and
// phone widths: mise run video. It writes neither file when a screen no longer shows what
// its caption says. docs/agents/seed.md has how to use it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/simopzz/dandori/scripts/devserver"
)

const videoDir = ".video"

func main() {
	trial := flag.String("trial", "", "write the videos to this folder instead, from any checkout, named dandori-trial, with nothing in the manifest")
	flag.Parse()
	if err := run(*trial); err != nil {
		fmt.Fprintln(os.Stderr, "video:", err)
		os.Exit(1)
	}
}

func run(trial string) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg writes the MP4s: %w", err)
	}
	dir, name := trial, "trial"
	var recorded devserver.Commit
	if trial == "" {
		var err error
		if recorded, err = devserver.CleanCommit(devserver.ManifestFile); err != nil {
			return err
		}
		// As telemetry.ShortVersion, which the app shows.
		dir, name = videoDir, recorded.Hash[:7]
	}
	work, err := os.MkdirTemp("", "dandori-video-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()

	mp4 := func(w width) string { return filepath.Join(work, w.name+".mp4") }
	failed := make([]error, len(widths))
	var wg sync.WaitGroup
	for i, w := range widths {
		wg.Go(func() {
			if err := record(w, filepath.Join(work, w.name), mp4(w)); err != nil {
				failed[i] = fmt.Errorf("%s: %w", w.name, err)
			}
		})
	}
	wg.Wait()
	if err := errors.Join(failed...); err != nil {
		return fmt.Errorf("no video written:\n%w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, w := range widths {
		file := filepath.Join(dir, fmt.Sprintf("dandori-%s-%s.mp4", name, w.name))
		content, err := os.ReadFile(mp4(w))
		if err != nil {
			return err
		}
		if err := os.WriteFile(file, content, 0o644); err != nil {
			return err
		}
		fmt.Printf("%4d kB %s\n", len(content)/1000, file)
	}
	if trial != "" {
		return nil
	}
	return devserver.RecordCommit("video", recorded)
}

func record(w width, framesDir, mp4 string) error {
	fmt.Printf("%s: seeding a server of its own…\n", w.name)
	stop, err := devserver.StartServer(w.serverAddr)
	if err != nil {
		return err
	}
	defer stop()
	browser, closeBrowser, err := devserver.Browser()
	if err != nil {
		return err
	}
	defer closeBrowser()
	if err := os.MkdirAll(framesDir, 0o755); err != nil {
		return err
	}
	base := "http://" + w.serverAddr
	c, err := newCamera(browser, base, w)
	if err != nil {
		return err
	}
	for i, s := range storyboard {
		fmt.Printf("%s: shot %d of %d\n", w.name, i+1, len(storyboard))
		if err := c.shoot(s); err != nil {
			return fmt.Errorf("shot %d, %q: %w", i+1, s.caption, err)
		}
	}
	length := closingCardDuration
	for _, f := range c.frames {
		length += f.length
	}
	if length >= time.Minute {
		return fmt.Errorf("the video lasts %v, and must stay under a minute", length)
	}
	fmt.Printf("%s: drawing %d frames…\n", w.name, len(c.frames))
	frames, err := drawFrames(browser, base, w, c.frames, framesDir)
	if err != nil {
		return err
	}
	return encodeMP4(frames, mp4)
}
