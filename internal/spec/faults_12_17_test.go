package spec

// Faults 12 and 17. In testdata/faultNN, before.out is from before the injection, after.out is the first answer after
// it that said broken and later.out is from minutes later. The other .out files are from a run with a mistake planted
// in the injection, right after it. Those runs are not linked.

import "time"

const (
	// What kubectl adds in front of a line when curl in a Pod got no answer.
	exit28 = "command terminated with exit code 28\n"
	// What fault 17 prints when only the address of the Pod answers.
	serviceRefused = "through the Service: 7\n"
)

var faults12and17 = []faultWant{
	{
		id: "12",
		// The injection moves the app and waits up to 60s for that, so 1m is too short.
		inject: 2 * time.Minute,
		// wrong-node: kube-proxy was stopped on another node. The check ran as the app moved, so its first try was
		// lost and the second got through. not-moved: kube-proxy was stopped, but the app did not move.
		real: map[string]answer{"before": works, "after": broken, "later": broken,
			"wrong-node": works, "not-moved": works},
		madeUp: []madeUp{
			{"two tries are lost", exit28 + exit28 + "from the worker: 0\nfrom the control plane: 0", works},
			// The second named exit code. The trial did not show it.
			{"refused three times", exit7 + exit7 + exit7 + "from the worker: 7\nfrom the control plane: 0", broken},
			// The control plane fails too, so it may be the app or the Service.
			{"nobody answers either", exit28 + exit28 + exit28 + "from the worker: 28\nfrom the control plane: 28", unclear},
			{"both are refused", exit7 + exit7 + exit7 + "from the worker: 7\nfrom the control plane: 7", unclear},
			{"only the control plane fails", "from the worker: 0\nfrom the control plane: 7", unclear},
			// curl ends with 22 on an HTTP error: the app answered, so the address is not an old one.
			{"another exit code", "command terminated with exit code 22\nfrom the worker: 22\nfrom the control plane: 0", unclear},
		},
		target: []string{`{job="kube-proxy", alertname!="KubernetesApiClientErrors"}`,
			`{namespace="kube-system", daemonset="kube-proxy"}`, `{namespace="kube-system", pod=~"kube-proxy-.*"}`,
			`{alertname="KubeProxyDown"}`},
		consequences: []string{`{namespace="shop", service="web"}`, `{namespace="shop", endpoint="web"}`,
			`{namespace="shop", endpointslice=~"web-.*"}`},
	},
	{
		id: "17",
		// restarted: the kubelet was restarted, not stopped.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "restarted": works},
		madeUp: []madeUp{
			// The Pod refuses as well, so the app itself is gone.
			{"the Pod refuses too", serviceRefused + "straight to its Pod: 7", unclear},
			{"the Service times out", "through the Service: 28\nstraight to its Pod: 0", unclear},
			// curl ends with 22 on an HTTP error: something answered through the Service, so it was not refused.
			{"another exit code", "through the Service: 22\nstraight to its Pod: 0", unclear},
			{"only the Pod fails", "through the Service: 0\nstraight to its Pod: 7", unclear},
		},
		target: []string{`{node="who-noticed-worker", alertname!~"Kubelet(Client|Server)CertificateExpiration|KubePersistentVolume.*|KubernetesVolume.*"}`,
			`{job="kubelet", node=~"(who-noticed-worker)?", alertname!~"KubernetesApiClientErrors|Kubelet(Client|Server)CertificateExpiration|KubePersistentVolume.*|KubernetesVolume.*"}`,
			`{alertname="KubeletDown"}`},
		consequences: []string{`{namespace="shop"}`, `{namespace="stock", alertname!~"KubePersistentVolume.*|KubernetesVolume.*"}`,
			`{namespace="kube-system", deployment="metrics-server"}`,
			`{namespace="kube-system", replicaset=~"metrics-server-.*"}`, `{namespace="kube-system", pod=~"metrics-server-.*"}`,
			`{name="v1beta1.metrics.k8s.io"}`, `{alertname="KubeAPIErrorBudgetBurn"}`,
			`{alertname="KubernetesApiServerErrors"}`, `{namespace="kube-system", daemonset=~"kube-proxy|kindnet"}`,
			`{namespace="kube-system", pod=~"(kube-proxy|kindnet)-.*"}`,
			`{namespace="monitoring", daemonset="kps-prometheus-node-exporter"}`,
			`{namespace="monitoring", pod=~"kps-prometheus-node-exporter-.*", job=~"(kube-state-metrics)?"}`},
	},
}
