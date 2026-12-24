package spec

import "testing"

// Faults 7, 8, 15 and 18. In testdata/faultNN, before.out is from before the injection, after.out is the first answer
// after it that said broken and later.out is from minutes later. The other .out files are from a run with a mistake
// planted in the injection, unless a comment says otherwise. Those runs are not linked. ADDRESS stands where the
// throwaway cluster printed an address of its own.

// How the API server begins an answer when something behind it failed.
const serverInternalError = "Error from server (InternalError): Internal error occurred: "

// What the scheduler says about a Pod of fault 15.
const unboundClaim = "0/3 nodes are available: pod has unbound immediate PersistentVolumeClaims. not found"

// What curl says when Prometheus refuses a query.
const curlFailed = "curl: (22) The requested URL returned error: 503"

// The second line of fault 8: the object can still be read in the version that it is stored in.
const oldVersionReadable = "\nold version: payment.example.com:443"

var faults07081518 = []faultWant{
	{
		id: "07",
		// old-pod-stays: without "Recreate" the old Pod went on answering.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "old-pod-stays": works},
		madeUp: []madeUp{
			{"another webhook fails", serverInternalError + `failed calling webhook "other.example.com": failed to call webhook: context deadline exceeded`, unclear},
			{"another error inside", serverInternalError + "etcdserver: request timed out", unclear},
			{"the webhook says no", `Error from server: admission webhook "pods.hooks.example.com" denied the request: not allowed`, unclear},
			{"made and deleted only after an error", serverInternalError + "etcdserver: request timed out\n" +
				"pod/proof-1 created\n" + `pod "proof-1" deleted`, unclear},
			{"made but not deleted", "pod/proof-1 created\n" + refusedByServer, unclear},
			{"deleted but not made", serverInternalError + "etcdserver: request timed out\n" + `pod "proof-1" deleted`, unclear},
		},
		target: []string{`{namespace="hooks", deployment="admission"}`, `{namespace="hooks", replicaset=~"admission-.*"}`,
			`{namespace="hooks", pod=~"admission-.*"}`, `{name="pods.hooks.example.com"}`},
		consequences: []string{`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubernetesApiServerErrors"}`,
			`{alertname="KubeClientErrors"}`,
			`{alertname="KubernetesApiClientErrors", job=~"apiserver|kube-controller-manager"}`,
			`{namespace="shop", cronjob="report"}`, `{namespace="shop", job_name=~"report-.*"}`},
	},
	{
		id: "08",
		// other-webhook: the admission webhook was broken instead of the converter.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "other-webhook": works},
		madeUp: []madeUp{
			{"the old version fails too", serverInternalError + "conversion webhook for stable.example.com/v1, Kind=Backend failed: " +
				"context deadline exceeded\n" + serverInternalError + "etcdserver: request timed out", unclear},
			{"another error for the new version", serverInternalError + "etcdserver: request timed out" + oldVersionReadable, unclear},
			{"another conversion fails", serverInternalError + "conversion webhook for other.example.com/v1, Kind=Other failed: " +
				"context deadline exceeded" + oldVersionReadable, unclear},
			{"the new version alone", "new version: payment.example.com\n" + serverInternalError + "etcdserver: request timed out", unclear},
			{"the host is lost in the new version", "new version: " + oldVersionReadable, unclear},
			{"the old version has lost its value", serverInternalError + "conversion webhook for stable.example.com/v1, Kind=Backend failed: " +
				"context deadline exceeded\nold version: ", unclear},
			{"an error before both versions", serverInternalError + "etcdserver: request timed out\n" +
				"new version: payment.example.com" + oldVersionReadable, unclear},
			{"an error after both versions", "new version: payment.example.com" + oldVersionReadable + "\n" +
				serverInternalError + "etcdserver: request timed out", unclear},
			{"an error after the old version", serverInternalError + "conversion webhook for stable.example.com/v1, Kind=Backend failed: " +
				"context deadline exceeded" + oldVersionReadable + "\n" + serverInternalError + "etcdserver: request timed out", unclear},
		},
		target: []string{`{namespace="hooks", deployment="converter"}`, `{namespace="hooks", replicaset=~"converter-.*"}`,
			`{namespace="hooks", pod=~"converter-.*"}`, `{crd_name="backends.stable.example.com"}`},
		consequences: []string{`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubernetesApiServerErrors"}`,
			`{alertname="KubeClientErrors"}`,
			`{alertname="KubernetesApiClientErrors", job=~"apiserver|kube-controller-manager"}`},
	},
	{
		id: "15",
		// standard: the claim asked for a kind of disk that the cluster has. standard-soon: its Pod was not running yet.
		real: map[string]answer{"before": works, "after": broken, "later": broken,
			"standard-soon": unclear, "standard": works},
		madeUp: []madeUp{
			{"no node for another reason", "error: unable to upgrade connection: pod stock-1 does not have a host assigned\n" +
				"0/3 nodes are available: 3 Insufficient cpu.", unclear},
			{"the disk takes no writes", "sh: can't create /data/note: Read-only file system\ncommand terminated with exit code 1", unclear},
			{"saved, but a Pod has no node", "saved\n0/3 nodes are available: 3 Insufficient cpu.", unclear},
			// What the app's user does works, or fails for its own reason, whatever another Pod of the app waits for.
			{"saved, but a Pod waits for its claim", "saved\n" + unboundClaim, unclear},
			{"the disk takes no writes, and a Pod waits for its claim",
				"sh: can't create /data/note: Read-only file system\ncommand terminated with exit code 1\n" + unboundClaim, unclear},
			{"the disk fails, and a Pod waits for its claim", "sh: write error: I/O error\n" + unboundClaim, unclear},
			{"saved only after an error", refusedByServer + "\nsaved", unclear},
		},
		target: []string{`{namespace="stock", persistentvolumeclaim="stock-fast"}`},
		consequences: []string{`{namespace="stock", pod=~"stock-.*"}`, `{namespace="stock", deployment="stock"}`,
			`{namespace="stock", replicaset=~"stock-.*"}`},
	},
	{
		id: "18",
		// old-pod-stays: without "Recreate" the old Pod went on answering.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "old-pod-stays": works},
		madeUp: []madeUp{
			// No numbers from anybody, so it may be Prometheus that lost them.
			{"no numbers from anybody", "count(kube_pod_info): nothing\ncount(up == 1): nothing", unclear},
			{"the Pods, and no target that is up", "count(kube_pod_info): 30\ncount(up == 1): nothing", unclear},
			{"Prometheus refuses both", curlFailed + "\n" + curlFailed, unclear},
			{"Prometheus refuses the second", "count(kube_pod_info): nothing\n" + curlFailed, unclear},
			{"the Pods, and no second answer", "count(kube_pod_info): 30\n" + curlFailed, unclear},
			{"both numbers only after a complaint", curlFailed + "\ncount(kube_pod_info): 30\ncount(up == 1): 28", unclear},
			{"both numbers and then a complaint", "count(kube_pod_info): 30\ncount(up == 1): 28\n" + curlFailed, unclear},
			{"no Pods only after a complaint", curlFailed + "\ncount(kube_pod_info): nothing\ncount(up == 1): 27", unclear},
			{"no Pods and then a complaint", "count(kube_pod_info): nothing\ncount(up == 1): 27\n" + curlFailed, unclear},
		},
		target: []string{
			`{job="kube-state-metrics", namespace=~"(monitoring)?", pod=~"(kps-kube-state-metrics-.*)?", node="", ` +
				`persistentvolume="", deployment=~"(kps-kube-state-metrics)?", daemonset="", statefulset=""}`,
			`{namespace="monitoring", deployment="kps-kube-state-metrics"}`,
			`{namespace="monitoring", replicaset=~"kps-kube-state-metrics-.*"}`,
			`{namespace="monitoring", pod=~"kps-kube-state-metrics-.*", node="", persistentvolume="", ` +
				`deployment=~"(kps-kube-state-metrics)?", daemonset="", statefulset=""}`,
			`{alertname="KubeStateMetricsListErrors"}`, `{alertname="KubeStateMetricsWatchErrors"}`,
			`{alertname="KubeStateMetricsShardingMismatch"}`, `{alertname="KubeStateMetricsShardsMissing"}`,
		},
	},
}

// The lists above say what the files hold. This says what they do with the labels that the pinned rules make.
func TestFaults07081518Alerts(t *testing.T) {
	client := func(name, job string) map[string]string {
		return map[string]string{"alertname": name, "job": job}
	}
	// kube-state-metrics gives data that has no namespace or Pod of its own those of its own Pod.
	ownData := func(name, label, value string) map[string]string {
		return map[string]string{"alertname": name, "job": "kube-state-metrics", "namespace": "monitoring",
			"pod": "kps-kube-state-metrics-1", label: value}
	}
	const target, consequence, neither = "target", "consequence", "neither"
	type alert struct {
		id     string
		labels map[string]string
		want   string
	}
	alerts := []alert{
		{"18", ownData("TargetDown", "service", "kps-kube-state-metrics"), target},
		{"18", ownData("KubePersistentVolumeErrors", "persistentvolume", "pvc-1"), neither},
		{"18", ownData("KubernetesPersistentvolumeError", "persistentvolume", "pvc-1"), neither},
		{"18", ownData("KubeNodeNotReady", "node", "who-noticed-worker"), neither},
	}
	// The same clients count in both sets.
	for _, id := range []string{"07", "08"} {
		for _, name := range []string{"KubeClientErrors", "KubernetesApiClientErrors"} {
			alerts = append(alerts, alert{id, client(name, "apiserver"), consequence})
		}
		alerts = append(alerts, alert{id, client("KubernetesApiClientErrors", "kube-controller-manager"), consequence},
			alert{id, client("KubernetesApiClientErrors", "kubelet"), neither})
	}
	for _, a := range alerts {
		f := theFault(t, a.id)
		got := neither
		if matchesAny(f.Target, a.labels) {
			got = target
		} else if matchesAny(consequenceSelectors(f), a.labels) {
			got = consequence
		}
		if got != a.want {
			t.Errorf("fault %s, %v: %s, want %s", a.id, a.labels, got, a.want)
		}
	}
}
