package agree

import (
	"fmt"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Overloaded says why the machine was too busy for the run to be believed: a
// number over its limit, or one without any data. Empty means it was not.
func Overloaded(n result.Load, l spec.Limits) []string {
	var problems []string
	for _, name := range n.Missing {
		problems = append(problems, name+" has no data")
	}
	o := l.Overload
	for _, number := range []struct {
		name      string
		is, limit float64
	}{
		{"missed_evaluations", n.MissedEvaluations, o.MissedEvaluations},
		{"self_scrape_gap_seconds", n.SelfScrapeGapSeconds, o.SelfScrapeGap.Seconds()},
		{"cpu_waiting_5m", n.CPUWaiting5m, o.CPUWaiting5m},
		{"etcd_commit_5m_seconds", n.EtcdCommit5mSeconds, o.EtcdCommit5m.Seconds()},
	} {
		if number.is > number.limit {
			problems = append(problems, fmt.Sprintf("%s is %v, over the limit of %v", number.name, number.is, number.limit))
		}
	}
	return problems
}
