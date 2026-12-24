package spec

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Limits are the numbers of the judge. specs/README.md says what each means.
type Limits struct {
	Format       int           `yaml:"format"`
	Window       time.Duration `yaml:"window"`
	Warmup       time.Duration `yaml:"warmup"`
	ClockWithin  time.Duration `yaml:"clock_within"`
	AfterWindow  time.Duration `yaml:"after_window"`
	AgreeWithin  time.Duration `yaml:"agree_within"`
	RepeatWithin time.Duration `yaml:"repeat_within"`
	LookBack     time.Duration `yaml:"look_back"`
	QuietRuns    int           `yaml:"quiet_runs"`
	Overload     struct {
		Before            time.Duration `yaml:"before"`
		MissedEvaluations float64       `yaml:"missed_evaluations"`
		SelfScrapeGap     time.Duration `yaml:"self_scrape_gap"`
		CPUWaiting5m      float64       `yaml:"cpu_waiting_5m"`
		EtcdCommit5m      time.Duration `yaml:"etcd_commit_5m"`
		EtcdCommitBefore  time.Duration `yaml:"etcd_commit_before"`
	} `yaml:"overload"`
	// The numbers of "Rules of our own" in specs/README.md. Nothing reads them yet.
	// The two counts are float64, because the library would cut 10.9 down to 10.
	NewRules struct {
		QuietRuns     float64 `yaml:"quiet_runs"`
		ScoredAtLeast float64 `yaml:"scored_at_least"`
		NamedAtLeast  float64 `yaml:"named_at_least"`
	} `yaml:"new_rules"`
	// The numbers of "Do we agree with BlindSpot?" in specs/README.md. The
	// comparison with BlindSpot (issue #94) reads them. Nothing else does.
	BlindSpot struct {
		Window        time.Duration `yaml:"window"`
		MedianWithin  time.Duration `yaml:"median_within"`
		FiredMoreThan float64       `yaml:"fired_more_than"`
	} `yaml:"blindspot"`
	// Metrics that are only shown after a failure, so that their absence proves nothing.
	OnFailureMetrics []struct {
		Name   string `yaml:"name"`
		Source string `yaml:"source"`
	} `yaml:"on_failure_metrics"`
}

// EtcdCommitQuery asks how long, in seconds, 99% of etcd's commits took at most
// in 5 minutes. etcd_commit_5m is a limit on its answer from a recording, and
// etcd_commit_before on its answer from the cluster before the injection. It
// stands here so that the two cannot come to ask different things.
const EtcdCommitQuery = `max(histogram_quantile(0.99, rate(etcd_disk_backend_commit_duration_seconds_bucket[5m])))`

// ReadLimits reads the limits. Every field has to be there.
func ReadLimits(path string) (Limits, error) {
	var l Limits
	// 0 is a real number for these two, so a missing one needs another value to show.
	l.Overload.MissedEvaluations = -1
	l.BlindSpot.FiredMoreThan = -1
	err := ReadStrict(path, &l, "format", "quiet_runs")
	if err == nil {
		err = l.problem()
	}
	if err != nil {
		return Limits{}, fmt.Errorf("reading limits %s: %w", path, err)
	}
	return l, nil
}

// problem says what is wrong with the first field that is. A field that was
// left out is zero, or nil, and is refused like a wrong one.
func (l Limits) problem() error {
	o, n, b := l.Overload, l.NewRules, l.BlindSpot
	// A limit that nothing can be over switches its check off. So the questions
	// are asked this way round, which .nan fails, and .inf is refused.
	for _, field := range []struct {
		name string
		ok   bool
	}{
		{"format", l.Format == 1},
		{"window", l.Window > 0},
		{"warmup", l.Warmup > 0},
		{"clock_within", l.ClockWithin > 0},
		{"agree_within", l.AgreeWithin > 0},
		// An alert at the very end of the window needs its partner recorded.
		{"after_window", l.AfterWindow > l.AgreeWithin},
		{"repeat_within", l.RepeatWithin > 0},
		{"look_back", l.LookBack > 0},
		{"quiet_runs", l.QuietRuns >= 1},
		{"overload.before", o.Before > 0},
		{"overload.missed_evaluations", o.MissedEvaluations >= 0 && !math.IsInf(o.MissedEvaluations, 1)},
		{"overload.self_scrape_gap", o.SelfScrapeGap > 0},
		// A share of time, so it is never over 1.
		{"overload.cpu_waiting_5m", o.CPUWaiting5m > 0 && o.CPUWaiting5m < 1},
		{"overload.etcd_commit_5m", o.EtcdCommit5m > 0},
		// A higher one would never stop a run that is not discarded anyway.
		{"overload.etcd_commit_before", o.EtcdCommitBefore > 0 && o.EtcdCommitBefore <= o.EtcdCommit5m},
		// Not fewer than a verdict needs.
		{"new_rules.quiet_runs", whole(n.QuietRuns) && n.QuietRuns >= float64(l.QuietRuns)},
		// Six outages are picked.
		{"new_rules.scored_at_least", whole(n.ScoredAtLeast) && n.ScoredAtLeast >= 1 && n.ScoredAtLeast <= 6},
		// A share. Every result reaches 0, so none would be bad.
		{"new_rules.named_at_least", n.NamedAtLeast > 0 && n.NamedAtLeast <= 1},
		// No alert of ours counts after the window.
		{"blindspot.window", b.Window > 0 && b.Window <= l.Window},
		{"blindspot.median_within", b.MedianWithin > 0},
		// It has to be exceeded, and no share is more than 1.
		{"blindspot.fired_more_than", b.FiredMoreThan >= 0 && b.FiredMoreThan < 1},
	} {
		if !field.ok {
			return fmt.Errorf("%s is missing or out of range", field.name)
		}
	}
	if l.OnFailureMetrics == nil {
		return errors.New("on_failure_metrics is missing. Write [] for none")
	}
	for i, m := range l.OnFailureMetrics {
		if m.Name == "" || m.Source == "" {
			return fmt.Errorf("on_failure_metrics[%d] needs a name and a source", i)
		}
	}
	return nil
}

// whole says whether x is a whole number. .inf and .nan are not.
func whole(x float64) bool { return x == math.Trunc(x) && !math.IsInf(x, 0) }
