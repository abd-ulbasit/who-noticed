package score

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// fitQuiet sorts the quiet runs into those that fit and those that do not, both
// in the order of their ids.
func fitQuiet(in Input) (used []Side, refused []result.Refused) {
	all := slices.SortedStableFunc(slices.Values(in.Quiet), func(a, b Side) int {
		return strings.Compare(a.Recording.Manifest.ID, b.Recording.Manifest.ID)
	})
	refused = []result.Refused{}
	seen := map[string]bool{}
	for _, q := range all {
		id := q.Recording.Manifest.ID
		if reasons := misfits(in, q, seen[id]); len(reasons) > 0 {
			refused = append(refused, result.Refused{ID: id, Reasons: reasons})
		} else {
			used = append(used, q)
		}
		seen[id] = true
	}
	return used, refused
}

// misfits gives every reason why a quiet run does not fit, in a fixed order.
func misfits(in Input, q Side, twice bool) []result.Reason {
	var reasons []result.Reason
	add := func(kind, text string) { reasons = append(reasons, result.Reason{Kind: kind, Text: text}) }
	manifest := q.Recording.Manifest
	if !(spec.Fault{ID: manifest.Fault.ID}).Quiet() {
		add("not_quiet", fmt.Sprintf("it is a run of fault %q", manifest.Fault.ID))
	}
	if twice {
		add("twice", "the same run was given before")
	}
	reasons = append(reasons, runProblems(q, in.Limits)...)
	if manifest.BedSHA256 != in.Run.Recording.Manifest.BedSHA256 {
		add("bed", "another test bed")
	}
	// Only the check must be the same. A quiet run injects nothing.
	sameCheck := func(f spec.Fault) bool { return f.ID == in.Fault.ID && f.CheckSHA256() == in.Fault.CheckSHA256() }
	if !slices.ContainsFunc(q.Recording.Faults, sameCheck) {
		add("check", fmt.Sprintf("it did not run the check that fault %q has now", in.Fault.ID))
	}
	if q.Replay.Set.SHA256 != in.Run.Replay.Set.SHA256 {
		add("set", "replayed with another version of the rule set")
	}
	return reasons
}

// inQuiet gives the first of the quiet runs in which an alert like this one was
// in one of states, at any time from the healthy bed to the end of the window.
// "Like this one" is the same name, namespace and job. onlyLookBack says that
// there, every rule that had it so looks back too far. No run: id is "".
func inQuiet(used []Side, l spec.Limits, alert map[string]string, states ...string) (id string, onlyLookBack bool) {
	for _, q := range used {
		times := q.Recording.Manifest.Times
		lookBack := looksBack(q.Replay.Rules)
		found, onlyLookBack := false, true
		for _, other := range q.Replay.Alerts {
			// A label that is missing reads as empty.
			differs := func(name string) bool { return other.Labels[name] != alert[name] }
			if slices.ContainsFunc([]string{"alertname", "namespace", "job"}, differs) {
				continue
			}
			if wasIn(other.Changes, times.Healthy, times.InjectStart.Add(l.Window), states...) {
				found, onlyLookBack = true, onlyLookBack && lookBack[other.Rule]
			}
		}
		if found {
			return q.Recording.Manifest.ID, onlyLookBack
		}
	}
	return "", false
}
