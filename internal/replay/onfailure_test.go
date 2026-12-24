package replay

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// A rule for each metric of the judge's list, and beside it one that reads the
// same name with one letter changed. The names are written out here: read from
// specs/limits.yaml, a misspelled name would agree with itself and pass.
const onFailure = `groups:
- name: on-failure
  rules:
  - alert: Webhook
    expr: rate(apiserver_admission_webhook_rejection_count[5m]) > 0
  - alert: WebhookMisspelled
    expr: rate(apiserver_admission_webhook_rejectian_count[5m]) > 0
  - alert: Evictions
    expr: rate(kubelet_evictions[5m]) > 0
  - alert: EvictionsMisspelled
    expr: rate(kubelet_evictians[5m]) > 0
  - alert: Terminations
    expr: rate(apiserver_request_terminations_total[5m]) > 0
  - alert: TerminationsMisspelled
    expr: rate(apiserver_request_terminatians_total[5m]) > 0
`

// The recording has none of these metrics, so only the list of the real
// specs/limits.yaml can make one count as there. That list must hold these three
// and no more: a rule that reads a listed name is never excused.
func TestRecordingWithTheJudgesOnFailureMetrics(t *testing.T) {
	job := madeUp(t, nil)
	limits, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, metric := range limits.OnFailureMetrics {
		listed = append(listed, metric.Name)
	}
	names := []string{"apiserver_admission_webhook_rejection_count", "kubelet_evictions", "apiserver_request_terminations_total"}
	if !slices.Equal(listed, names) {
		t.Errorf("specs/limits.yaml lists\n%q\nwant\n%q", listed, names)
	}
	job.Limits, job.RulesDir = limits, writeSet(t, map[string]string{"a.yaml": onFailure})

	got := map[string]string{}
	for _, rule := range replayed(t, job).Rules {
		var says []string
		for _, reason := range rule.CannotBeJudged {
			says = append(says, reason.Text)
		}
		got[rule.Alert] = strings.Join(says, "; ")
	}
	want := map[string]string{
		"Webhook": "", "Evictions": "", "Terminations": "",
		"WebhookMisspelled":      "nothing offered apiserver_admission_webhook_rejectian_count",
		"EvictionsMisspelled":    "nothing offered kubelet_evictians",
		"TerminationsMisspelled": "nothing offered apiserver_request_terminatians_total",
	}
	if !maps.Equal(got, want) {
		t.Errorf("rules say\n%q\nwant\n%q", got, want)
	}
}
