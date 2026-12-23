// Package judgeable says which alert rules of a set cannot be judged on one
// recording: they need a metric that nothing in the cluster offered, or they look
// back further than a young cluster can answer. It exists so that such a rule is
// listed instead of counted as silent. If it were wrong, a rule set would be
// called silent about an outage it had no way to see, or a rule that could have
// fired would be excused.
package judgeable

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/prometheus/promql/parser"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// Finding is what stands in the way of judging one alert rule.
type Finding struct {
	Reasons  []result.Reason // none: it can be judged
	LookBack time.Duration   // how far back the expression reads
	Notes    []string        // for people, not reasons
}

// Check looks at every alert rule of a set and gives a finding for each id.
// series are the metric names in the data. announced are the names in the
// metadata and under on_failure_metrics in limits.yaml. A rule that looks back
// limit or further cannot be judged. What cannot be worked out is an error, never
// a finding.
func Check(set []result.SetRule, series, announced []string, limit time.Duration) (map[string]Finding, error) {
	c := checker{known: knownNames(series, announced), limit: limit}
	alerts := map[string]parser.Expr{}
	p := parser.NewParser(parser.Options{})
	for _, rule := range set {
		expr, err := p.ParseExpr(rule.Expr)
		if err != nil {
			return nil, fmt.Errorf("parse the expression of rule %s: %w", rule.ID, err)
		}
		if calculated(expr) {
			return nil, fmt.Errorf("rule %s: a range or offset in %s is written as a calculation, which is not worked out here", rule.ID, rule.Expr)
		}
		if rule.Record != "" {
			c.records = append(c.records, record{name: rule.Record, expr: expr})
		} else {
			alerts[rule.ID] = expr
		}
	}
	// Only now, because an alert may read a recording rule that comes after it.
	found := map[string]Finding{}
	for id, expr := range alerts {
		c.walked = 0
		found[id] = c.finding(c.walk(expr))
		if c.walked > maxDefinitions {
			return nil, fmt.Errorf("rule %s: it reads more than %d definitions of recording rules, one path after another", id, maxDefinitions)
		}
	}
	return found, nil
}

// Notes are the notes of a finding, and two that need the times of the run. wait
// is the "for" of the rule. before is how much the recording has before the
// injection.
func Notes(f Finding, wait, before, window time.Duration) []string {
	notes := append([]string{}, f.Notes...)
	if f.LookBack > before {
		notes = append(notes, fmt.Sprintf("looks back %s, the recording has %s before the injection", f.LookBack, before))
	}
	if wait > window {
		notes = append(notes, fmt.Sprintf("waits %s, longer than the window", wait))
	}
	return notes
}

func (c *checker) finding(n need) Finding {
	// Empty lists, not nil: they go into a file that refuses null.
	f := Finding{Reasons: []result.Reason{}, LookBack: n.back, Notes: sortedOnce(n.notes)}
	if len(n.missing) > 0 {
		text := "nothing offered " + strings.Join(sortedOnce(n.missing), ", ")
		f.Reasons = append(f.Reasons, result.Reason{Kind: "missing_metric", Text: text})
	}
	if n.back >= c.limit {
		text := fmt.Sprintf("looks back %s, too long for a young cluster", n.back)
		f.Reasons = append(f.Reasons, result.Reason{Kind: "look_back", Text: text})
	}
	return f
}

func sortedOnce(texts []string) []string {
	sorted := append([]string{}, texts...)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}
