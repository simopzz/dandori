package main

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeBucket answers a PUT as R2 does: 412 to If-None-Match on a name it has.
type fakeBucket struct {
	mu    sync.Mutex
	files map[string]string
}

func (b *fakeBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	content, err := io.ReadAll(r.Body)
	_, held := b.files[r.URL.Path]
	switch {
	case err != nil || r.Method != http.MethodPut || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=the-id/"):
		w.WriteHeader(http.StatusForbidden)
	case held && r.Header.Get("If-None-Match") == "*":
		w.WriteHeader(http.StatusPreconditionFailed)
	default:
		b.files[r.URL.Path] = string(content)
	}
}

func TestUploadPutsARecordingInTheBucketOnce(t *testing.T) {
	const (
		desktop = "/videos/dandori-abcdef1-desktop.mp4"
		phone   = "/videos/dandori-abcdef1-phone.mp4"
	)
	bucket := &fakeBucket{files: map[string]string{}}
	server := httptest.NewServer(bucket)
	defer server.Close()
	script, err := filepath.Abs("upload.sh")
	if err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		file := filepath.Join(checkout, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = checkout
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null",
			"R2_BUCKET=videos", "R2_ENDPOINT="+server.URL, "R2_ACCESS_KEY_ID=the-id", "R2_SECRET_ACCESS_KEY=the-key")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := run("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	holds := func(when string, want map[string]string) {
		t.Helper()
		if !maps.Equal(bucket.files, want) {
			t.Errorf("%s, the bucket holds %v, want %v", when, bucket.files, want)
		}
	}
	write(".gitignore", ".video/\n")
	write("internal/web/static/landing/manifest.json", `{"video": {"commit": "abcdef1234567890"}}`)
	write(".video/dandori-abcdef1-desktop.mp4", "wide")
	write(".video/dandori-abcdef1-phone.mp4", "tall")
	git("init", "-q")
	git("add", ".")

	if out, err := run(script); err == nil || !strings.Contains(out, "commit first") {
		t.Errorf("with uncommitted changes: %v\n%s", err, out)
	}
	holds("with uncommitted changes", map[string]string{})
	git("commit", "-q", "-m", "recorded")

	// Left by an upload that failed half-way: the other file still goes up.
	bucket.files[desktop] = "watched"
	if out, err := run(script); err == nil || !strings.Contains(out, "dandori-abcdef1-desktop.mp4 is already in the bucket") ||
		!strings.Contains(out, "https://media.dandori.simopzz.com/dandori-abcdef1-phone.mp4") {
		t.Errorf("with one file in the bucket: %v\n%s", err, out)
	}
	holds("after the rest went up", map[string]string{desktop: "watched", phone: "tall"})

	clear(bucket.files)
	out, err := run(script)
	if err != nil || !strings.Contains(out, "https://media.dandori.simopzz.com/dandori-abcdef1-desktop.mp4") {
		t.Errorf("into an empty bucket: %v\n%s", err, out)
	}
	holds("after an upload", map[string]string{desktop: "wide", phone: "tall"})
}
