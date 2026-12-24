package spec

import (
	"os"
	"strings"
	"testing"
	"time"
)

const testLimits = "testdata/limits.yaml"

func TestReadLimits(t *testing.T) {
	l, err := ReadLimits(testLimits)
	if err != nil {
		t.Fatal(err)
	}
	if l.Format != 1 || l.Window != time.Hour || l.Warmup != 2*time.Minute || l.ClockWithin != 3*time.Second ||
		l.AfterWindow != 5*time.Second || l.AgreeWithin != 4*time.Second || l.RepeatWithin != 13*time.Second ||
		l.LookBack != 6*time.Hour || l.QuietRuns != 7 {
		t.Errorf("wrong values: %+v", l)
	}
	o := l.Overload
	if o.Before != 8*time.Minute || o.MissedEvaluations != 9 || o.SelfScrapeGap != 10*time.Second ||
		o.CPUWaiting5m != 0.11 || o.EtcdCommit5m != 12*time.Millisecond ||
		o.EtcdCommitBefore != 11*time.Millisecond {
		t.Errorf("wrong overload limits: %+v", o)
	}
	n := l.NewRules
	if n.QuietRuns != 12 || n.ScoredAtLeast != 3 || n.NamedAtLeast != 0.33 {
		t.Errorf("wrong numbers for our rules: %+v", n)
	}
	b := l.BlindSpot
	if b.Window != 14*time.Minute || b.MedianWithin != 17*time.Second || b.FiredMoreThan != 0.22 {
		t.Errorf("wrong numbers for BlindSpot: %+v", b)
	}
	if len(l.OnFailureMetrics) != 1 || l.OnFailureMetrics[0].Name != "errors_total" || l.OnFailureMetrics[0].Source == "" {
		t.Errorf("wrong metrics: %+v", l.OnFailureMetrics)
	}
}

// The values are the judge's business, so only that the file is accepted is asked here.
func TestReadLimitsAcceptsTheRealFile(t *testing.T) {
	if _, err := ReadLimits("../../specs/limits.yaml"); err != nil {
		t.Error(err)
	}
}

// The numbers of BlindSpot are the exception: specs/README.md also says them in
// words, so a change in limits.yaml alone would leave the two apart.
func TestTheRealFileHasTheNumbersOfBlindSpot(t *testing.T) {
	l, err := ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	b := l.BlindSpot
	if b.Window != 30*time.Minute || b.MedianWithin != 5*time.Minute || b.FiredMoreThan != 0.5 {
		t.Errorf("specs/README.md says 30 minutes, 5 minutes and more than half, the file has %+v", b)
	}
}

// specs/README.md says these in words too.
func TestTheRealFileHasTheNumbersOfOurRules(t *testing.T) {
	l, err := ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	n := l.NewRules
	if n.QuietRuns != 10 || n.ScoredAtLeast != 4 || n.NamedAtLeast != 0.5 {
		t.Errorf("specs/README.md says 10 quiet runs, 4 outages and half, the file has %+v", n)
	}
}

func TestReadLimitsAllowsTheEdgesOfOurRules(t *testing.T) {
	edges := []struct{ old, new string }{
		// As many quiet runs as a verdict needs, which is quiet_runs at the top.
		{"quiet_runs: 12", "quiet_runs: 7"},
		{"scored_at_least: 3", "scored_at_least: 1"},
		{"scored_at_least: 3", "scored_at_least: 6"},
		{"named_at_least: 0.33", "named_at_least: 1"},
	}
	for _, edge := range edges {
		path := write(t, "limits.yaml", change(t, testLimits, edge.old, edge.new))
		if _, err := ReadLimits(path); err != nil {
			t.Error(err)
		}
	}
}

func TestReadLimitsAllowsNoMissedEvaluation(t *testing.T) {
	path := write(t, "limits.yaml", change(t, testLimits, "missed_evaluations: 9", "missed_evaluations: 0"))
	if _, err := ReadLimits(path); err != nil {
		t.Error(err)
	}
}

// The limit before the injection may be as high as the limit of the whole run.
func TestReadLimitsAllowsTheSameEtcdLimitBefore(t *testing.T) {
	path := write(t, "limits.yaml", change(t, testLimits, "etcd_commit_before: 11ms", "etcd_commit_before: 12ms"))
	if _, err := ReadLimits(path); err != nil {
		t.Error(err)
	}
}

// The comparison with BlindSpot may look as long as the run does.
func TestReadLimitsAllowsTheWholeWindowForBlindSpot(t *testing.T) {
	path := write(t, "limits.yaml", change(t, testLimits, "window: 14m", "window: 1h"))
	if _, err := ReadLimits(path); err != nil {
		t.Error(err)
	}
}

// More than none of their trials: one that fired is then enough.
func TestReadLimitsAllowsAShareOfNone(t *testing.T) {
	path := write(t, "limits.yaml", change(t, testLimits, "fired_more_than: 0.22", "fired_more_than: 0"))
	if _, err := ReadLimits(path); err != nil {
		t.Error(err)
	}
}

func TestReadLimitsRefusesAMissingLine(t *testing.T) {
	text, err := os.ReadFile(testLimits)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(strings.TrimSpace(string(text)), "\n")
	for i, line := range lines {
		path := write(t, "limits.yaml", strings.Join(lines[:i], "")+strings.Join(lines[i+1:], ""))
		if _, err := ReadLimits(path); err == nil {
			t.Errorf("accepted without the line %q", line)
		}
	}
}

// A window of 0 is also under blindspot.window, and that refusal has the word
// "window" in it too. So the whole reason is compared here.
func TestReadLimitsRefusesAWindowOfNone(t *testing.T) {
	path := write(t, "limits.yaml", change(t, testLimits, "window: 1h", "window: 0s"))
	_, err := ReadLimits(path)
	want := "reading limits " + path + ": window is missing or out of range"
	if err == nil || err.Error() != want {
		t.Errorf("error is %v, want %q", err, want)
	}
}

func TestReadLimitsRefuses(t *testing.T) {
	tests := []struct{ old, new, says string }{
		{"format: 1", "format: 1\nextra: 1", "extra"},
		{"  before: 8m", "  before: 8m\n  disk: 1", "disk"},
		{"format: 1", "format: 1\n---\nformat: 1", "second YAML document"},
		{"format: 1", "format: 2", "format"},
		{"format: 1", "format: 1.5", "format"},
		{"warmup: 2m", "warmup: -2m", "warmup"},
		{"clock_within: 3s", "clock_within: 0s", "clock_within"},
		{"look_back: 6h", "look_back: 0s", "look_back"},
		{"after_window: 5s", "after_window: 4s", "after_window"},
		{"agree_within: 4s", "agree_within: 0s", "agree_within"},
		{"repeat_within: 13s", "repeat_within: 0s", "repeat_within"},
		{"quiet_runs: 7", "quiet_runs: 0", "quiet_runs"},
		{"quiet_runs: 7", "quiet_runs: 2.9", "quiet_runs"},
		{"before: 8m", "before: 0s", "overload.before"},
		{"missed_evaluations: 9", "missed_evaluations: -1", "overload.missed_evaluations"},
		{"missed_evaluations: 9", "missed_evaluations: .nan", "overload.missed_evaluations"},
		{"missed_evaluations: 9", "missed_evaluations: .inf", "overload.missed_evaluations"},
		{"self_scrape_gap: 10s", "self_scrape_gap: 0s", "overload.self_scrape_gap"},
		{"cpu_waiting_5m: 0.11", "cpu_waiting_5m: 0", "overload.cpu_waiting_5m"},
		// Nothing is over a limit that is not a number, so every run would pass it.
		{"cpu_waiting_5m: 0.11", "cpu_waiting_5m: .nan", "overload.cpu_waiting_5m"},
		// It is a share of time, so it is never over 1.
		{"cpu_waiting_5m: 0.11", "cpu_waiting_5m: 1", "overload.cpu_waiting_5m"},
		{"cpu_waiting_5m: 0.11", "cpu_waiting_5m: .inf", "overload.cpu_waiting_5m"},
		{"etcd_commit_5m: 12ms", "etcd_commit_5m: 0s", "overload.etcd_commit_5m"},
		{"etcd_commit_before: 11ms", "etcd_commit_before: 0s", "overload.etcd_commit_before"},
		// Higher than etcd_commit_5m, it would stop no run that is not discarded anyway.
		{"etcd_commit_before: 11ms", "etcd_commit_before: 13ms", "overload.etcd_commit_before"},
		// Fewer quiet runs than a verdict needs.
		{"quiet_runs: 12", "quiet_runs: 6", "new_rules.quiet_runs"},
		// A count in the block would be cut down to 10, and no count is endless.
		{"quiet_runs: 12", "quiet_runs: 10.9", "new_rules.quiet_runs"},
		{"quiet_runs: 12", "quiet_runs: .inf", "new_rules.quiet_runs"},
		{"scored_at_least: 3", "scored_at_least: 0", "new_rules.scored_at_least"},
		// Only six outages are picked.
		{"scored_at_least: 3", "scored_at_least: 7", "new_rules.scored_at_least"},
		{"scored_at_least: 3", "scored_at_least: 3.5", "new_rules.scored_at_least"},
		// Every share is at least 0, so no result would be bad.
		{"named_at_least: 0.33", "named_at_least: 0", "new_rules.named_at_least"},
		{"named_at_least: 0.33", "named_at_least: 1.1", "new_rules.named_at_least"},
		{"named_at_least: 0.33", "named_at_least: .nan", "new_rules.named_at_least"},
		{"window: 14m", "window: 0s", "blindspot.window"},
		// No alert of ours counts after the window.
		{"window: 14m", "window: 1h1s", "blindspot.window"},
		{"median_within: 17s", "median_within: 0s", "blindspot.median_within"},
		{"fired_more_than: 0.22", "fired_more_than: -0.1", "blindspot.fired_more_than"},
		// No share is more than all, so it would never fire there.
		{"fired_more_than: 0.22", "fired_more_than: 1", "blindspot.fired_more_than"},
		{"fired_more_than: 0.22", "fired_more_than: .nan", "blindspot.fired_more_than"},
		{"name: errors_total, ", "", "on_failure_metrics[0]"},
		{`, source: "https://example.com/errors.go"`, "", "on_failure_metrics[0]"},
		{"[{name", "[~, {name", "on_failure_metrics[0] is empty"},
	}
	for _, test := range tests {
		path := write(t, "limits.yaml", change(t, testLimits, test.old, test.new))
		_, err := ReadLimits(path)
		refused(t, err, path, test.says)
	}
}
