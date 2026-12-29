//go:build eval

package eval_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/agent"
)

type evalReport struct {
	At             time.Time    `json:"at"`
	Model          string       `json:"model"`
	Effort         agent.Effort `json:"effort,omitempty"`
	JudgeModel     string       `json:"judge_model"`
	RunsPerFixture int          `json:"runs_per_fixture"`
	Runs           []*evalRun   `json:"runs"`
	Tags           []foodTag    `json:"food_groups"`
}

// writeEvalReport writes `r` to .eval as markdown and as JSON, named for when it ran, and
// returns the markdown's path.
func writeEvalReport(r evalReport) (string, error) {
	base := filepath.Join(evalDir, "report-"+r.At.Format("2006-01-02T15-04-05"))
	doc, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(base+".json", doc, 0o644); err != nil {
		return "", err
	}
	return base + ".md", os.WriteFile(base+".md", []byte(r.markdown()), 0o644)
}

func (r evalReport) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Planning eval, %s\n\n", r.At.Format("2 Jan 2006 15:04"))
	effort := "the planner's own effort"
	if r.Effort != "" {
		effort = "`" + string(r.Effort) + "` effort"
	}
	fmt.Fprintf(&b, "Planner: `%s` at %s. Judge: `%s`. Food groups: `%s`. %d Runs per fixture, each planning the same %d days.\n\n", r.Model, effort, r.JudgeModel, jevModel, r.RunsPerFixture, evalCycleDays)
	b.WriteString("Each measure is its range over a fixture's Runs, then its mean. Where two reports' ranges overlap, read the measure as unchanged.\n")
	byFixture := map[string][]*evalRun{}
	for _, run := range r.Runs {
		byFixture[run.Fixture] = append(byFixture[run.Fixture], run)
	}
	for _, fixture := range evalFixtures {
		runs := byFixture[fixture]
		if len(runs) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s (%d Runs)\n\n| Measure | Range | Mean |\n| :- | :- | :- |\n", fixture, len(runs))
		names := map[string]bool{}
		for _, run := range runs {
			for n := range run.Measures {
				names[n] = true
			}
		}
		for _, n := range slices.Sorted(maps.Keys(names)) {
			var values []float64
			for _, run := range runs {
				// A miss not counted in a Run happened 0 times; any other measure a Run
				// lacks, such as a score of a failed Run, it has no value for.
				v, ok := run.Measures[n]
				if !ok && strings.HasPrefix(n, missMeasure) {
					v, ok = 0, true
				}
				if ok && !math.IsNaN(float64(v)) {
					values = append(values, float64(v))
				}
			}
			fmt.Fprintf(&b, "| %s | %s |\n", n, rangeAndMean(values))
		}
		b.WriteString("\n### The judge's reasons\n\n")
		for i, run := range runs {
			switch {
			case run.Judgement != nil:
				fmt.Fprintf(&b, "Run %d:\n", i+1)
				for _, c := range rubric {
					fmt.Fprintf(&b, "- %s %d: %s\n", c.name, (*run.Judgement)[c.name].Score, (*run.Judgement)[c.name].Reason)
				}
			case run.JudgeErr != "":
				fmt.Fprintf(&b, "Run %d: not judged, %s\n", i+1, run.JudgeErr)
			default:
				fmt.Fprintf(&b, "Run %d: not judged, the Run %s: %s\n", i+1, run.Status, run.Failure)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n## Appendix: food groups\n\nEvery Ingredient the Plans prepare, with the group Jev gave it and its probability.\n\n| Ingredient | Group | Probability |\n| :- | :- | -: |\n")
	for _, t := range r.Tags {
		fmt.Fprintf(&b, "| %s | %s | %.2f |\n", t.Name, t.Group, t.Probability)
	}
	return b.String()
}

func rangeAndMean(values []float64) string {
	if len(values) == 0 {
		return "– | –"
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return fmt.Sprintf("%s–%s | %s", trimmedFloat(slices.Min(values)), trimmedFloat(slices.Max(values)), trimmedFloat(sum/float64(len(values))))
}

func trimmedFloat(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}
