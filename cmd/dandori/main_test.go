package main

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// The harness that starts the app for tests lives in apptest, which the production binary
// must never link: it brings the test database with it.
func TestTheBinaryDoesNotLinkTheTestHarness(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if dep == "github.com/simopzz/dandori/internal/apptest" {
			t.Fatalf("cmd/dandori depends on %s, which starts the app for tests", dep)
		}
	}
}

func TestDandoriLLMPicksWhoAnswersRuns(t *testing.T) {
	const claude, rules, none = "*anthropic.LLM", "rulellm.LLM", "<nil>"
	for name, tc := range map[string]struct {
		env     map[string]string
		answers string
		refused string
	}{
		"nothing set":            {answers: none},
		"a key alone":            {env: map[string]string{"ANTHROPIC_API_KEY": "sk-ant-test"}, answers: claude},
		"rules":                  {env: map[string]string{"DANDORI_LLM": "rules"}, answers: rules},
		"rules beside a key":     {env: map[string]string{"DANDORI_LLM": "rules", "ANTHROPIC_API_KEY": "sk-ant-test"}, answers: rules},
		"claude":                 {env: map[string]string{"DANDORI_LLM": "claude", "ANTHROPIC_API_KEY": "sk-ant-test"}, answers: claude},
		"claude without a key":   {env: map[string]string{"DANDORI_LLM": "claude"}, refused: "ANTHROPIC_API_KEY: set it"},
		"another model":          {env: map[string]string{"DANDORI_LLM": "gpt"}, refused: "set it to rules or claude"},
		"the old setting, true":  {env: map[string]string{"DANDORI_DEMO_LLM": "true"}, refused: "set DANDORI_LLM to rules"},
		"the old setting, false": {env: map[string]string{"DANDORI_DEMO_LLM": "false", "DANDORI_LLM": "claude", "ANTHROPIC_API_KEY": "sk-ant-test"}, refused: "unset it"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := runsConfig(func(k string) string { return tc.env[k] })
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("err = %v, want one saying %q", err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%T", cfg.LLM); got != tc.answers {
				t.Errorf("%s answers Runs, want %s", got, tc.answers)
			}
		})
	}
}
