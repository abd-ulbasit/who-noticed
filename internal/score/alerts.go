package score

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The states of an alert, as a replay writes them.
const (
	pending = "pending"
	firing  = "firing"
)

// candidate is an alert of one rule that turned to firing in the window.
type candidate struct {
	rule     string
	labels   map[string]string
	after    time.Duration // of its first firing there, from the injection
	lookBack bool          // its rule looks back too far
	active   string        // why it was already there at the injection, or ""
}

// firedInWindow gives the alerts that turned to firing after the injection and no
// later than the end of the window, the earliest first. The window is counted
// from inject_start, as specs/README.md says. The manifest has a window_end too,
// but proof refuses a run in which the two differ.
func firedInWindow(run Side, l spec.Limits) []candidate {
	inject := run.Recording.Manifest.Times.InjectStart
	end := inject.Add(l.Window)
	lookBack := looksBack(run.Replay.Rules)
	var found []candidate
	for _, a := range run.Replay.Alerts {
		i := slices.IndexFunc(a.Changes, func(c result.Change) bool {
			return c.State == firing && c.At.After(inject) && !c.At.After(end)
		})
		if i < 0 {
			continue
		}
		// Rules that look back are compared only with each other.
		var same []result.Alert
		for _, other := range run.Replay.Alerts {
			if lookBack[other.Rule] == lookBack[a.Rule] && maps.Equal(other.Labels, a.Labels) {
				same = append(same, other)
			}
		}
		found = append(found, candidate{
			rule: a.Rule, labels: a.Labels, lookBack: lookBack[a.Rule],
			// Two times are the same moment if they agree to the millisecond.
			after:  a.Changes[i].At.Sub(inject).Truncate(time.Millisecond),
			active: activeAtInjection(same, inject, a.Changes[i].At),
		})
	}
	slices.SortFunc(found, earlier)
	return found
}

// earlier orders alerts as a verdict picks them: by time, then critical, warning
// and the rest, then by name, then by labels. The rule comes last, only so that
// the order in which the alerts were given never matters.
func earlier(a, b candidate) int {
	rank := func(c candidate) int {
		switch c.labels["severity"] {
		case "critical":
			return 0
		case "warning":
			return 1
		}
		return 2
	}
	return cmp.Or(
		cmp.Compare(a.after, b.after),
		cmp.Compare(rank(a), rank(b)),
		strings.Compare(a.labels["alertname"], b.labels["alertname"]),
		labels.Compare(labels.FromMap(a.labels), labels.FromMap(b.labels)),
		strings.Compare(a.rule, b.rule),
	)
}

// activeAtInjection says whether one of these alerts, which all have the same
// labels, was pending or firing at the injection. If so, it says whether that
// lasted until the firing at fired, or all of them let go in between.
func activeAtInjection(same []result.Alert, inject, fired time.Time) string {
	active := func(at time.Time) bool {
		return slices.ContainsFunc(same, func(a result.Alert) bool { return wasIn(a.Changes, at, at, pending, firing) })
	}
	if !active(inject) {
		return ""
	}
	for _, a := range same {
		for _, c := range a.Changes {
			if c.At.After(inject) && !c.At.After(fired) && !active(c.At) {
				return "active at the injection, cleared, fired later"
			}
		}
	}
	return "active since before the injection"
}

// wasIn says whether an alert was in one of states at any time from from to to,
// both included. The changes are in the order of their times.
func wasIn(changes []result.Change, from, to time.Time, states ...string) bool {
	state := "" // the one at from: that of the last change up to it
	for _, c := range changes {
		switch {
		case !c.At.After(from):
			state = c.State
		case !c.At.After(to) && slices.Contains(states, c.State):
			return true
		}
	}
	return slices.Contains(states, state)
}

// looksBack gives the ids of the rules that look back too far to be judged.
func looksBack(rules []result.Rule) map[string]bool {
	found := map[string]bool{}
	for _, r := range rules {
		isLookBack := func(reason result.Reason) bool { return reason.Kind == "look_back" }
		found[r.ID] = slices.ContainsFunc(r.CannotBeJudged, isLookBack)
	}
	return found
}
