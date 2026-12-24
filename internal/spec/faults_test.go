package spec

// The checks and targets of faults 1, 3, 6, 9 and 10. testdata/faultNN holds what
// ran on GitHub runners: inject.run and check.run, and what the check printed.
// before.out is from before the injection, after.out from right after it and
// later.out from minutes later. The other .out files are from runs with a mistake
// planted in the injection. Those runs are not linked: their logs also show
// alerts, and the predictions were not written when they ran.

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var newFaults = []string{"01", "03", "06", "09", "10"}

// A fault file may hold only text that was tried on a cluster.
func TestNewFaultsAreWhatRan(t *testing.T) {
	for _, id := range newFaults {
		f := theFault(t, id)
		if strings.TrimSpace(f.Inject.Run) != ranOf(t, id, "inject.run") {
			t.Errorf("fault %s: inject.run is not the text that ran", id)
		}
		if strings.TrimSpace(f.Check.Run) != ranOf(t, id, "check.run") {
			t.Errorf("fault %s: check.run is not the text that ran", id)
		}
		if f.Inject.Within != time.Minute || f.Check.Within != 3*time.Minute {
			t.Errorf("fault %s: within is %v for inject and %v for check, want 1m and 3m", id, f.Inject.Within, f.Check.Within)
		}
	}
}

// What a check must make of an output: works, broken or, as neither, unclear.
type answer struct{ works, broken bool }

var (
	works   = answer{works: true}
	broken  = answer{broken: true}
	unclear = answer{}
)

// The answers of the real outputs, by the name of their file.
var realOutputs = map[string]map[string]answer{
	"01": {"before": works, "after": broken, "later": broken, "not-injected": works},
	"03": {"before": works, "after": broken, "later": broken, "not-injected": works},
	"06": {"before": works, "after": broken, "later": broken, "not-injected": works},
	// gone-soon and gone: the finalizer was taken off first, so the namespace was deleted like any other.
	"09": {"before": works, "after": broken, "later": broken, "gone-soon": unclear, "gone": unclear},
	// witness-broken: the injection patched the other Service, so it is not web that broke.
	"10": {"before": works, "after": broken, "later": broken, "witness-broken": unclear},
}

const (
	refusedByServer = "The connection to the server was refused - did you specify the right host or port?"
	// What kubectl adds in front of a line of the check of 10 when curl was refused.
	exit7 = "command terminated with exit code 7\n"
)

// Written by hand, not taken from a run.
var madeUp = []struct {
	fault, name, output string
	want                answer
}{
	{"01", "another error", "pod/proof-1 created\nError from server: etcdserver: request timed out", unclear},
	{"03", "another error", "deployment.apps/proof-1 created\nError from server: etcdserver: request timed out", unclear},
	{"06", "the other error", "Error from server (ServiceUnavailable): the server is currently unable to handle the request", broken},
	// Only the named error is broken. Any other error is unclear.
	{"06", "another error", "error: You must be logged in to the server (Unauthorized)", unclear},
	{"06", "another error of the server", "Error from server (Forbidden): nodes.metrics.k8s.io is forbidden", unclear},
	{"09", "no namespace", `error: failed to create configmap: namespaces "parked" not found`, unclear},
	// The wait runs out too, but nobody deleted the namespace.
	{"09", "another error", "error: failed to create configmap: etcdserver: request timed out\n" +
		"error: timed out waiting for the condition on namespaces/parked", unclear},
	{"10", "both Services refuse", exit7 + "web: 7\n" + exit7 + "witness: 7", unclear},
	{"10", "only the witness refuses", "web: 0\n" + exit7 + "witness: 7", unclear},
	// curl ends with 22 on an HTTP error: the app answered, so it was not refused.
	{"10", "another exit code", "command terminated with exit code 22\nweb: 22\nwitness: 0", unclear},
}

func TestNewFaultPatterns(t *testing.T) {
	expect := func(id, name, output string, want answer) {
		check := theFault(t, id).Check
		if got := (answer{check.Works.MatchString(output), check.Broken.MatchString(output)}); got != want {
			t.Errorf("fault %s, %s: works and broken are %v, want %v", id, name, got, want)
		}
	}
	for _, id := range newFaults {
		for name, want := range realOutputs[id] {
			expect(id, name, ranOf(t, id, name+".out"), want)
		}
		expect(id, "nothing said", "", unclear)
		expect(id, "no API server", refusedByServer, unclear)
	}
	for _, c := range madeUp {
		expect(c.fault, c.name, c.output, c.want)
	}
}

// A missing line or <unknown> for any one of the three nodes is no answer.
func TestFault06WantsEveryNode(t *testing.T) {
	works := theFault(t, "06").Check.Works
	lines := strings.Split(ranOf(t, "06", "before.out"), "\n")
	if len(lines) != 4 {
		t.Fatalf("before.out has %d lines, want a header and three nodes", len(lines))
	}
	for i := 1; i < len(lines); i++ {
		node := strings.Fields(lines[i])[0]
		gone := slices.Delete(slices.Clone(lines), i, i+1)
		unknown := slices.Clone(lines)
		unknown[i] = node + "   <unknown>   <unknown>   <unknown>   <unknown>"
		if works.MatchString(strings.Join(gone, "\n")) {
			t.Errorf("fault 06: works without a line for %s", node)
		}
		if works.MatchString(strings.Join(unknown, "\n")) {
			t.Errorf("fault 06: works without numbers for %s", node)
		}
	}
}

// The lists are exact: one wide selector would turn "misleading" into "symptom"
// or into "named it". The PRD names the target of the scheduler, which fault 1
// shares with fault 2.
var judged = map[string]struct{ target, consequences []string }{
	"01": {
		[]string{`{job="kube-scheduler"}`, `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, `{alertname="KubeSchedulerDown"}`},
		[]string{`{namespace="shop", pod=~"report-.*"}`, `{namespace="shop", job_name=~"report-.*"}`, `{namespace="shop", cronjob="report"}`},
	},
	"03": {
		[]string{`{job="kube-controller-manager"}`, `{namespace="kube-system", pod=~"kube-controller-manager-.*"}`, `{alertname="KubeControllerManagerDown"}`},
		[]string{`{namespace="shop", cronjob="report"}`, `{namespace="shop", job_name=~"report-.*"}`, `{namespace="shop", pod=~"report-.*"}`},
	},
	"06": {
		[]string{`{name="v1beta1.metrics.k8s.io"}`, `{namespace="kube-system", deployment="metrics-server"}`,
			`{namespace="kube-system", replicaset=~"metrics-server-.*"}`, `{namespace="kube-system", pod=~"metrics-server-.*"}`},
		[]string{`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubernetesApiServerErrors"}`},
	},
	"09": {[]string{`{namespace="parked"}`}, nil},
	"10": {[]string{`{namespace="shop", service="web"}`, `{namespace="shop", endpoint="web"}`, `{namespace="shop", endpointslice=~"web-.*"}`}, nil},
}

func TestNewFaultTargetsAndConsequences(t *testing.T) {
	for _, id := range newFaults {
		f := theFault(t, id)
		if got := texts(f.Target); !slices.Equal(got, judged[id].target) {
			t.Errorf("fault %s: target is %q, want %q", id, got, judged[id].target)
		}
		if got := texts(consequenceSelectors(f)); !slices.Equal(got, judged[id].consequences) {
			t.Errorf("fault %s: consequences match %q, want %q", id, got, judged[id].consequences)
		}
	}
}
