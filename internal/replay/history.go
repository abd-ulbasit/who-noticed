package replay

import (
	"maps"
	"slices"
	"time"

	"github.com/prometheus/prometheus/rules"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// history is the changes of state of every alert: by the id of its rule, and then
// by its labels as one text.
type history map[string]map[string]*result.Alert

// look looks at the alerts of a rule after an evaluation, and writes down what
// changed.
func (h history) look(id string, at time.Time, rule *rules.AlertingRule) {
	if h[id] == nil {
		h[id] = map[string]*result.Alert{}
	}
	active := map[string]bool{}
	rule.ForEachActiveAlert(func(a *rules.Alert) {
		// Prometheus keeps a resolved alert for a while. It is not active.
		if a.State == rules.StateInactive {
			return
		}
		key := a.Labels.String()
		active[key] = true
		if h[id][key] == nil {
			h[id][key] = &result.Alert{Rule: id, Labels: a.Labels.Map()}
		}
		change(h[id][key], at, a.State.String())
	})
	for key, alert := range h[id] {
		if !active[key] {
			change(alert, at, rules.StateInactive.String())
		}
	}
}

func change(alert *result.Alert, at time.Time, state string) {
	if n := len(alert.Changes); n > 0 && alert.Changes[n-1].State == state {
		return
	}
	alert.Changes = append(alert.Changes, result.Change{At: at, State: state})
}

// alerts lists them in the order of the rules, then of their labels.
func (h history) alerts(inOrder []result.Rule) []result.Alert {
	all := []result.Alert{}
	for _, rule := range inOrder {
		for _, key := range slices.Sorted(maps.Keys(h[rule.ID])) {
			all = append(all, *h[rule.ID][key])
		}
	}
	return all
}
