package replay

import (
	"maps"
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
// specs/limits.yaml can make one count as there.
func TestRecordingWithTheJudgesOnFailureMetrics(t *testing.T) {
	job := madeUp(t, nil)
	limits, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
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
