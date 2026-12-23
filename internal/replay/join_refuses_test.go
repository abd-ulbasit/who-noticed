package replay

// What the join does not replay, and what it says then.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// damaged adds to dir a block with one series, and changes the last byte of its
// chunks, which is part of a checksum: the name of its metric can be read, its
// samples cannot.
func damaged(t *testing.T, dir, series string) {
	t.Helper()
	other := record(t, t.TempDir(), 0, 30*minute, samples{series: always(1)})
	found, err := filepath.Glob(filepath.Join(other, "*", "chunks", "000001"))
	if err != nil || len(found) != 1 {
		t.Fatalf("chunk files %v, error %v", found, err)
	}
	chunks, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	chunks[len(chunks)-1]++
	if err := os.WriteFile(found[0], chunks, 0o644); err != nil {
		t.Fatal(err)
	}
	block := filepath.Dir(filepath.Dir(found[0]))
	if err := os.Rename(block, filepath.Join(dir, filepath.Base(block))); err != nil {
		t.Fatal(err)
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
	// The name of a group that ran live, over another rule: the replay refuses it.
	changed := "groups:\n- name: kinds\n  rules:\n  - alert: A\n    expr: up == 0\n"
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
		"ran other rules than group":         {rules: changed},
		// Dropped, these two would look like live alerts that do not agree and
		// like a calm machine. No rule reads what is wrong in them.
		"no known alertstate": {change: func(dir string, _ *recording.Manifest) {
			record(t, filepath.Join(dir, "tsdb"), 0, 30*minute,
				samples{`ALERTS{alertname="A", alertstate="resting"}`: always(1)})
		}},
		"work out the CPU waiting": {change: func(dir string, _ *recording.Manifest) {
			damaged(t, filepath.Join(dir, "tsdb"), "node_pressure_cpu_waiting_seconds_total")
		}},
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

// The names of the metrics are read before the replay, and their error ends it
// there. A cancelled context is an error that Prometheus gives for them.
func TestRecordingStopsAtTheMetricNames(t *testing.T) {
	job := madeUp(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Recording(ctx, job)

	if err == nil || !strings.Contains(err.Error(), "list the metric names") {
		t.Errorf("error %v", err)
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
