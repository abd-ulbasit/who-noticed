package record

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// repo makes a folder with the two files of bed/ that Local uses, and goes there.
func repo(t *testing.T, env, healthy string) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("bed", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"bed/env.sh": env, "bed/healthy.sh": "#!/usr/bin/env bash\n" + healthy} {
		if err := os.WriteFile(name, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScript(t *testing.T) {
	repo(t, "GREETING=hello", "")
	tests := map[string]struct {
		run    string
		strict bool
		output string
		exit   int
	}{
		"env.sh, both streams, trimmed": {"echo; echo $GREETING; echo there >&2", false, "hello\nthere", 0},
		"a check goes on":               {"false; echo after", false, "after", 0},
		"an injection does not":         {"false; echo after", true, "", 1},
		"a failing pipe":                {"false | true", true, "", 1},
		"stdin is closed":               {"cat; echo done", false, "done", 0},
	}
	for name, test := range tests {
		output, exit, err := Local{}.Script(context.Background(), test.run, test.strict, time.Minute)
		if err != nil || output != test.output || exit != test.exit {
			t.Errorf("%s: %q, %d, %v, want %q, %d", name, output, exit, err, test.output, test.exit)
		}
	}
	output, _, err := Local{}.Script(context.Background(), "printf 'é%.0s' {1..3000}", false, time.Minute)
	if err != nil || output != strings.Repeat("é", 2000) {
		t.Errorf("long output: %d bytes, %v, want 4000", len(output), err)
	}
}

// What the script started must end with it, or the recorder waits for it. A
// script that was cut off says so.
func TestScriptIsCutOffAtItsLimit(t *testing.T) {
	repo(t, "", "")
	for name, run := range map[string]string{
		"bash is still there":                "echo begun; sleep 20; echo ended",
		"bash has ended, what it left holds": "sleep 20 & echo begun",
	} {
		start := time.Now()
		output, exit, err := Local{}.Script(context.Background(), run, false, time.Second)
		if err != nil || output != "begun\ncut off after 1s" || exit == 0 {
			t.Errorf("%s: %q, %d, %v", name, output, exit, err)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: took %v, the limit was 1s", name, took)
		}
	}
}

// The last try of a check may have next to no time left. That is a cut off, not
// an error: an error would leave no archive of the run.
func TestAScriptWithNoTimeLeftIsCutOff(t *testing.T) {
	repo(t, "", "")
	output, exit, err := Local{}.Script(context.Background(), "sleep 20", false, time.Nanosecond)
	if err != nil || !strings.HasPrefix(output, "cut off after") || exit == 0 {
		t.Errorf("%q, %d, %v", output, exit, err)
	}
}

// Every other tool is a shell function: what counts is what the script makes of
// what they print. The second scrape_interval is that of one job.
func TestFactsScript(t *testing.T) {
	// jq is the one that "make check" has put into .tools/bin, if it is there.
	repo(t, `CONTROL_PLANE=node
PATH="`+filepath.Join(root, ".tools", "bin")+`:$PATH"
git() { if [[ $1 == status ]]; then cat changes; else echo abc; fi; }
kubectl() { echo v1.2.3; }
kind() { echo "kind v0.4.0 go1 os/arch"; }
docker() { echo '{"cpus":4,"bytes":2097152}'; }
prom() { cat "${1#status/}.json"; }`, "")
	for name, text := range map[string]string{
		"bed/chart.env": "CHART_VERSION=9.8.7\n",
		"flags.json":    `{"data":{"query.lookback-delta":"5m"}}`,
		"config.json": `{"data":{"yaml":"global:\n  scrape_interval: 30s\n  evaluation_interval: 1m30s\n` +
			`scrape_configs:\n- job_name: a\n  scrape_interval: 15s\n"}}`,
	} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for changes, clean := range map[string]bool{"": true, " M bed/env.sh\n": false} {
		if err := os.WriteFile("changes", []byte(changes), 0o644); err != nil {
			t.Fatal(err)
		}
		output, exit, err := Local{}.Script(context.Background(), factsScript, true, time.Minute)
		var m recording.Manifest
		if err != nil || exit != 0 || json.Unmarshal([]byte(output), &m) != nil {
			t.Fatalf("%q, %d, %v", output, exit, err)
		}
		if m.Commit != "abc" || m.CommitClean != clean {
			t.Errorf("changes %q: commit %q, clean %v", changes, m.Commit, m.CommitClean)
		}
		if v := m.Versions; v.Kubernetes != "v1.2.3" || v.Kind != "v0.4.0" || v.Chart != "9.8.7" {
			t.Errorf("versions %+v", v)
		}
		if m.Machine.CPUs != 4 || m.Machine.MemoryMiB != 2 {
			t.Errorf("machine %+v", m.Machine)
		}
		if s := m.Settings; s.EvaluationIntervalSeconds != 90 || s.ScrapeIntervalSeconds != 30 || s.LookBackDeltaSeconds != 300 {
			t.Errorf("settings %+v", s)
		}
	}
}

// The real command, twice: here the node is a folder.
func TestAClusterIsRecordedOnce(t *testing.T) {
	fault := filepath.Join(faults(t), "02.yaml")
	repo(t, `MONITORING_NODE=node
docker() {
  [[ $1 == exec && $2 == node ]] || return 9
  "${@:3:$#-3}" "$PWD/node${!#}"
}`, "")
	if err := os.Mkdir("node", 0o755); err != nil {
		t.Fatal(err)
	}
	r := &recorder{Options: Options{Fault: fault}, bed: Local{}}
	if err := r.refuse(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := r.refuse(context.Background())
	if err == nil || !strings.Contains(err.Error(), "one run per cluster") || !strings.Contains(err.Error(), "File exists") {
		t.Errorf("the second run on a cluster: error %v", err)
	}
}

func TestHealthy(t *testing.T) {
	for script, want := range map[string]struct {
		problems []string
		error    string
	}{
		"exit 0": {nil, ""},
		"echo 'pod not ready: a'; echo 'alert pending: b'; exit 1": {[]string{"pod not ready: a", "alert pending: b"}, ""},
		"echo 'Prometheus does not answer'; exit 2":                {nil, "status 2: Prometheus does not answer"},
	} {
		t.Run(script, func(t *testing.T) {
			repo(t, "", script)
			problems, err := Local{}.Healthy(context.Background())
			said := ""
			if err != nil {
				said = err.Error()
			}
			if !slices.Equal(problems, want.problems) || (want.error == "") != (err == nil) || !strings.Contains(said, want.error) {
				t.Errorf("%q, %v, want %q, %q", problems, err, want.problems, want.error)
			}
		})
	}
}

func TestCopySnapshot(t *testing.T) {
	// A docker that says where the glob led, and notes what it was asked to copy.
	repo(t, `MONITORING_NODE=node
docker() {
  if [[ $1 == exec ]]; then echo "/found/$7"; else echo "$*" >>copied; [[ $3 != refused ]]; fi
}`, "")
	if err := (Local{}).CopySnapshot(context.Background(), "a name", "into here"); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile("copied")
	if want := "cp node:/found/a name into here\n"; err != nil || string(copied) != want {
		t.Errorf("docker %q, %v, want %q", copied, err, want)
	}
	if err := (Local{}).CopySnapshot(context.Background(), "a", "refused"); err == nil {
		t.Error("a copy that failed gave no error")
	}
}
