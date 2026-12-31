package devserver

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ManifestFile has the commit each command last pictured the app at.
const ManifestFile = "internal/web/static/landing/manifest.json"

// Commit has its date too, as merging a branch by squash leaves its hash out of main.
type Commit struct {
	Hash string `json:"commit"`
	Date string `json:"date"`
}

// CleanCommit fails when the checkout differs from its commit in anything but `outputs`:
// the manifest would name a commit the pictures weren't taken from.
func CleanCommit(outputs ...string) (Commit, error) {
	status := []string{"status", "--porcelain", "--", "."}
	for _, o := range outputs {
		status = append(status, ":!"+o)
	}
	changed, err := git(status...)
	if err != nil {
		return Commit{}, err
	}
	if changed != "" {
		return Commit{}, fmt.Errorf("commit first, or try with -trial <folder>: the manifest names the commit pictured, and the checkout has changes:\n%s", changed)
	}
	head, err := git("log", "-1", "--format=%H %cs")
	hash, date, _ := strings.Cut(head, " ")
	return Commit{hash, date}, err
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// RecordCommit keeps the manifest's other entries.
func RecordCommit(manifestEntry string, commit Commit) error {
	content, err := os.ReadFile(ManifestFile)
	if err != nil {
		return err
	}
	var manifest map[string]Commit
	if err := json.Unmarshal(content, &manifest); err != nil {
		return fmt.Errorf("%s: %w", ManifestFile, err)
	}
	manifest[manifestEntry] = commit
	if content, err = json.MarshalIndent(manifest, "", "  "); err != nil {
		return err
	}
	return os.WriteFile(ManifestFile, append(content, '\n'), 0o644)
}
