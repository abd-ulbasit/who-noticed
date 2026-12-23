package record

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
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

// What the script started must end with it, or the recorder waits for it.
func TestScriptIsCutOffAtItsLimit(t *testing.T) {
	repo(t, "", "")
	start := time.Now()
	output, exit, err := Local{}.Script(context.Background(), "echo begun; sleep 20; echo ended", false, time.Second)
	if err != nil || output != "begun" || exit == 0 {
		t.Errorf("%q, %d, %v", output, exit, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v, the limit was 1s", took)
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
