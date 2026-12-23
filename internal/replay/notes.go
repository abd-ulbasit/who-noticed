package replay

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/storage"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// addNotes says beside each rule what may explain that it did not fire.
func addNotes(ctx context.Context, alertRules []result.Rule, set []result.SetRule, ran map[string]tally,
	p parser.Parser, queryable storage.Queryable, from, to time.Time) error {
	q, err := queryable.Querier(from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return err
	}
	defer q.Close()
	for i := range alertRules {
		rule := &alertRules[i]
		expr, err := p.ParseExpr(rule.Expr)
		if err != nil {
			return fmt.Errorf("parse %q of rule %s: %w", rule.Expr, rule.ID, err)
		}
		notes, err := unmatched(ctx, q, expr)
		if err != nil {
			return fmt.Errorf("look up the series of rule %s: %w", rule.ID, err)
		}
		rule.Notes = append(rule.Notes, notes...)
		notes, err = failedRecordings(p, expr, set, ran)
		if err != nil {
			return fmt.Errorf("look up the recording rules that rule %s reads: %w", rule.ID, err)
		}
		rule.Notes = append(rule.Notes, notes...)
		if rule.Failures > 0 {
			rule.Notes = append(rule.Notes, fmt.Sprintf("failed in %d of %d evaluations", rule.Failures, rule.Evaluations))
		}
	}
	return nil
}

// unmatched names the selectors of expr whose metric has series, of which the
// labels of the selector match none. Often the rule asks for a job under a name
// that this test bed does not use.
func unmatched(ctx context.Context, q storage.Querier, expr parser.Expr) ([]string, error) {
	var notes []string
	for _, selector := range selectorsOf(expr) {
		name := metricName(selector)
		// ALERTS has a series only for what was pending or firing, so none is no news.
		if name == "" || name == "ALERTS" || name == "ALERTS_FOR_STATE" {
			continue
		}
		byName := labels.MustNewMatcher(labels.MatchEqual, labels.MetricName, name)
		named := q.Select(ctx, false, nil, byName)
		if !named.Next() {
			if err := named.Err(); err != nil {
				return nil, err
			}
			continue // the metric is not there at all, which is judged elsewhere
		}
		matching := q.Select(ctx, false, nil, selector.LabelMatchers...)
		if matching.Next() {
			continue
		}
		if err := matching.Err(); err != nil {
			return nil, err
		}
		// Written without offset and @, which say when and not which series.
		plain := parser.VectorSelector{Name: selector.Name, LabelMatchers: selector.LabelMatchers}
		note := "no series matches " + plain.String()
		if !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	return notes, nil
}

// failedRecordings gives a note for each recording rule of the set that failed
// and that expr reads, directly or through another recording rule. The alert rule
// may then be silent for that reason, and no other line of the output says so.
func failedRecordings(p parser.Parser, expr parser.Expr, set []result.SetRule, ran map[string]tally) ([]string, error) {
	var notes []string
	read := map[string]bool{} // by id, so that rules that read each other end
	for todo := []parser.Expr{expr}; len(todo) > 0; todo = todo[1:] {
		for _, selector := range selectorsOf(todo[0]) {
			for _, rule := range set {
				if rule.Record == "" || read[rule.ID] || !canRead(selector, rule.Record) {
					continue
				}
				read[rule.ID] = true
				inner, err := p.ParseExpr(rule.Expr)
				if err != nil {
					return nil, fmt.Errorf("parse %q of rule %s: %w", rule.Expr, rule.ID, err)
				}
				todo = append(todo, inner)
				if t := ran[rule.ID]; t.failures > 0 {
					notes = append(notes, fmt.Sprintf("recording rule %s (%s) failed in %d of %d evaluations: %s",
						rule.ID, rule.Record, t.failures, t.evaluations, t.lastError))
				}
			}
		}
	}
	return notes, nil
}

func selectorsOf(expr parser.Expr) []*parser.VectorSelector {
	var selectors []*parser.VectorSelector
	parser.Inspect(expr, func(node parser.Node, _ []parser.Node) error {
		if selector, ok := node.(*parser.VectorSelector); ok {
			selectors = append(selectors, selector)
		}
		return nil
	})
	return selectors
}

// canRead says whether selector asks for series with this metric name.
func canRead(selector *parser.VectorSelector, name string) bool {
	for _, m := range selector.LabelMatchers {
		if m.Name == labels.MetricName && !m.Matches(name) {
			return false
		}
	}
	return true
}

// metricName is the one name a selector asks for, or "" if it asks by pattern.
func metricName(selector *parser.VectorSelector) string {
	for _, m := range selector.LabelMatchers {
		if m.Name == labels.MetricName && m.Type == labels.MatchEqual {
			return m.Value
		}
	}
	return ""
}
