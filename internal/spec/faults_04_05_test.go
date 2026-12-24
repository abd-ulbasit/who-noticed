package spec

// Faults 4 and 5. In testdata/faultNN, before.out is from before the injection, after.out is the first answer after
// it that said broken and later.out is from minutes later. ten-changes.out and not-injected.out are from a run with a
// mistake planted in the injection. Those runs are not linked.

import (
	"maps"
	"testing"
	"time"
)

const (
	// What kubectl puts in front of the reason when the ConfigMap of the check could not be made.
	notSaved = "error: failed to create configmap: "
	// The rules about how fast etcd is, by name, in the form of both rule sets.
	notSpeed = `alertname!~"(?i)etcd(HighFsyncDurations|HighCommitDurations|GrpcRequestsSlow|HttpRequestsSlow|MemberCommunicationSlow)(Critical)?"`
)

var faults4and5 = []faultWant{
	{
		id: "04",
		// Filling etcd is hundreds of large writes, and a slow disk takes its time over them.
		inject: 5 * time.Minute,
		// ten-changes: 10 changes in place of 600, which do not fill etcd.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "ten-changes": works},
		madeUp: []madeUp{
			{"etcd does not answer in time", notSaved + "etcdserver: request timed out", unclear},
			{"another refusal of etcd", notSaved + "etcdserver: mvcc: required revision has been compacted", unclear},
			{"the disk of the node is full", notSaved + "write /var/lib/etcd/member/wal/0.tmp: no space left on device", unclear},
			{"a quota of the namespace", notSaved + `configmaps "proof-1" is forbidden: exceeded quota: shop`, unclear},
			{"made, but not removed", "configmap/proof-1 created\nError from server: etcdserver: request timed out", unclear},
		},
		target: []string{`{job="kube-etcd", ` + notSpeed + `}`, `{grpc_service="etcdserverpb.KV", ` + notSpeed + `}`,
			`{grpc_service="etcdserverpb.Lease", ` + notSpeed + `}`},
		consequences: []string{
			// The API server and whoever writes through it.
			`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubernetesApiServerErrors"}`,
			`{alertname="KubeClientErrors"}`, `{alertname="KubernetesApiClientErrors"}`,
			`{alertname="PrometheusOperatorReconcileErrors"}`, `{alertname="PrometheusOperatorStatusUpdateErrors"}`,
			`{alertname="PrometheusOperatorSyncFailed"}`,
			// Those that need a lease.
			`{job="kube-scheduler"}`, `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, `{alertname="KubeSchedulerDown"}`,
			`{job="kube-controller-manager"}`, `{namespace="kube-system", pod=~"kube-controller-manager-.*"}`,
			`{alertname="KubeControllerManagerDown"}`,
			// The CronJob.
			`{namespace="shop", cronjob="report"}`, `{namespace="shop", job_name=~"report-.*"}`, `{namespace="shop", pod=~"report-.*"}`,
		},
	},
	{
		id: "05",
		// not-injected: the changed file was never put in place.
		real: map[string]answer{"before": works, "after": broken, "later": broken, "not-injected": works},
		madeUp: []madeUp{
			// kubectl without its file asks another port. That is a mistake of the check, not the harm.
			{"another port refuses", "The connection to the server localhost:8080 was refused - did you specify the right host or port?", unclear},
			{"no answer in time", "Unable to connect to the server: dial tcp who-noticed-control-plane:6443: i/o timeout", unclear},
			{"not ready", "Error from server (ServiceUnavailable): apiserver not ready", unclear},
			{"the app is gone", `Error from server (NotFound): deployments.apps "web" not found`, unclear},
		},
		target: []string{`{job="apiserver", alertname!~"KubernetesApiServerLatency|Kube(rnetes)?ClientCertificate.*"}`,
			`{namespace="kube-system", pod=~"kube-apiserver-.*"}`, `{alertname="KubeAPIDown"}`,
			`{alertname="KubeAPIErrorBudgetBurn"}`, `{alertname="KubeAPITerminatedRequests"}`,
			`{alertname="KubernetesApiServerTerminatingRequests"}`},
		consequences: []string{
			// Those that lose their lease.
			`{job="kube-scheduler"}`, `{namespace="kube-system", pod=~"kube-scheduler-.*"}`, `{alertname="KubeSchedulerDown"}`,
			`{job="kube-controller-manager"}`, `{namespace="kube-system", pod=~"kube-controller-manager-.*"}`,
			`{alertname="KubeControllerManagerDown"}`,
			// The kubelets.
			`{job="kubelet", alertname!~"Kubelet(Client|Server)CertificateExpiration|KubePersistentVolume.*|KubernetesVolume.*"}`,
			`{alertname="KubeletDown"}`,
			// kube-state-metrics.
			`{alertname="TargetDown", job="kube-state-metrics"}`,
			`{alertname="PrometheusAllTargetsMissing", job="kube-state-metrics"}`,
			`{alertname="PrometheusTargetMissing", job="kube-state-metrics"}`,
			// The programs of Prometheus.
			`{alertname="PrometheusOperatorListErrors"}`, `{alertname="PrometheusOperatorWatchErrors"}`,
			`{alertname="PrometheusOperatorReconcileErrors"}`, `{alertname="PrometheusOperatorStatusUpdateErrors"}`,
			`{alertname="PrometheusOperatorSyncFailed"}`, `{alertname="PrometheusKubernetesListWatchFailures"}`,
		},
	},
}

// Some rules carry the label of the broken part and are about something else: how fast it is, whose certificate ends,
// or how full a volume is. No list of 4 or 5 may take them. The names are those of the two rule sets at their pinned
// versions. The made-up alerts carry labels that the real ones have, so that a selector on any of them is tried: the
// data of etcd also names its Pod.
func TestFaults4And5LeaveRulesOut(t *testing.T) {
	speed := []string{
		"etcdHighFsyncDurations", "etcdHighCommitDurations", "etcdGRPCRequestsSlow", "etcdMemberCommunicationSlow",
		"EtcdHighFsyncDurationsCritical", "EtcdHighFsyncDurations", "EtcdHighCommitDurations", "EtcdGrpcRequestsSlow",
		"EtcdHttpRequestsSlow", "EtcdMemberCommunicationSlow",
	}
	ofAPIServer := []string{"KubernetesApiServerLatency", "KubernetesClientCertificateExpiresSoon",
		"KubernetesClientCertificateExpiresNextWeek", "KubeClientCertificateExpiration"}
	ofKubelet := []string{"KubeletClientCertificateExpiration", "KubeletServerCertificateExpiration",
		"KubePersistentVolumeFillingUp", "KubePersistentVolumeInodesFillingUp", "KubernetesVolumeOutOfDiskSpace",
		"KubernetesVolumeOutOfInodes", "KubernetesVolumeFullInFourDays", "KubernetesVolumeInodesFullInFourDays"}
	etcd := map[string]string{"job": "kube-etcd", "namespace": "kube-system", "pod": "etcd-who-noticed-control-plane"}
	apiServer := map[string]string{"job": "apiserver", "namespace": "default", "service": "kubernetes"}
	kubelet := map[string]string{"job": "kubelet", "namespace": "kube-system", "node": "who-noticed-control-plane"}
	for _, test := range []struct {
		id          string
		labels      map[string]string // what an alert about this part carries, without its name
		consequence bool              // the fault file takes it as a consequence, not as the target
		leftOut     []string
	}{
		{id: "04", labels: etcd, leftOut: speed},
		{id: "04", labels: map[string]string{"grpc_service": "etcdserverpb.KV", "grpc_method": "Txn"}, leftOut: speed},
		{id: "04", labels: map[string]string{"grpc_service": "etcdserverpb.Lease", "grpc_method": "LeaseGrant"}, leftOut: speed},
		{id: "05", labels: apiServer, leftOut: ofAPIServer},
		{id: "05", labels: kubelet, consequence: true, leftOut: ofKubelet},
	} {
		f := theFault(t, test.id)
		takenBy := f.Target
		if test.consequence {
			takenBy = consequenceSelectors(f)
		}
		alert := maps.Clone(test.labels)
		alert["alertname"] = "MadeUpForThisTest"
		if !matchesAny(takenBy, alert) {
			t.Errorf("fault %s: %v is not taken, so nothing here says that a name is left out", test.id, alert)
		}
		for _, name := range test.leftOut {
			alert["alertname"] = name
			if matchesAny(f.Target, alert) || matchesAny(consequenceSelectors(f), alert) {
				t.Errorf("fault %s: %v is in the target or a consequence, want neither", test.id, alert)
			}
		}
	}
}
