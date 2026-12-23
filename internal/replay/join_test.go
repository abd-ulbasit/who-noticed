package replay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// One rule of each kind.
var kinds = map[string]string{"a.yaml": `groups:
- name: kinds
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: Watchdog
    expr: vector(1)
  - alert: Fires
    expr: job:up:sum == 0
  - alert: AnnouncedBefore
    expr: before_only > 0
  - alert: AnnouncedAtEnd
    expr: end_only > 0
  - alert: ShownOnFailure
    expr: failure_only > 0
  - alert: NothingOffers
    expr: nothing_offers_this > 0
  - alert: LooksBackADay
    expr: max_over_time(up[1d]) < 0
  - alert: LooksBackFar
    expr: max_over_time(up[20m]) < 0
    for: 2h
`}

// at gives a time after the start of the made-up recording.
func at(d time.Duration) time.Time { return start.Add(d) }

// madeUp writes a recording of 30 minutes in which kinds ran live, with an
// injection at minute 10 and a window that ends at minute 25. change may alter
// the files or the manifest before the files are listed.
func madeUp(t *testing.T, change func(dir string, m *recording.Manifest)) Job {
	t.Helper()
	const self = "kps-kube-prometheus-stack-prometheus"
	without := func(times ...time.Duration) func(time.Duration) (float64, bool) {
		return func(now time.Duration) (float64, bool) { return 1, !slices.Contains(times, now) }
	}
	data := runLive(t, samples{
		`up{job="s"}`: between(15*minute, 20*minute, 0, 1),
		// Scrapes are missing before the range of the load numbers, in it, and after it.
		`up{job="` + self + `"}`: without(minute, 90*time.Second, 12*minute, 27*minute, 27*minute+30*time.Second, 28*minute),
		// 1 missed before the range, 2 in it, 3 after it.
		"prometheus_rule_group_iterations_missed_total": steps(map[time.Duration]float64{0: 0, 2 * minute: 1, 12 * minute: 3, 27 * minute: 6}),
		// Alerts that were live and that no rule gives: from before the injection,
		// from inside the window and from after it.
		`ALERTS{alertname="Early", alertstate="firing"}`:  during(8*minute, 31*minute),
		`ALERTS{alertname="Inside", alertstate="firing"}`: during(12*minute, 31*minute),
		`ALERTS{alertname="Late", alertstate="firing"}`:   during(26*minute, 31*minute),
	}, kinds)

	job := Job{Recordings: t.TempDir(), ID: "made-up-run", RulesDir: writeSet(t, kinds), SetName: "made-up"}
	limits, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	limits.Overload.Before = 5 * minute
	limits.OnFailureMetrics = slices.Grow(limits.OnFailureMetrics, 1)[:1]
	limits.OnFailureMetrics[0].Name = "failure_only"
	job.Limits = limits

	dir := filepath.Join(job.Recordings, job.ID)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(data, filepath.Join(dir, "tsdb")); err != nil {
		t.Fatal(err)
	}
	reply := func(name string, data any) {
		writeFile(t, filepath.Join(dir, name), map[string]any{"status": "success", "data": data})
	}
	reply("rules.json", asRan(t, kinds))
	reply("metadata-before.json", map[string]any{"before_only": []int{}})
	reply("metadata-end.json", map[string]any{"end_only": []int{}})

	manifest := recording.Manifest{
		Format: 1, ID: job.ID, Checks: []recording.CheckRun{}, PrometheusFailures: []recording.Failure{},
		Settings: recording.Settings{EvaluationIntervalSeconds: 30},
		Times: recording.Times{Healthy: at(0), InjectStart: at(10 * minute), InjectEnd: at(10 * minute),
			WindowEnd: at(25 * minute), Snapshot: at(30 * minute)},
	}
	if change != nil {
		change(dir, &manifest)
	}
	if manifest.Files, err = recording.Files(dir); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "manifest.json"), manifest)
	return job
}

func writeFile(t *testing.T, path string, v any) {
	t.Helper()
	text, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path, text, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func replayed(t *testing.T, job Job) result.Replay {
	t.Helper()
	replay, err := Recording(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	return replay
}

func TestRecording(t *testing.T) {
	replay := replayed(t, madeUp(t, nil))

	// What it says goes into a file, and the reader of that file is strict.
	var file strings.Builder
	if err := result.WriteJSON(&file, replay); err != nil {
		t.Fatal(err)
	}
	if _, err := result.ReadReplay(strings.NewReader(file.String())); err != nil {
		t.Fatal(err)
	}
	if replay.Recording != "made-up-run" || len(replay.ManifestSHA256) != 64 || replay.Set.Name != "made-up" {
		t.Errorf("recording %q, manifest %q, set %q", replay.Recording, replay.ManifestSHA256, replay.Set.Name)
	}
	expect(t, replay, "Fires", "firing@15m0s inactive@20m0s")

	dayNote := "looks back 24h0m0s, the recording has 10m0s before the injection"
	want := map[string]string{
		"Watchdog": "", "Fires": "", "AnnouncedBefore": "", "AnnouncedAtEnd": "", "ShownOnFailure": "",
		"NothingOffers": "missing_metric: nothing offered nothing_offers_this",
		"LooksBackADay": "look_back: looks back 24h0m0s, too long for a young cluster; " + dayNote,
		"LooksBackFar": "looks back 20m0s, the recording has 10m0s before the injection; " +
			"waits 2h0m0s, longer than the window",
	}
	got := map[string]string{}
	for _, rule := range replay.Rules {
		var says []string
		for _, reason := range rule.CannotBeJudged {
			says = append(says, reason.Kind+": "+reason.Text)
		}
		got[rule.Alert] = strings.Join(append(says, rule.Notes...), "; ")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rules say\n%q\nwant\n%q", got, want)
	}

	load := result.Load{MissedEvaluations: 2, SelfScrapeGapSeconds: 60,
		Missing: []string{"cpu_waiting_5m", "etcd_commit_5m_seconds"}}
	if !reflect.DeepEqual(replay.Load, load) {
		t.Errorf("load %+v, want %+v", replay.Load, load)
	}

	// Of the alerts that only live had, the one that started in the window counts.
	agreement := replay.Agreement
	if !replay.RanLive || agreement == nil {
		t.Fatalf("ran live %t, agreement %v", replay.RanLive, agreement)
	}
	if agreement.Compared != 1 || agreement.Same || len(agreement.Differences) != 1 ||
		agreement.Differences[0].Labels["alertname"] != "Inside" {
		t.Errorf("agreement %+v, want 1 compared and the difference of Inside", agreement)
	}
}

// A set that did not run live has nothing to be compared with.
func TestRecordingOfAnotherSet(t *testing.T) {
	job := madeUp(t, nil)
	job.RulesDir = writeSet(t, map[string]string{"a.yaml": down})

	replay := replayed(t, job)

	if replay.RanLive || replay.Agreement != nil {
		t.Errorf("ran live %t, agreement %v", replay.RanLive, replay.Agreement)
	}
}

// The load numbers are not measured from before the first sample, where every
// scrape would look missed.
func TestRecordingShorterThanTheLoadRange(t *testing.T) {
	job := madeUp(t, nil)
	job.Limits.Overload.Before = 20 * minute

	load := replayed(t, job).Load

	if load.MissedEvaluations != 3 || load.SelfScrapeGapSeconds != 90 {
		t.Errorf("missed %v, gap %v; want 3, 90", load.MissedEvaluations, load.SelfScrapeGapSeconds)
	}
}

func TestRecordingRefuses(t *testing.T) {
	remove := func(name string) func(string, *recording.Manifest) {
		return func(dir string, _ *recording.Manifest) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	calculated := "groups:\n- name: g\n  rules:\n  - alert: A\n    expr: max_over_time(up[1d*3]) > 0\n"
	for says, c := range map[string]struct {
		change func(string, *recording.Manifest)
		rules  string
	}{
		"no window_end (stopped early: the check failed)": {change: func(_ string, m *recording.Manifest) {
			m.Times.WindowEnd, m.StoppedEarly = time.Time{}, "the check failed"
		}},
		"holds recording another-run": {change: func(_ string, m *recording.Manifest) { m.ID = "another-run" }},
		"rules.json":                  {change: remove("rules.json")},
		"metadata-before.json":        {change: remove("metadata-before.json")},
		"metadata-end.json":           {change: remove("metadata-end.json")},
		// The file and the rule are named by the id.
		"rule b.yaml/g/0: a range or offset": {rules: calculated},
	} {
		job := madeUp(t, c.change)
		if c.rules != "" {
			job.RulesDir = writeSet(t, map[string]string{"b.yaml": c.rules})
		}

		_, err := Recording(context.Background(), job)

		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("error %v, want one with %q", err, says)
		}
	}
}

// A file that was changed after the recording was made is not replayed.
func TestRecordingThatWasChanged(t *testing.T) {
	job := madeUp(t, nil)
	writeFile(t, filepath.Join(job.Recordings, job.ID, "rules.json"), "other")

	_, err := Recording(context.Background(), job)

	if err == nil || !strings.Contains(err.Error(), "the manifest says") {
		t.Errorf("error %v", err)
	}
}
