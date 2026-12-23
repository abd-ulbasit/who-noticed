package replay

// What the output says about rules that could not be evaluated.

import (
	"reflect"
	"strings"
	"testing"
)

func TestRuleThatFailsSometimes(t *testing.T) {
	// A second series of up makes the rule fail, for as long as it is seen: until
	// 5 minutes after its last sample. That is 19 evaluations, twice.
	series := samples{`up{job="s", i="1"}`: always(1), `x{job="s"}`: always(1),
		`up{job="s", i="2"}`: during(0, 5*minute), `up{job="s", i="3"}`: during(10*minute, 15*minute)}

	replay := run(t, recorded(t, series), `groups:
- name: a
  rules:
  - alert: Broken
    expr: x + on (job) up
`)

	rule := replay.Rules[0]
	if rule.Evaluations != 60 || rule.Failures != 38 {
		t.Errorf("%d failures in %d evaluations, want 38 in 60", rule.Failures, rule.Evaluations)
	}
	// The last error is kept, not the first.
	if !strings.Contains(rule.LastError, `i="3"`) || strings.Contains(rule.LastError, `i="2"`) {
		t.Errorf("last error %q, want the one about i=3", rule.LastError)
	}
	if want := []string{"failed in 38 of 60 evaluations"}; !reflect.DeepEqual(rule.Notes, want) {
		t.Errorf("notes %q, want %q", rule.Notes, want)
	}
}

// An alert that reads a recording rule which failed is silent, and not for a
// reason of its own. The output has no row for a recording rule, so it is said
// beside each alert rule that reads it, directly or through another one.
func TestFailingRecordingRule(t *testing.T) {
	series := samples{`up{job="s", i="1"}`: always(1), `up{job="s", i="2"}`: during(0, 5*minute), `x{job="s"}`: always(1)}

	replay := run(t, recorded(t, series), `groups:
- name: reads
  rules:
  - alert: Direct
    expr: job:x == 1 or job:x == 2
  - alert: Chained
    expr: job:y == 1
  - alert: ByPattern
    expr: '{__name__=~"job:x|other"} == 1'
  - alert: Elsewhere
    expr: job:up:sum == 0
- name: writes
  rules:
  - record: job:y
    expr: job:x
  - record: job:x
    expr: x + on (job) up or job:x
  - record: job:up:sum
    expr: sum by (job) (up)
`)

	const want = "recording rule a.yaml/writes/1 (job:x) failed in 19 of 60 evaluations: "
	for _, rule := range replay.Rules[:3] {
		if len(rule.Notes) != 1 || !strings.HasPrefix(rule.Notes[0], want) || !strings.Contains(rule.Notes[0], "many-to-") {
			t.Errorf("%s: notes %q, want one that starts with %q and says why", rule.Alert, rule.Notes, want)
		}
		// The alert rule itself did not fail.
		if rule.Failures != 0 || rule.LastError != "" {
			t.Errorf("%s: %d failures, last error %q", rule.Alert, rule.Failures, rule.LastError)
		}
	}
	if rule := replay.Rules[3]; len(rule.Notes) != 0 {
		t.Errorf("%s reads nothing that failed: notes %q", rule.Alert, rule.Notes)
	}
}
