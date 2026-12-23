package scorecase

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
)

func theCase(t *testing.T, name string) Case {
	t.Helper()
	for _, c := range readScores(t) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no case %q", name)
	return Case{}
}

// rightScore is what target-after-consequence expects, as a scorer would give it.
func rightScore() result.Score {
	critical := 360.0
	return result.Score{
		Scored:                  true,
		Verdict:                 "named",
		VerdictIfPendingCounted: "symptom",
		EarnedBy:                &result.Earned{Rule: "SchedulerGone", Severity: "warning", Seconds: 720},
		AnyCriticalSeconds:      &critical,
		Compared:                2,
		QuietUsed:               []string{"quiet1", "quiet2", "quiet3"},
		New: []result.NewAlert{
			{Rule: "PodStuck", Is: "consequence"},
			{Rule: "SchedulerGone", Is: "target", PendingInQuietRun: true},
		},
		LeftOut: []result.LeftOut{{Rule: "SlowDisk", Why: "active since before the injection"}},
	}
}

func TestRightScoreHasNoDifference(t *testing.T) {
	if got := theCase(t, "target-after-consequence").Differences(rightScore()); len(got) > 0 {
		t.Errorf("differences %q, want none", got)
	}
}

// One change for each thing that a case asks. Each one has to show.
func TestEveryAnswerIsCompared(t *testing.T) {
	c := theCase(t, "target-after-consequence")
	later := 721.0
	for name, change := range map[string]func(s *result.Score){
		"not scored":          func(s *result.Score) { s.Scored = false },
		"a problem":           func(s *result.Score) { s.Problems = []result.Reason{{Kind: "overload"}} },
		"verdict":             func(s *result.Score) { s.Verdict = "symptom" },
		"pending verdict":     func(s *result.Score) { s.VerdictIfPendingCounted = "named" },
		"another earned it":   func(s *result.Score) { s.EarnedBy.Rule = "PodStuck" },
		"another severity":    func(s *result.Score) { s.EarnedBy.Severity = "critical" },
		"no severity":         func(s *result.Score) { s.EarnedBy.Severity = "" },
		"a millisecond later": func(s *result.Score) { s.EarnedBy.Seconds = 720.001 },
		"no critical":         func(s *result.Score) { s.AnyCriticalSeconds = nil },
		"critical later":      func(s *result.Score) { s.AnyCriticalSeconds = &later },
		"unjudged match":      func(s *result.Score) { s.UnjudgedMatch = &result.Earned{Rule: "SlowDisk"} },
		"target changed":      func(s *result.Score) { s.TargetChanged = true },
		"new is missing":      func(s *result.Score) { s.New = s.New[:1] },
		"new twice":           func(s *result.Score) { s.New = append(s.New, s.New[0]) },
		"new is another":      func(s *result.Score) { s.New[0].Is = "other" },
		"not marked pending":  func(s *result.Score) { s.New[1].PendingInQuietRun = false },
		"another reason":      func(s *result.Score) { s.LeftOut[0].Why = "severity none" },
		"left out twice":      func(s *result.Score) { s.LeftOut = append(s.LeftOut, s.LeftOut[0]) },
		"cannot be judged":    func(s *result.Score) { s.CannotBeJudged = []result.Unjudged{{Rule: "SlowDisk"}} },
		"compared":            func(s *result.Score) { s.Compared = 0 },
		"a quiet run unused":  func(s *result.Score) { s.QuietUsed = s.QuietUsed[:2] },
		"a quiet run refused": func(s *result.Score) {
			s.QuietRefused = []result.Refused{{ID: "quiet3", Reasons: []result.Reason{{Kind: "bed"}}}}
		},
	} {
		changed := rightScore()
		change(&changed)
		if got := c.Differences(changed); len(got) != 1 {
			t.Errorf("%s: differences %q, want one", name, got)
		}
	}
}

func TestOrderOfQuietRunsMeansNothing(t *testing.T) {
	right := rightScore()
	right.QuietUsed = []string{"quiet3", "quiet1", "quiet2"}
	if got := theCase(t, "target-after-consequence").Differences(right); len(got) > 0 {
		t.Errorf("differences %q, want none", got)
	}
}

func TestRunThatIsNotScored(t *testing.T) {
	c := theCase(t, "overloaded")
	right := result.Score{
		Compared:  2,
		QuietUsed: []string{"quiet1", "quiet2", "quiet3"},
		Problems:  []result.Reason{{Kind: "overload", Text: "CPU"}, {Kind: "overload", Text: "etcd"}},
	}
	if got := c.Differences(right); len(got) > 0 {
		t.Errorf("differences %q, want none", got)
	}
	right.Verdict = "named"
	if got := c.Differences(right); len(got) != 1 {
		t.Errorf("with a verdict: differences %q, want one", got)
	}
}

func TestRefusedQuietRunIsNotExpectedAsUsed(t *testing.T) {
	c := theCase(t, "overloaded")
	c.Want.QuietRefused = map[string][]string{"quiet3": {"bed", "check"}}
	c.Want.quietUsed = used(c.Input.Quiet, c.Want.QuietRefused)
	got := result.Score{
		Compared:  2,
		QuietUsed: []string{"quiet1", "quiet2"},
		QuietRefused: []result.Refused{{ID: "quiet3", Reasons: []result.Reason{
			{Kind: "bed"}, {Kind: "check"}, {Kind: "check"},
		}}},
		Problems: []result.Reason{{Kind: "overload"}},
	}
	if differences := c.Differences(got); len(differences) > 0 {
		t.Errorf("differences %q, want none", differences)
	}
}

// The severity that is shown is that of the alert that earned the verdict. An
// alert without one is shown as "unset".
func TestSeverityOfAnAlertWithoutOneIsUnset(t *testing.T) {
	want := strings.Replace(scored, "earned_by: none", "earned_by: A", 1)
	cases, err := ReadAll(written(t, "", strings.Replace(good, notScored, want, 1)))
	if err != nil {
		t.Fatal(err)
	}
	for severity, right := range map[string]bool{"unset": true, "": false, "warning": false} {
		got := result.Score{EarnedBy: &result.Earned{Rule: "A", Severity: severity}}
		differs := slices.ContainsFunc(cases[0].Differences(got), func(d string) bool {
			return strings.HasPrefix(d, "got severity")
		})
		if differs == right {
			t.Errorf("severity %q: differs %t", severity, differs)
		}
	}
}

// Scorers that are not one: each case has to tell them apart from a right one by
// the answer itself. So they are given the bookkeeping that a right one would have.
func TestScorersThatKnowNothingPassNoCase(t *testing.T) {
	for name, scorer := range map[string]func(score.Input) result.Score{
		// No case here has silent as its right answer. One that does has to be
		// named here as an exception for this scorer.
		"always silent": func(score.Input) result.Score {
			return result.Score{Scored: true, Verdict: "silent", VerdictIfPendingCounted: "silent"}
		},
		"says nothing": func(score.Input) result.Score { return result.Score{} },
		"not written":  score.Score,
	} {
		for _, c := range readScores(t) {
			got := scorer(c.Input)
			got.Compared, got.QuietUsed = c.Input.Run.Agreement.Compared, used(c.Input.Quiet, nil)
			differences := c.Differences(got)
			if !slices.ContainsFunc(differences, func(d string) bool {
				return strings.HasPrefix(d, "got scored:") || strings.HasPrefix(d, "got not_scored:") ||
					strings.HasPrefix(d, "got verdict:")
			}) {
				t.Errorf("%s: %s is not told apart by its answer: %q", c.Name, name, differences)
			}
		}
	}
}
