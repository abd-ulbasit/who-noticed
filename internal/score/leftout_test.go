package score_test

import (
	"fmt"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/score"
)

// Which alerts are left out, where a narrower or wider rule would look right.

func TestActiveAtTheInjection(t *testing.T) {
	const since, cleared = "active since before the injection", "active at the injection, cleared, fired later"
	for _, test := range []struct {
		why          string
		first, other []string // two rules with the same alert
	}{
		// The other rule takes over at the very moment the first lets go.
		{since, []string{"-1m pending", "5m inactive"}, []string{"5m pending", "20m firing"}},
		{cleared, []string{"-1m pending", "5m inactive"}, []string{"5m0.001s pending", "20m firing"}},
		// It is over at the injection, so it does not count at all.
		{"", []string{"-1m pending", "0s inactive"}, []string{"10m pending", "20m firing"}},
		// "Cleared" means between the injection and the firing: not after it,
		{since, []string{"-1m pending", "6m firing", "20m inactive"}, nil},
		// and not before the injection.
		{since, []string{"-9m pending", "-8m inactive", "-1m pending", "6m firing"}, nil},
	} {
		in := input(t, "silent")
		add(&in.Run, "first", labels("alertname=A"), test.first...)
		add(&in.Run, "other", labels("alertname=A"), test.other...)
		got := score.Score(in)
		var why string
		if len(got.LeftOut) > 0 {
			why = got.LeftOut[0].Why
		}
		equal(t, fmt.Sprint(test.first, test.other), why, test.why)
	}
}

// One rule had the alert firing right through the injection, so that one is not
// listed. Another rule that makes it and then fires is left out by point 4.
func TestAnotherRuleOfAnAlertThatFiresThrough(t *testing.T) {
	in := input(t, "silent")
	add(&in.Run, "through", labels("alertname=A job=scheduler"), "-5m firing")
	add(&in.Run, "other", labels("alertname=A job=scheduler"), "20m firing")
	var listed []string
	for _, a := range score.Score(in).LeftOut {
		listed = append(listed, fmt.Sprint(a.Rule, ", ", a.Seconds, ": ", a.Why))
	}
	equal(t, "left_out", listed, []string{"other, 1200: active since before the injection"})
}

// "Same alert" means exactly the same labels: one pod that was active at the
// injection does not keep out another with the same name and job.
func TestAnotherPodWasActiveAtTheInjection(t *testing.T) {
	in := input(t, "silent")
	add(&in.Run, "r1", labels("alertname=A job=scheduler pod=old"), "-5m pending")
	add(&in.Run, "r2", labels("alertname=A job=scheduler pod=new"), "6m firing")
	equal(t, "verdict", score.Score(in).Verdict, "named")
}

// Any label may name what the check made, and only at the start of its value.
func TestNamesOfWhatTheCheckMade(t *testing.T) {
	in := input(t, "silent")
	add(&in.Run, "claim", labels("alertname=A job=scheduler persistentvolumeclaim=proof-1"), "6m firing")
	add(&in.Run, "reader", labels("alertname=B job=scheduler pod=proofreader"), "6m firing")
	add(&in.Run, "water", labels("alertname=C job=scheduler pod=waterproof-1"), "6m firing")
	got := score.Score(in)
	var out, counted []string
	for _, a := range got.LeftOut {
		out = append(out, a.Rule+": "+a.Why)
	}
	for _, a := range got.New {
		counted = append(counted, a.Rule)
	}
	equal(t, "left_out", out, []string{"claim: made by the check"})
	equal(t, "new", counted, []string{"reader", "water"})
}
