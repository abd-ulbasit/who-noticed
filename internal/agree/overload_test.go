package agree_test

import (
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

func TestOverloaded(t *testing.T) {
	// Made-up limits, so that correcting the real ones does not move this test.
	var limits spec.Limits
	limits.Overload.MissedEvaluations = 2
	limits.Overload.SelfScrapeGap = 75 * time.Second
	limits.Overload.CPUWaiting5m = 0.5
	limits.Overload.EtcdCommit5m = 250 * time.Millisecond
	atLimit := result.Load{MissedEvaluations: 2, SelfScrapeGapSeconds: 75, CPUWaiting5m: 0.5, EtcdCommit5mSeconds: 0.25}

	for _, c := range []struct {
		name   string
		change func(*result.Load)
		want   []string
	}{
		{"at every limit", func(*result.Load) {}, nil},
		{"missed", func(l *result.Load) { l.MissedEvaluations = 3 }, []string{"missed_evaluations is 3, over the limit of 2"}},
		{"gap", func(l *result.Load) { l.SelfScrapeGapSeconds = 75.001 }, []string{"self_scrape_gap_seconds is 75.001, over the limit of 75"}},
		{"cpu", func(l *result.Load) { l.CPUWaiting5m = 0.51 }, []string{"cpu_waiting_5m is 0.51, over the limit of 0.5"}},
		{"etcd", func(l *result.Load) { l.EtcdCommit5mSeconds = 0.251 }, []string{"etcd_commit_5m_seconds is 0.251, over the limit of 0.25"}},
		// The same recording of fault 3, replayed on Apple silicon and on x86-64.
		{"on Apple silicon", func(l *result.Load) { l.EtcdCommit5mSeconds = 0.3065600000000001 }, []string{"etcd_commit_5m_seconds is 0.30656, over the limit of 0.25"}},
		{"on x86-64", func(l *result.Load) { l.EtcdCommit5mSeconds = 0.30656000000000116 }, []string{"etcd_commit_5m_seconds is 0.30656, over the limit of 0.25"}},
		// Only the text is rounded, and to the nearest: these two are over the limit by less than it shows.
		{"just over", func(l *result.Load) { l.EtcdCommit5mSeconds = 0.2500001 }, []string{"etcd_commit_5m_seconds is 0.25, over the limit of 0.25"}},
		{"rounded up", func(l *result.Load) { l.CPUWaiting5m = 0.5000006 }, []string{"cpu_waiting_5m is 0.500001, over the limit of 0.5"}},
		// The producer gives 0 for a number without data.
		{"no data", func(l *result.Load) {
			l.CPUWaiting5m, l.MissedEvaluations = 0, 3
			l.Missing = []string{"cpu_waiting_5m"}
		}, []string{"cpu_waiting_5m has no data", "missed_evaluations is 3, over the limit of 2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			load := atLimit
			c.change(&load)
			if got := agree.Overloaded(load, limits); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
