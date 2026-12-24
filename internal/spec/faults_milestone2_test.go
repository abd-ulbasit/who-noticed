package spec

// Faults 1, 3, 6, 9 and 10, of milestone 2. In testdata/faultNN, before.out is from before the injection, after.out
// from right after it and later.out from minutes later. The other .out files are from runs with a mistake planted in
// the injection. Those runs are not linked: their logs also show alerts, and the predictions were not written when
// they ran.

import (
	"slices"
	"strings"
	"testing"
)

// The PRD names the target of the scheduler, which fault 1 shares with fault 2.
var faultsOfMilestone2 = []faultWant{
	{
		id:     "01",
		real:   map[string]answer{"before": works, "after": broken, "later": broken, "not-injected": works},
		madeUp: []madeUp{{"another error", "pod/proof-1 created\nError from server: etcdserver: request timed out", unclear}},
		target: []string{`{job="kube-scheduler"}`, `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, `{alertname="KubeSchedulerDown"}`},
		consequences: []string{`{namespace="shop", pod=~"report-.*"}`, `{namespace="shop", job_name=~"report-.*"}`,
			`{namespace="shop", cronjob="report"}`},
	},
	{
		id:     "03",
		real:   map[string]answer{"before": works, "after": broken, "later": broken, "not-injected": works},
		madeUp: []madeUp{{"another error", "deployment.apps/proof-1 created\nError from server: etcdserver: request timed out", unclear}},
		target: []string{`{job="kube-controller-manager"}`, `{namespace="kube-system", pod=~"kube-controller-manager-.*"}`,
			`{alertname="KubeControllerManagerDown"}`},
		consequences: []string{`{namespace="shop", cronjob="report"}`, `{namespace="shop", job_name=~"report-.*"}`,
			`{namespace="shop", pod=~"report-.*"}`},
	},
	{
		id:   "06",
		real: map[string]answer{"before": works, "after": broken, "later": broken, "not-injected": works},
		madeUp: []madeUp{
			{"the other error", "Error from server (ServiceUnavailable): the server is currently unable to handle the request", broken},
			// Only the named error is broken. Any other error is unclear.
			{"another error", "error: You must be logged in to the server (Unauthorized)", unclear},
			{"another error of the server", "Error from server (Forbidden): nodes.metrics.k8s.io is forbidden", unclear},
		},
		target: []string{`{name="v1beta1.metrics.k8s.io"}`, `{namespace="kube-system", deployment="metrics-server"}`,
			`{namespace="kube-system", replicaset=~"metrics-server-.*"}`, `{namespace="kube-system", pod=~"metrics-server-.*"}`},
		consequences: []string{`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubernetesApiServerErrors"}`},
	},
	{
		id: "09",
		// gone-soon and gone: the finalizer was taken off first, so the namespace was deleted like any other.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "gone-soon": unclear, "gone": unclear},
		madeUp: []madeUp{
			{"no namespace", `error: failed to create configmap: namespaces "parked" not found`, unclear},
			// The wait runs out too, but nobody deleted the namespace.
			{"another error", "error: failed to create configmap: etcdserver: request timed out\n" +
				"error: timed out waiting for the condition on namespaces/parked", unclear},
		},
		target: []string{`{namespace="parked"}`},
	},
	{
		id: "10",
		// witness-broken: the injection patched the other Service, so it is not web that broke.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "witness-broken": unclear},
		madeUp: []madeUp{
			{"both Services refuse", exit7 + "web: 7\n" + exit7 + "witness: 7", unclear},
			{"only the witness refuses", "web: 0\n" + exit7 + "witness: 7", unclear},
			// curl ends with 22 on an HTTP error: the app answered, so it was not refused.
			{"another exit code", "command terminated with exit code 22\nweb: 22\nwitness: 0", unclear},
		},
		target: []string{`{namespace="shop", service="web"}`, `{namespace="shop", endpoint="web"}`, `{namespace="shop", endpointslice=~"web-.*"}`},
	},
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
