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
func addNotes(ctx context.Context, alertRules []result.Rule, p parser.Parser, queryable storage.Queryable, from, to time.Time) error {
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
	var selectors []*parser.VectorSelector
	parser.Inspect(expr, func(node parser.Node, _ []parser.Node) error {
		if selector, ok := node.(*parser.VectorSelector); ok {
			selectors = append(selectors, selector)
		}
		return nil
	})
	var notes []string
	for _, selector := range selectors {
		name := metricName(selector)
		// ALERTS has a series only for what has fired, so none is no news.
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

// metricName is the one name a selector asks for, or "" if it asks by pattern.
func metricName(selector *parser.VectorSelector) string {
	for _, m := range selector.LabelMatchers {
		if m.Name == labels.MetricName && m.Type == labels.MatchEqual {
			return m.Value
		}
	}
	return ""
}
