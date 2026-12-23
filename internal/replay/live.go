package replay

import (
	"fmt"
	"maps"
	"time"

	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/rules"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// livePaths says whether the set is the one that ran live: every one of its group
// names is among the live ones. Then it gives for each name the path that
// Prometheus had the group in. That path, the group's name and its interval
// decide at which moments a group is evaluated, so the replay looks when the
// cluster looked. For any other set it gives nil.
//
// Group names that ran, with other rules under them, are refused: the replay
// would be compared with the live alerts of rules that it did not run.
func livePaths(set Set, live recording.Rules, p parser.Parser, interval time.Duration) (map[string]string, error) {
	ran := map[string][]recording.Group{}
	for _, g := range live.Groups {
		ran[g.Name] = append(ran[g.Name], g)
	}
	for _, g := range set.groups {
		if ran[g.Name] == nil {
			return nil, nil
		}
	}
	paths := map[string]string{}
	for _, g := range set.groups {
		if _, seen := paths[g.Name]; seen || len(ran[g.Name]) > 1 {
			return nil, fmt.Errorf("every group of the set has the name of a live one, but two groups are named %q, "+
				"so which of them ran cannot be told", g.Name)
		}
		if err := sameRules(g, ran[g.Name][0], p, g.interval(interval)); err != nil {
			return nil, fmt.Errorf("the recording ran other rules than group %q of %s has: %w "+
				"(a set of your own needs a group name that did not run)", g.Name, g.file, err)
		}
		paths[g.Name] = ran[g.Name][0].File
	}
	return paths, nil
}

// sameRules compares a group of the set with the live group of its name, rule by
// rule. Expressions are compared as Prometheus writes them after parsing, so
// their layout does not count.
func sameRules(g setGroup, live recording.Group, p parser.Parser, interval time.Duration) error {
	if interval.Seconds() != live.Interval {
		return fmt.Errorf("interval %v, %vs ran", interval, live.Interval)
	}
	if len(g.Rules) != len(live.Rules) {
		return fmt.Errorf("%d rules, %d ran", len(g.Rules), len(live.Rules))
	}
	for i, r := range g.Rules {
		ran := live.Rules[i]
		kind, name := "alerting", r.Alert
		if r.Record != "" {
			kind, name = "recording", r.Record
		}
		if kind != ran.Kind || name != ran.Name {
			return fmt.Errorf("rule %d is %s %q, %s %q ran", i, kind, name, ran.Kind, ran.Name)
		}
		var written [2]string
		for side, text := range []string{r.Expr, ran.Query} {
			expr, err := p.ParseExpr(text)
			if err != nil {
				return fmt.Errorf("parse %q of rule %d (%q): %w", text, i, name, err)
			}
			written[side] = expr.String()
		}
		switch {
		case written[0] != written[1]:
			return fmt.Errorf("rule %d (%q): another expression", i, name)
		case time.Duration(r.For).Seconds() != ran.Duration ||
			time.Duration(r.KeepFiringFor).Seconds() != ran.KeepFiringFor:
			return fmt.Errorf("rule %d (%q): another for or keep_firing_for", i, name)
		case !maps.Equal(rules.FromMaps(g.Labels, r.Labels).Map(), ran.Labels):
			return fmt.Errorf("rule %d (%q): other labels", i, name)
		}
	}
	return nil
}
