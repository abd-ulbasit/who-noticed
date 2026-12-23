package scorecase

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/score"
)

func TestCaseIsReadOnTopOfTheBase(t *testing.T) {
	text := strings.Replace(good, "run: {", "quiet2: {bed: bed-b}\nrun: {load: {cpu_waiting_5m: 0.9}, compared: 0, ", 1)
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	in := cases[0].Input
	load := in.Run.Replay.Load
	if load.CPUWaiting5m != 0.9 || load.SelfScrapeGapSeconds != 30 {
		t.Errorf("load %+v: want the case's CPU waiting and the base's scrape gap", load)
	}
	if in.Run.Agreement.Compared != 0 || in.Quiet[0].Agreement.Compared != 2 {
		t.Errorf("compared %d and %d, want 0 from the case and 2 from the base",
			in.Run.Agreement.Compared, in.Quiet[0].Agreement.Compared)
	}
	if got := in.Quiet[1].Recording.Manifest.BedSHA256; got != "bed-b" {
		t.Errorf("bed of quiet2 is %q, want bed-b", got)
	}
	if got := in.Quiet[0].Recording.Manifest.BedSHA256; got != "bed-a" {
		t.Errorf("bed of quiet1 is %q: it has the same anchor as quiet2, but not its change", got)
	}
}

func TestAlertsOfACaseAreReadAsChanges(t *testing.T) {
	cases, err := ReadAll(written(t, "", good))
	if err != nil {
		t.Fatal(err)
	}
	replay := cases[0].Input.Run.Replay
	if len(replay.Alerts) != 1 || len(replay.Rules) != 1 || replay.Alerts[0].Rule != replay.Rules[0].ID {
		t.Fatalf("alerts %v and rules %v: want one alert with a rule of its own", replay.Alerts, replay.Rules)
	}
	changes := replay.Alerts[0].Changes
	start := cases[0].Input.Run.Recording.Manifest.Times.InjectStart
	if len(changes) != 2 || changes[1].State != "firing" || changes[1].At.Sub(start) != 6*time.Minute {
		t.Errorf("changes %v: want firing 6m after the injection at %v", changes, start)
	}
}

func TestTargetOfACaseReplacesThatOfTheFaultFile(t *testing.T) {
	cases, err := ReadAll(written(t, "", good+"target: ['{job=\"etcd\"}']\n"))
	if err != nil {
		t.Fatal(err)
	}
	fault, recorded := cases[0].Input.Fault, cases[0].Input.Run.Recording.Faults[0]
	if fault.Target[0].Text != `{job="etcd"}` || recorded.Target[0].Text != `{job="scheduler"}` {
		t.Errorf("target %q, recorded %q: want only the fault file for the score changed",
			fault.Target[0].Text, recorded.Target[0].Text)
	}
}

// Two alerts of one name need ids, and so two rules. A rule may be one that
// cannot be judged, or one that never became active.
func TestRulesOfACaseAreBuilt(t *testing.T) {
	const two = `run: {alerts: [{id: now, rule: missing_metric, labels: {alertname: A}, states: 1m firing},
  {id: daily, rule: look_back, labels: {alertname: A}, states: ""}]}
`
	text := strings.Replace(good, `run: {alerts: [{labels: {alertname: A}, states: "1m pending, 6m firing"}]}`+"\n", two, 1)
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	replay := cases[0].Input.Run.Replay
	var rules []string
	for _, rule := range replay.Rules {
		for _, reason := range rule.CannotBeJudged {
			rules = append(rules, rule.ID+" "+rule.Alert+" "+reason.Kind)
		}
	}
	if want := []string{"now A missing_metric", "daily A look_back"}; !slices.Equal(rules, want) {
		t.Errorf("rules %v, want %v", rules, want)
	}
	if len(replay.Alerts) != 1 || replay.Alerts[0].Rule != "now" {
		t.Errorf("alerts %v: want only that of rule now, the other never became active", replay.Alerts)
	}
}

// Everything a case writes about a run has to reach the scorer. The values differ
// from the base, and those of quiet1 and quiet3 from each other.
func TestEveryFieldOfARunIsBuilt(t *testing.T) {
	const text = `format: 1
asks: A question?
use_quiet: [quiet1, quiet2, quiet3, quiet4]
run:
  recorded: []
  bed: bed-r
  set_version: v-r
  trial: true
  load: {missed_evaluations: 1, self_scrape_gap_seconds: 2, cpu_waiting_5m: 3, etcd_commit_5m_seconds: 4, missing: [cpu_waiting_5m]}
  compared: 1000
  differences: 3
  alerts: [{labels: {alertname: A, namespace: shop, job: j, severity: critical}, states: 1m pending}]
quiet1: {bed: bed-1, set_version: v-1, compared: 11, alerts: [{labels: {alertname: One}, states: 1m pending}]}
quiet3: {bed: bed-3, set_version: v-3, compared: 13, alerts: [{labels: {alertname: Three}, states: 1m pending}]}
quiet4: {bed: bed-4, set_version: v-4, compared: 14, alerts: [{labels: {alertname: Four}, states: 1m pending}]}
want: {not_scored: [overload], quiet_refused: {}}
`
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	in := cases[0].Input
	run := in.Run
	// In the order: id, bed, set, trial, compared, same, number of differences.
	of := func(s score.Side) []any {
		m, a := s.Recording.Manifest, s.Agreement
		return []any{m.ID, m.BedSHA256, s.Replay.Set.SHA256, m.Trial, a.Compared, a.Same, len(a.Differences)}
	}
	for _, field := range []struct {
		name string
		got  any
		want string
	}{
		{"run", of(run), "[run bed-r v-r true 1000 false 3]"},
		{"fault files of run", len(run.Recording.Faults), "0"},
		{"load of run", run.Replay.Load, "{1 2 3 4 [cpu_waiting_5m]}"},
		{"labels", run.Replay.Alerts[0].Labels, "map[alertname:A job:j namespace:shop severity:critical]"},
		{"severity of the rule", run.Replay.Rules[0].Severity, "critical"},
		{"quiet1", of(in.Quiet[0]), "[quiet1 bed-1 v-1 false 11 true 0]"},
		{"alert of quiet1", in.Quiet[0].Replay.Alerts[0].Rule, "One"},
		{"quiet3", of(in.Quiet[2]), "[quiet3 bed-3 v-3 false 13 true 0]"},
		{"alert of quiet3", in.Quiet[2].Replay.Alerts[0].Rule, "Three"},
		{"quiet4", of(in.Quiet[3]), "[quiet4 bed-4 v-4 false 14 true 0]"},
		{"alert of quiet4", in.Quiet[3].Replay.Alerts[0].Rule, "Four"},
	} {
		if got := fmt.Sprint(field.got); got != field.want {
			t.Errorf("%s: %s, want %s", field.name, got, field.want)
		}
	}
}
