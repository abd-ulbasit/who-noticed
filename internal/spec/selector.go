package spec

import (
	"errors"
	"fmt"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql/parser"
)

// Selector is a PromQL series selector without a metric name, such as
// {job="kube-scheduler"}. It is matched against the labels of an alert.
type Selector struct {
	Text     string // as written
	matchers []*labels.Matcher
}

// ParseSelector reads a selector and refuses one that could fit almost any alert.
func ParseSelector(text string) (Selector, error) {
	matchers, err := parser.NewParser(parser.Options{}).ParseMetricSelector(text)
	if err == nil {
		err = tooOpen(matchers)
	}
	if err != nil {
		return Selector{}, fmt.Errorf("selector %q: %w", text, err)
	}
	return Selector{Text: text, matchers: matchers}, nil
}

// The parser alone accepts {} and {job=~".*"}, so at least one label="value" is
// asked for.
func tooOpen(matchers []*labels.Matcher) error {
	exact := false
	for _, m := range matchers {
		if m.Name == labels.MetricName {
			return errors.New("it has a metric name, and alerts have none")
		}
		exact = exact || m.Type == labels.MatchEqual && m.Value != ""
	}
	if !exact {
		return errors.New(`it needs at least one label="value"`)
	}
	return nil
}

// Matches says whether all matchers fit. A label that is missing is "".
func (s Selector) Matches(alert map[string]string) bool {
	for _, m := range s.matchers {
		if !m.Matches(alert[m.Name]) {
			return false
		}
	}
	return len(s.matchers) > 0 // a Selector that was never parsed fits nothing
}

func selectors(field string, texts []string) ([]Selector, error) {
	var all []Selector
	for i, text := range texts {
		s, err := ParseSelector(text)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", field, i, err)
		}
		all = append(all, s)
	}
	return all, nil
}
