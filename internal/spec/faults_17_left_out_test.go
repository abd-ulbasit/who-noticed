package spec

import (
	"maps"
	"testing"
)

// Fault 17 takes alerts by the node, the job of the kubelet and the namespace of an app. Rules about when a
// certificate of the kubelet ends, or how full a volume is, carry these labels and are about something else. No list
// of 17 may take them. The names are those of the two rule sets at their pinned versions.
func TestFault17LeavesRulesOut(t *testing.T) {
	certificate := []string{"KubeletClientCertificateExpiration", "KubeletServerCertificateExpiration"}
	volume := []string{"KubePersistentVolumeFillingUp", "KubePersistentVolumeInodesFillingUp",
		"KubernetesVolumeOutOfDiskSpace", "KubernetesVolumeOutOfInodes", "KubernetesVolumeFullInFourDays",
		"KubernetesVolumeInodesFullInFourDays"}
	// A kubelet that cannot renew its certificate has an error of its own. These stay in.
	renewal := []string{"KubeletClientCertificateRenewalErrors", "KubeletServerCertificateRenewalErrors"}
	ofKubelet := map[string]string{"job": "kubelet", "namespace": "kube-system"}
	ofVolume := map[string]string{"job": "kubelet", "namespace": "stock", "persistentvolumeclaim": "stock"}
	f := theFault(t, "17")
	taken := func(alert map[string]string) bool {
		return matchesAny(f.Target, alert) || matchesAny(consequenceSelectors(f), alert)
	}
	for _, test := range []struct {
		labels         map[string]string // what an alert of these rules carries, without its name and node
		leftOut, stays []string
	}{
		{labels: ofKubelet, leftOut: certificate, stays: renewal},
		{labels: ofVolume, leftOut: volume},
	} {
		for _, node := range []string{"who-noticed-worker", ""} {
			alert := maps.Clone(test.labels)
			if node != "" {
				alert["node"] = node
			}
			for _, name := range append([]string{"MadeUpForThisTest"}, test.stays...) {
				alert["alertname"] = name
				if !taken(alert) {
					t.Errorf("%v is not taken, want it in the target or a consequence", alert)
				}
			}
			for _, name := range test.leftOut {
				alert["alertname"] = name
				if taken(alert) {
					t.Errorf("%v is in the target or a consequence, want neither", alert)
				}
			}
		}
	}
}
