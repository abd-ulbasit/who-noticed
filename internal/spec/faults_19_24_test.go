package spec

// Faults 19 to 24, the six that were sealed before our rules were written. In testdata/faultNN, before.out is from
// before the injection, after.out is the first answer after it that said broken and later.out is from minutes later.
// mistake.out is from a run with a mistake planted in the injection, minutes after it. All of them ran on a Mac, not on
// GitHub.

import "time"

// What kubectl adds when a new Pod did not end in time.
const waited = "pod/proof-1 created\nerror: timed out waiting for the condition on pods/proof-1\n"

var faults19to24 = []faultWant{
	{
		id: "19",
		// CoreDNS takes up to two minutes to read its configuration again, and the check itself can take half a minute.
		check: 10 * time.Minute,
		// half: only one of the two CoreDNS Pods had read the new configuration.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works, "half": unclear},
		madeUp: []madeUp{
			{"the app is gone too", "curl: (6) Could not resolve host: web\nby name: 6\nstatus: SERVFAIL\nstatus: SERVFAIL\nby address: 7", unclear},
			{"the name server is down", "curl: (28) Resolving timed out after 10000 milliseconds\nby name: 28\nby address: 0", unclear},
			{"the name server says that there is no such name", "curl: (6) Could not resolve host: web\nby name: 6\nstatus: NXDOMAIN\nstatus: NXDOMAIN\nby address: 0", unclear},
			{"the name is known, but the app refuses", "curl: (7) Failed to connect to web port 80\nby name: 7\nstatus: NOERROR\nstatus: NOERROR\nby address: 7", unclear},
			{"only the names of one namespace are lost", "curl: (6) Could not resolve host: web\nby name: 6\nstatus: SERVFAIL\nstatus: NOERROR\nby address: 0", unclear},
		},
		target: []string{
			`{job="coredns"}`,
			`{namespace="kube-system", configmap="coredns"}`,
			`{namespace="kube-system", deployment="coredns"}`,
			`{namespace="kube-system", replicaset=~"coredns-.*"}`,
			`{namespace="kube-system", pod=~"coredns-.*"}`,
			`{namespace="kube-system", container="coredns"}`,
			`{namespace="kube-system", service=~"kube-dns|kps-kube-prometheus-stack-coredns"}`,
			`{namespace="kube-system", endpointslice=~"(kube-dns|kps-kube-prometheus-stack-coredns)-.*"}`,
			`{namespace="kube-system", owner_name=~"coredns(-.*)?"}`,
			`{namespace="kube-system", created_by_name=~"coredns-.*"}`,
			`{namespace="kube-system", targetref_name=~"coredns-.*"}`,
			`{namespace="kube-system", service_account="coredns"}`,
			`{scrape_job="serviceMonitor/monitoring/kps-kube-prometheus-stack-coredns/0"}`,
			`{config="serviceMonitor/monitoring/kps-kube-prometheus-stack-coredns/0"}`,
			`{dialer_name="serviceMonitor/monitoring/kps-kube-prometheus-stack-coredns/0"}`,
		},
	},
	{
		id:   "20",
		real: map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works},
		madeUp: []madeUp{
			{"its Pod waits for something else", "error: unable to upgrade connection\nits Pod: Pending 0/3 nodes are available: 3 Insufficient cpu.", unclear},
			{"it runs, but cannot save", "sh: can't create /data/proof-1: Read-only file system\nits Pod: Running", unclear},
			{"it has no Pod", "Error from server (NotFound): deployments.apps \"stock\" not found", unclear},
			{"an old Pod still saves", "saved\nits Pod: Running\nits Pod: Pending 0/3 nodes are available: persistentvolumeclaim \"stock\" not found.", unclear},
			{"another claim is gone", "error: unable to upgrade connection\nits Pod: Pending 0/3 nodes are available: persistentvolumeclaim \"other\" not found.", unclear},
		},
		target: []string{
			`{namespace="stock", persistentvolumeclaim="stock"}`,
			`{claim_namespace="stock", name="stock"}`,
			`{exported_namespace="stock", job="kube-controller-manager"}`,
		},
		consequences: []string{
			`{job="kube-state-metrics", persistentvolume=~"pvc-.*"}`,
			`{job="kube-state-metrics", volumename=~"pvc-.*"}`,
			`{namespace="stock", resourcequota=""}`,
		},
	},
	{
		id:   "21",
		real: map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works},
		madeUp: []madeUp{
			{"the scheduler looked and found no node", waited + "phase: Pending, node: [], the scheduler said: [0/3 nodes are available: 3 Insufficient cpu.]", unclear},
			{"it got a node and does not start", waited + "phase: Pending, node: [who-noticed-worker], the scheduler said: []", unclear},
			{"the Pod was not made", "Error from server (Forbidden): pods \"proof-1\" is forbidden", unclear},
		},
		target: []string{
			`{job="kube-scheduler"}`,
			`{namespace="kube-system", pod=~"kube-scheduler-.*"}`,
			`{namespace="kube-system", container="kube-scheduler"}`,
			`{namespace="kube-system", service="kps-kube-prometheus-stack-kube-scheduler"}`,
			`{namespace="kube-system", endpointslice=~"kps-kube-prometheus-stack-kube-scheduler-.*"}`,
			`{namespace="kube-system", targetref_name=~"kube-scheduler-.*"}`,
			`{namespace="kube-system", lease="kube-scheduler"}`,
			`{flow_schema="kube-scheduler"}`,
			`{job="apiserver", resource="pods", subresource="binding"}`,
			`{name="default-scheduler"}`,
			`{profile="default-scheduler"}`,
			`{scrape_job="serviceMonitor/monitoring/kps-kube-prometheus-stack-kube-scheduler/0"}`,
			`{config="serviceMonitor/monitoring/kps-kube-prometheus-stack-kube-scheduler/0"}`,
			`{dialer_name="serviceMonitor/monitoring/kps-kube-prometheus-stack-kube-scheduler/0"}`,
		},
		consequences: []string{
			`{namespace="shop", cronjob="report"}`,
			`{namespace="shop", job_name=~"report-.*"}`,
			`{namespace="shop", pod=~"report-.*"}`,
			`{namespace="shop", container="report"}`,
			`{namespace="shop", owner_name=~"report(-.*)?"}`,
			`{namespace="shop", created_by_name=~"report-.*"}`,
			`{namespace="shop", pod="", deployment="", replicaset="", service="", endpointslice=""}`,
		},
	},
	{
		id:   "22",
		real: map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works},
		madeUp: []madeUp{
			{"another plugin is gone", waited + "phase: Pending\nplugin type=\"portmap\" failed (add): failed to find plugin \"portmap\" in path [/opt/cni/bin]", unclear},
			{"it has no node", waited + "phase: Pending", unclear},
			{"the Pod was not made", "Error from server (Forbidden): pods \"proof-1\" is forbidden", unclear},
		},
		target: []string{
			`{operation_type="run_podsandbox"}`,
			`{operation_type="stop_podsandbox"}`,
			`{node="who-noticed-worker", operation_type=~".*podsandbox.*"}`,
			`{node="who-noticed-worker", condition=~"Ready|NetworkUnavailable"}`,
			`{namespace="kube-system", daemonset="kindnet"}`,
			`{namespace="kube-system", pod=~"kindnet-.*"}`,
			`{namespace="kube-system", container="kindnet-cni"}`,
			`{namespace="kube-system", owner_name="kindnet"}`,
			`{namespace="kube-system", created_by_name="kindnet"}`,
			`{namespace="kube-system", service_account="kindnet"}`,
		},
		consequences: []string{
			`{node="who-noticed-worker", pod=~"(kps-kube-state-metrics-.*)?", condition!~".*Pressure", eviction_signal=""}`,
			`{namespace="shop", cronjob="report"}`,
			`{namespace="shop", job_name=~"report-.*"}`,
			`{namespace="shop", pod=~"report-.*"}`,
			`{namespace="shop", container="report"}`,
			`{namespace="shop", owner_name=~"report(-.*)?"}`,
			`{namespace="shop", created_by_name=~"report-.*"}`,
			`{namespace="shop", pod="", deployment="", replicaset="", service="", endpointslice=""}`,
		},
	},
	{
		id:   "23",
		real: map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works},
		madeUp: []madeUp{
			{"it is refused for another reason", "Error from server (Forbidden): pods \"proof-1\" is forbidden: exceeded quota: small", unclear},
			{"a level that lets it in refuses it", "Error from server (Forbidden): pods \"proof-1\" is forbidden: violates PodSecurity \"baseline:latest\": privileged", unclear},
			{"it does not start", waited + "phase: Pending", unclear},
		},
		target: []string{
			`{policy_level="restricted"}`,
			`{decision="deny", mode="enforce"}`,
			`{namespace="shop", phase="Active"}`,
		},
		consequences: []string{
			`{namespace="shop", cronjob="report"}`,
			`{namespace="shop", job_name=~"report-.*"}`,
			`{namespace="shop", pod=~"report-.*"}`,
			`{namespace="shop", container="report"}`,
			`{namespace="shop", owner_name=~"report(-.*)?"}`,
			`{namespace="shop", created_by_name=~"report-.*"}`,
			`{namespace="shop", pod="", deployment="", replicaset="", service="", endpointslice=""}`,
			`{job="kube-controller-manager", name="job"}`,
			`{job="kube-controller-manager", code="403"}`,
			`{job="kube-controller-manager", alertname="KubernetesApiClientErrors"}`,
			`{job="apiserver", resource="pods", verb="POST"}`,
		},
	},
	{
		id: "24",
		// The check asks through a Service that has nobody behind it, right after the operator replaced the Pod.
		check: 5 * time.Minute,
		real:  map[string]answer{"before": works, "after": broken, "later": broken, "mistake": works},
		madeUp: []madeUp{
			{"its Pod runs, but it does not answer", exit7 + "asked through its Service: 7\nits Pod: Running", unclear},
			{"its Pod waits for something else", exit7 + "asked through its Service: 7\nits Pod: Pending 0/3 nodes are available: 3 node(s) had untolerated taint(s).", unclear},
			{"it has no Pod", exit7 + "asked through its Service: 7", unclear},
			{"another one answers", "asked through its Service: 0\nits Pod: Pending 0/3 nodes are available: 3 Insufficient memory.", unclear},
		},
		target: []string{
			`{job="kps-kube-prometheus-stack-alertmanager"}`,
			`{namespace="monitoring", statefulset="alertmanager-kps-kube-prometheus-stack-alertmanager"}`,
			`{namespace="monitoring", pod=~"alertmanager-kps-kube-prometheus-stack-alertmanager-.*"}`,
			`{namespace="monitoring", container="alertmanager"}`,
			`{namespace="monitoring", service=~"kps-kube-prometheus-stack-alertmanager|alertmanager-operated"}`,
			`{namespace="monitoring", endpointslice=~"(kps-kube-prometheus-stack-alertmanager|alertmanager-operated)-.*"}`,
			`{namespace="monitoring", owner_name=~"(alertmanager-)?kps-kube-prometheus-stack-alertmanager"}`,
			`{namespace="monitoring", created_by_name="alertmanager-kps-kube-prometheus-stack-alertmanager"}`,
			`{namespace="monitoring", targetref_name=~"alertmanager-kps-kube-prometheus-stack-alertmanager-.*"}`,
			`{namespace="monitoring", service_account="kps-kube-prometheus-stack-alertmanager"}`,
			`{namespace="monitoring", secret=~"alertmanager-kps-kube-prometheus-stack-alertmanager.*"}`,
			`{name="kps-kube-prometheus-stack-alertmanager"}`,
			`{job="kps-kube-prometheus-stack-operator", controller="alertmanager"}`,
			`{job="kps-kube-prometheus-stack-operator", name=~"alertmanager(_status)?"}`,
			`{statefulset_name="alertmanager-kps-kube-prometheus-stack-alertmanager"}`,
			`{job="kps-kube-prometheus-stack-prometheus", alertmanager=~".+"}`,
			`{dialer_name="alertmanager"}`,
			`{job="kps-kube-prometheus-stack-prometheus", scrape_job=~"serviceMonitor/monitoring/kps-kube-prometheus-stack-alertmanager/.*"}`,
			`{job="kps-kube-prometheus-stack-prometheus", config=~"serviceMonitor/monitoring/kps-kube-prometheus-stack-alertmanager/.*"}`,
			`{job="kps-kube-prometheus-stack-prometheus", dialer_name=~"serviceMonitor/monitoring/kps-kube-prometheus-stack-alertmanager/.*"}`,
			`{alertname="PrometheusAlertmanagerJobMissing"}`,
		},
		consequences: []string{
			`{job="kps-kube-prometheus-stack-prometheus", scrape_job="", config="", rule_group="", dialer_name=""}`,
			`{alertname="KubeMemoryOvercommit"}`,
			`{namespace="monitoring", pod="", deployment="", replicaset="", daemonset="", statefulset="", service="", endpointslice="", container="", job=~"(kube-state-metrics)?"}`,
		},
	},
}
