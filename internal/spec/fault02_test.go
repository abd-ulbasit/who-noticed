package spec

// These tests read the real fault files in specs/faults. testdata/fault02 holds
// what a cluster on a GitHub runner gave for the text of fault 2:
// https://github.com/abd-ulbasit/who-noticed/actions/runs/51372269658
// inject.run and check.run are what ran. before, after and later.out are what
// the check said, and not-injected.out what it said when the injection changed
// nothing. alerts.jsonl is every alert of the run, addresses replaced.

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// ran reads a file of that run, trimmed as the output of a script is.
func ran(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile("testdata/fault02/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(text))
}

// fault02 reads every file in specs/faults and gives fault 2.
func fault02(t *testing.T) Fault {
	t.Helper()
	faults, err := ReadFaults("../../specs/faults")
	if err != nil {
		t.Fatal(err)
	}
	if len(faults) != 2 || faults[0].ID != "02" || !faults[1].Quiet() {
		t.Fatalf("specs/faults holds %+v, want 02 and quiet", faults)
	}
	return faults[0]
}

// A fault file may hold only text that was tried on a cluster.
func TestFault02IsWhatRan(t *testing.T) {
	f := fault02(t)
	if strings.TrimSpace(f.Inject.Run) != ran(t, "inject.run") {
		t.Error("inject.run is not the text that ran, in testdata/fault02/inject.run")
	}
	if strings.TrimSpace(f.Check.Run) != ran(t, "check.run") {
		t.Error("check.run is not the text that ran, in testdata/fault02/check.run")
	}
}

func TestFault02Patterns(t *testing.T) {
	check := fault02(t).Check
	for _, test := range []struct {
		name, output  string
		works, broken bool
	}{
		{"before the injection", ran(t, "before.out"), true, false},
		{"after the injection", ran(t, "after.out"), false, true},
		{"after the window", ran(t, "later.out"), false, true},
		{"the injection changed nothing", ran(t, "not-injected.out"), true, false},
		// The rest is written by hand, not taken from a run.
		{"an old Pod of the same name answers", `Error from server (AlreadyExists): object is being deleted: pods "proof-1" already exists` +
			"\npod/proof-1 condition met", false, false},
		{"no API server", "The connection to the server was refused - did you specify the right host or port?", false, false},
		{"the wait fails for another reason", "pod/proof-1 created\nError from server: etcdserver: request timed out", false, false},
		{"nothing said", "", false, false},
	} {
		works, broken := check.Works.MatchString(test.output), check.Broken.MatchString(test.output)
		if works != test.works || broken != test.broken {
			t.Errorf("%s: works %t, broken %t, want %t, %t", test.name, works, broken, test.works, test.broken)
		}
	}
}

func matchesAny(selectors []Selector, alert map[string]string) bool {
	return slices.ContainsFunc(selectors, func(s Selector) bool { return s.Matches(alert) })
}

func consequenceSelectors(f Fault) []Selector {
	var all []Selector
	for _, c := range f.Consequences {
		all = append(all, c.Match...)
	}
	return all
}

// The PRD names this target, under "Words with a fixed meaning".
func TestFault02TargetIsThePRDs(t *testing.T) {
	want := []string{`{job="kube-scheduler"}`, `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, `{alertname="KubeSchedulerDown"}`}
	var got []string
	for _, s := range fault02(t).Target {
		got = append(got, s.Text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("target is %q, want %q", got, want)
	}
}

// In that run every alert in kube-system was about the scheduler. The others are
// Watchdog and two about the check's own Pods, which nothing may match.
func TestFault02AlertsOfTheRun(t *testing.T) {
	f := fault02(t)
	about := 0
	for _, line := range strings.Split(ran(t, "alerts.jsonl"), "\n") {
		var alert map[string]string
		if err := json.Unmarshal([]byte(line), &alert); err != nil {
			t.Fatal(err)
		}
		want := alert["namespace"] == "kube-system"
		if want {
			about++
		}
		if matchesAny(f.Target, alert) != want {
			t.Errorf("target matches is %t, want %t: %s", !want, want, line)
		}
		if matchesAny(consequenceSelectors(f), alert) {
			t.Errorf("a consequence matches %s", line)
		}
	}
	if about != 4 {
		t.Errorf("%d alerts about the scheduler, want 4", about)
	}
}

// The run ended before the CronJob's Pod, Job or CronJob had an alert, so these
// labels are written by hand. The Pod's name is from the run.
func TestFault02Consequences(t *testing.T) {
	f := fault02(t)
	for _, alert := range []map[string]string{
		{"namespace": "shop", "pod": "report-29967358-tvbrt"},
		{"namespace": "shop", "job_name": "report-29967358"},
		{"namespace": "shop", "cronjob": "report"},
	} {
		if !matchesAny(consequenceSelectors(f), alert) || matchesAny(f.Target, alert) {
			t.Errorf("want a consequence and not the target: %v", alert)
		}
	}
}
