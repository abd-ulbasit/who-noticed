package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/tsdb"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// smallRecording writes the least that replay reads, as the recording "run-1" in
// a folder of recordings. What a replay says of a recording is tested with it.
func smallRecording(t *testing.T) (recordings string) {
	t.Helper()
	recordings = t.TempDir()
	dir := filepath.Join(recordings, "run-1")
	db, err := tsdb.Open(t.TempDir(), slog.New(slog.DiscardHandler), nil, tsdb.DefaultOptions(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := db.Appender(context.Background())
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 20 {
		at := start.Add(time.Duration(i) * 30 * time.Second).UnixMilli()
		if _, err := app.Append(0, labels.FromStrings("__name__", "up", "job", "s"), at, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.Snapshot(filepath.Join(dir, "tsdb"), true); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("rules.json", `{"status":"success","data":{"groups":[{"file":"f","name":"live","interval":30,"rules":[]}]}}`)
	write("metadata-before.json", `{"status":"success","data":{"up":[]}}`)
	write("metadata-end.json", `{"status":"success","data":{"up":[]}}`)
	manifest := recording.Manifest{
		Format: 1, ID: "run-1", Checks: []recording.CheckRun{}, PrometheusFailures: []recording.Failure{},
		Settings: recording.Settings{EvaluationIntervalSeconds: 30},
		Times:    recording.Times{InjectStart: start.Add(time.Minute), WindowEnd: start.Add(8 * time.Minute)},
	}
	if manifest.Files, err = recording.Files(dir); err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write("manifest.json", string(text))
	return recordings
}

// A rule set of one rule, in a folder of its own.
func smallSet(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	rules := "groups:\n- name: a\n  rules:\n  - alert: Down\n    expr: up == 0\n"
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The command is run from the root of the repository, with its own folders for
// what is not given.
func TestReplayWrites(t *testing.T) {
	recordings, rules, runs := smallRecording(t), smallSet(t), t.TempDir()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, ".recordings"), os.DirFS(recordings)); err != nil {
		t.Fatal(err)
	}
	limits, err := filepath.Abs("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(root, "specs"), os.DirFS(filepath.Dir(limits))); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	for args, path := range map[string]string{
		"": filepath.Join(".runs", "run-1", "made-up.json"),
		"-recordings " + recordings + " -runs " + runs + " -limits " + limits: filepath.Join(runs, "run-1", "made-up.json"),
	} {
		var stdout, stderr strings.Builder
		all := append([]string{"replay", "-recording", "run-1", "-set", "made-up", "-rules", rules}, strings.Fields(args)...)

		status := run(all, &stdout, &stderr)

		if status != 0 || stdout.String() != "wrote "+path+"\n" {
			t.Fatalf("%q: status %d, stdout %q, stderr %q", args, status, stdout.String(), stderr.String())
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := result.ReadReplay(file)
		file.Close()
		if err != nil || replay.Recording != "run-1" || replay.Set.Name != "made-up" || len(replay.Alerts) != 1 {
			t.Errorf("%q: recording %q, set %q, %d alerts, error %v",
				args, replay.Recording, replay.Set.Name, len(replay.Alerts), err)
		}
	}
}

// Status 2 means that nothing was written.
func TestReplayRefuses(t *testing.T) {
	recordings, runs := smallRecording(t), t.TempDir()
	given := "-recordings " + recordings + " -runs " + runs + " -limits ../../specs/limits.yaml -rules " + smallSet(t)
	// Its query fails when it is evaluated, and not before.
	broken := t.TempDir()
	rule := "groups:\n- name: a\n  rules:\n  - alert: Broken\n    expr: label_replace(up, \"a\", \"\", \"job\", \"(\")\n"
	if err := os.WriteFile(filepath.Join(broken, "a.yaml"), []byte(rule), 0o644); err != nil {
		t.Fatal(err)
	}
	for args, says := range map[string]string{
		"-recording run-1 -set a -strict -rules " + broken: "rule a.yaml/a/0",
		"-set a":                             "-recording is missing",
		"-recording run-1":                   "-set is missing",
		"-recording run-1 -set a -rules=":    "-rules is missing",
		"-recording run-1 -set a more":       `unknown argument "more"`,
		"-recording run-1 -set a -limits no": "reading limits no",
		"-recording run-2 -set a":            "replay recording run-2",
		"-no-such-flag":                      "flag provided but not defined",
		// The name becomes a file name, beside the score files.
		"-recording run-1 -set ../a":    `-set "../a"`,
		"-recording run-1 -set a/b":     `-set "a/b"`,
		`-recording run-1 -set a\b`:     `-set "a\\b"`,
		"-recording run-1 -set .":       `-set "."`,
		"-recording run-1 -set ..":      `-set ".."`,
		"-recording run-1 -set a.score": `-set "a.score"`,
	} {
		var stdout, stderr strings.Builder
		all := append([]string{"replay"}, strings.Fields(given+" "+args)...)
		if status := run(all, &stdout, &stderr); status != 2 {
			t.Errorf("%q: status %d, want 2", args, status)
		}
		if !strings.Contains(stderr.String(), says) || stdout.Len() != 0 {
			t.Errorf("%q: stderr %q, stdout %q, want %q", args, stderr.String(), stdout.String(), says)
		}
	}
	if entries, err := os.ReadDir(runs); err != nil || len(entries) != 0 {
		t.Errorf("written: %v, error %v", entries, err)
	}
}

// Status 0 means that the file is there, so a write that fails is not status 0.
func TestReplayCannotWrite(t *testing.T) {
	recordings, rules := smallRecording(t), smallSet(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "run-1", "a.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	for runs, says := range map[string]string{
		file:   "mkdir ",         // the folder of the output cannot be made
		folder: "is a directory", // the output cannot be written
	} {
		var stdout, stderr strings.Builder
		args := []string{"replay", "-recording", "run-1", "-set", "a", "-rules", rules,
			"-recordings", recordings, "-runs", runs, "-limits", "../../specs/limits.yaml"}

		status := run(args, &stdout, &stderr)

		if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), says) {
			t.Errorf("status %d, stdout %q, stderr %q, want 2 and %q", status, stdout.String(), stderr.String(), says)
		}
	}
}
