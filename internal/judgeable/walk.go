package judgeable

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql/parser"
)

// A recording rule is walked again on every path that reaches it. With rules that
// read each other the paths multiply beyond all patience, so one alert may walk
// only this many definitions.
const maxDefinitions = 10_000

// need is what a part of an expression needs.
type need struct {
	missing []string // metrics without which it has nothing to work with
	back    time.Duration
	notes   []string
}

func (n *need) add(m need) {
	n.missing = append(n.missing, m.missing...)
	n.back = max(n.back, m.back)
	n.notes = append(n.notes, m.notes...)
}

type checker struct {
	known   []string // metric names that were offered
	records []record
	limit   time.Duration
	walked  int // definitions walked for the alert at hand
}

// record is one recording rule of the set.
type record struct {
	name    string
	expr    parser.Expr
	reading bool // we are inside it, so reading it again would go in a circle
}

// knownNames are the names that were offered. The metadata announces a family:
// for a histogram x the series are x_bucket, x_sum and x_count.
func knownNames(series, announced []string) []string {
	// Prometheus writes these two itself, once an alert is pending.
	known := append([]string{"ALERTS", "ALERTS_FOR_STATE"}, series...)
	for _, name := range announced {
		for _, suffix := range []string{"", "_total", "_bucket", "_sum", "_count", "_created", "_info"} {
			known = append(known, name+suffix)
		}
	}
	return known
}

// calculated says whether a range or an offset is written as a calculation, such
// as [1d*3] or offset (2d). The parser leaves such a number at 0 and only the
// engine works it out, so walk would take a rule that looks back days for one
// that does not.
func calculated(expr parser.Expr) bool {
	found := false
	parser.Inspect(expr, func(node parser.Node, _ []parser.Node) error {
		switch node := node.(type) {
		case *parser.VectorSelector:
			found = found || node.OriginalOffsetExpr != nil
		case *parser.MatrixSelector:
			found = found || node.RangeExpr != nil
		case *parser.SubqueryExpr:
			found = found || node.RangeExpr != nil || node.OriginalOffsetExpr != nil
		}
		return nil
	})
	return found
}

// walk says what a node needs: what all its parts need. One exception: "or" has
// something to work with if one side has. How far back it looks has no such
// exception, because both sides are read.
func (c *checker) walk(node parser.Node) need {
	var n need
	var parts []need
	for child := range parser.ChildrenIter(node) {
		part := c.walk(child)
		parts = append(parts, part)
		n.add(part)
	}
	switch node := node.(type) {
	case *parser.BinaryExpr:
		if node.Op == parser.LOR && len(n.missing) > 0 && (len(parts[0].missing) == 0 || len(parts[1].missing) == 0) {
			n.notes = append(n.notes, "one side of an or does without "+strings.Join(sortedOnce(n.missing), ", "))
			n.missing = nil
		}
	case *parser.VectorSelector:
		n = c.selector(node)
		n.back = c.reach(n.back, node.OriginalOffset, node.Timestamp, node.StartOrEnd)
	case *parser.MatrixSelector:
		n.back += node.Range
	case *parser.SubqueryExpr:
		n.back = c.reach(n.back+node.Range, node.OriginalOffset, node.Timestamp, node.StartOrEnd)
	}
	return n
}

// reach moves back by the offset, if that goes into the past. A fixed time (@)
// can be any age, so with one the result is the limit at least.
func (c *checker) reach(back, offset time.Duration, at *int64, startOrEnd parser.ItemType) time.Duration {
	back += max(offset, 0)
	if at != nil || startOrEnd != 0 {
		return max(back, c.limit)
	}
	return back
}

// selector needs one name that it matches to be offered, or to be recorded by a
// rule of the set that has what it needs.
func (c *checker) selector(s *parser.VectorSelector) need {
	offered := slices.ContainsFunc(c.known, func(name string) bool { return matchesName(s, name) })
	var n need
	for i, r := range c.records {
		if r.reading || !matchesName(s, r.name) || c.walked > maxDefinitions {
			continue // past the limit Check gives an error, so what is left does not matter
		}
		c.walked++
		c.records[i].reading = true
		definition := c.walk(r.expr)
		c.records[i].reading = false
		offered = offered || len(definition.missing) == 0
		n.add(definition)
	}
	if offered {
		n.missing = nil
	} else if len(n.missing) == 0 {
		// No definition to blame, so name the metric that was asked for.
		n.missing = []string{cmp.Or(s.Name, s.String())}
	}
	return n
}

// matchesName says whether a metric of this name can be what the selector reads.
// Its other labels are not looked at.
func matchesName(s *parser.VectorSelector, name string) bool {
	for _, m := range s.LabelMatchers {
		if m.Name == labels.MetricName && !m.Matches(name) {
			return false
		}
	}
	return true
}
