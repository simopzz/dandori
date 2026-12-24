package app_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/apptest"
)

// stepsCounted are the steps on the spans ended since the last Reset, in order.
func stepsCounted(spans *recordedSpans) (steps []string) {
	for _, s := range spans.GetSpans() {
		if step, ok := attr(s, "dandori.demo.step"); ok {
			steps = append(steps, step.AsString())
		}
	}
	return steps
}

func TestTheDemoCountsEachStepOncePerLoan(t *testing.T) {
	opt, spans := withSpans(t)
	s := apptest.NewScenario(t, apptest.WithDemo(2), opt)
	counts := func(after string, want ...string) {
		t.Helper()
		s.Settle()
		if got := stepsCounted(spans); !slices.Equal(got, want) {
			t.Errorf("after %s the spans count %q, want %q", after, got, want)
		}
		spans.Reset()
	}
	counts("the story played")
	s.Open("/")
	counts("opening the entry")
	tryTheDemo(t, s.Harness, nil, "en")
	counts("a kitchen lent", "kitchen_lent")

	logsFridaysMealOut(s)
	counts("a Meal Out", "meal_out_logged")
	s.Open(deviationPath("2026-11-28 dinner"))
	s.Submits("log-meal-out")
	counts("another Meal Out")

	s.Open("/plan")
	s.Submits("plan-around-it")
	counts("a planning Run", "run_started")
	s.Open("/plan")
	s.Submits("approve")
	counts("approving", "plan_decided")

	s.PostForm(t, "/demo/start-again", nil)
	logsFridaysMealOut(s)
	counts("starting again")

	s.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	s.PostForm(t, "/demo/leave", nil)
	s.Client.CheckRedirect = nil
	tryTheDemo(t, s.Harness, nil, "en")
	logsFridaysMealOut(s)
	counts("the kitchen lent again", "kitchen_lent", "meal_out_logged")
}

func TestRejectingAPlanProposalCountsAsDeciding(t *testing.T) {
	opt, spans := withSpans(t)
	s := apptest.NewScenario(t, apptest.WithDemo(2), opt)
	tryTheDemo(t, s.Harness, nil, "en")
	s.Open(cyclePathOf(t, s, englishKitchen, upcomingDelivery))
	spans.Reset()
	s.PostForm(t, strings.Replace(apptest.Form(t, s.Page().Body, "approve").Action, "/approve", "/reject", 1), url.Values{"note": {"More fish"}})
	s.Settle()

	got := stepsCounted(spans)
	slices.Sort(got)
	if want := []string{"plan_decided", "run_started"}; !slices.Equal(got, want) {
		t.Errorf("rejecting with a note, which plans again, counts %q, want %q", got, want)
	}
}

func TestTheDemosSpansAndLogsDontSayWhichKitchen(t *testing.T) {
	opt, spans := withSpans(t)
	s := apptest.NewScenario(t, apptest.WithDemo(2), opt)
	spans.Reset()
	logged := len(s.Logged())
	tryTheDemo(t, s.Harness, nil, "en")
	logsFridaysMealOut(s)
	s.Open("/plan")
	s.Submits("plan-around-it")
	s.Settle()
	s.Exec(t, "REVOKE SELECT ON profile FROM authenticated")
	s.Get(t, "/profile")

	ran := false
	for _, sp := range spans.GetSpans() {
		ran = ran || sp.Name == "run planning"
		for _, a := range sp.Attributes {
			if strings.Contains(a.Value.String(), firstEnglishKitchenUserID) {
				t.Errorf("%s span's %s names the kitchen", sp.Name, a.Key)
			}
		}
	}
	if !ran {
		t.Error("no planning Run's span to check")
	}
	lines := s.Logged()[logged:]
	if lines == "" {
		t.Error("no log line to check")
	}
	if strings.Contains(lines, firstEnglishKitchenUserID) {
		t.Errorf("a log line names the kitchen:\n%s", lines)
	}
}
