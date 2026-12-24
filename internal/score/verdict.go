package score

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The reason of an alert that passes all else, but whose rule looks back too far.
const lookBackOnly = "cannot be judged"

// What an alert is about, as the fault file says.
const (
	isTarget      = "target"
	isConsequence = "consequence"
	isOther       = "other"
)

// judgement is what follows from the alerts, given what counts in a quiet run.
type judgement struct {
	verdict                 string
	earnedBy, unjudgedMatch *result.Earned
	newAlerts               []result.NewAlert
	leftOut                 []result.LeftOut
}

// judge puts every alert into new or left out and gives the verdict. The alerts
// are in the order in which they earn it, so the first of a kind is the one.
// quietStates are the states that make an alert of a quiet run count.
func judge(in Input, alerts []candidate, used []Side, quietStates ...string) judgement {
	j := judgement{newAlerts: []result.NewAlert{}, leftOut: []result.LeftOut{}}
	// The first new alert of any kind, of the target and of a consequence, and
	// the same two among those that only their rule keeps from being new.
	var first, target, consequence, unjudgedTarget, unjudgedConsequence *result.Earned
	for _, a := range alerts {
		is, selector := about(in.Fault, a.labels)
		earned := &result.Earned{Alert: a.labels["alertname"], Rule: a.rule, Severity: severity(a.labels),
			Seconds: a.after.Seconds(), Labels: a.labels, Matched: selector}
		why := whyLeftOut(a, used, in.Limits, quietStates...)
		if why != "" {
			j.leftOut = append(j.leftOut, result.LeftOut{Rule: a.rule, Labels: a.labels, Seconds: earned.Seconds, Why: why})
			if why == lookBackOnly && is == isTarget {
				unjudgedTarget = cmp.Or(unjudgedTarget, earned)
			}
			if why == lookBackOnly && is == isConsequence {
				unjudgedConsequence = cmp.Or(unjudgedConsequence, earned)
			}
			continue
		}
		pendingIn, _ := inQuiet(used, in.Limits, a.labels, pending)
		j.newAlerts = append(j.newAlerts, result.NewAlert{Rule: a.rule, Labels: a.labels, Seconds: earned.Seconds,
			Severity: earned.Severity, Is: is, PendingInQuietRun: pendingIn != ""})
		first = cmp.Or(first, earned)
		if is == isTarget {
			target = cmp.Or(target, earned)
		}
		if is == isConsequence {
			consequence = cmp.Or(consequence, earned)
		}
	}
	unjudged := cmp.Or(unjudgedTarget, unjudgedConsequence)
	switch {
	case target != nil:
		j.verdict, j.earnedBy = "named", target
	case consequence != nil:
		j.verdict, j.earnedBy, j.unjudgedMatch = "symptom", consequence, unjudged
	case first != nil:
		j.verdict, j.earnedBy, j.unjudgedMatch = "misleading", first, unjudged
	case unjudged != nil:
		j.verdict, j.earnedBy, j.unjudgedMatch = "unjudged", unjudged, unjudged
	default:
		j.verdict = "silent"
	}
	return j
}

// about says whether an alert fits the target, a consequence or neither, and
// which selector fits it. The target goes first.
func about(f spec.Fault, labels map[string]string) (is, selector string) {
	fits := func(s spec.Selector) bool { return s.Matches(labels) }
	if i := slices.IndexFunc(f.Target, fits); i >= 0 {
		return isTarget, f.Target[i].Text
	}
	for _, c := range f.Consequences {
		if i := slices.IndexFunc(c.Match, fits); i >= 0 {
			return isConsequence, c.Match[i].Text
		}
	}
	return isOther, ""
}

// whyLeftOut says why an alert does not count, or "" if it is new. It gives the
// first reason that fits, in the order of specs/README.md.
func whyLeftOut(a candidate, used []Side, l spec.Limits, quietStates ...string) string {
	// The check gives what it makes a name that starts with proof-.
	proofObject := func(value string) bool { return strings.HasPrefix(value, "proof-") }
	switch s := severity(a.labels); {
	case s == "info" || s == "none":
		return "severity " + s
	case slices.ContainsFunc(slices.Collect(maps.Values(a.labels)), proofObject):
		return "made by the check"
	case a.active != "":
		return a.active
	}
	if id, onlyLookBack := inQuiet(used, l, a.labels, quietStates...); id != "" {
		if onlyLookBack {
			return result.FiredInQuietRun + id + ", from a rule that cannot be judged"
		}
		return result.FiredInQuietRun + id
	}
	if a.lookBack {
		return lookBackOnly
	}
	return ""
}

func severity(labels map[string]string) string { return cmp.Or(labels["severity"], "unset") }

// firstCritical gives when the earliest new critical alert fired, or nil.
func firstCritical(alerts []result.NewAlert) *float64 {
	for _, a := range alerts {
		if a.Severity == "critical" {
			return &a.Seconds
		}
	}
	return nil
}

// cannotBeJudged lists the rules that cannot be judged on this recording, by id.
// A rule that only lacks a metric but fired is judged, and a note says so.
func cannotBeJudged(replay result.Replay) ([]result.Unjudged, []string) {
	list, notes := []result.Unjudged{}, []string{}
	lookBack := looksBack(replay.Rules)
	rules := slices.SortedFunc(slices.Values(replay.Rules), func(a, b result.Rule) int { return strings.Compare(a.ID, b.ID) })
	for _, r := range rules {
		if len(r.CannotBeJudged) == 0 {
			continue
		}
		// Fired at any time in the recording, not only in the window.
		fired := slices.ContainsFunc(replay.Alerts, func(a result.Alert) bool {
			return a.Rule == r.ID && slices.ContainsFunc(a.Changes, func(c result.Change) bool { return c.State == firing })
		})
		if fired && !lookBack[r.ID] {
			notes = append(notes, fmt.Sprintf("rule %s (%s) needs a missing metric but fired, so it is judged", r.ID, r.Alert))
			continue
		}
		list = append(list, result.Unjudged{Rule: r.ID, Alert: r.Alert, Fired: fired, Why: r.CannotBeJudged})
	}
	return list, notes
}
