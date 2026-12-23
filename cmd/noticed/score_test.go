package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// trialRun lays out what the command reads, as the root of the repository has it:
// one trial run of fault 2, its two replay outputs and an empty index. A trial
// is never scored, so what comes of it is a score with problems.
func trialRun(t *testing.T) (root string) {
	t.Helper()
	return trialRunOf(t, "02")
}

func trialRunOf(t *testing.T, fault string) (root string) {
	t.Helper()
	root = t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "specs"), os.DirFS("../../specs")); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	asJSON := func(v any) string {
		var text strings.Builder
		if err := result.WriteJSON(&text, v); err != nil {
			t.Fatal(err)
		}
		return text.String()
	}
	write("recordings/index.tsv", "id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n")
	write(".recordings/run-1/tsdb/block/meta.json", `{"maxTime": 1}`)
	files, err := recording.Files(filepath.Join(root, ".recordings", "run-1"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := asJSON(recording.Manifest{Format: 1, ID: "run-1", Trial: true, Fault: recording.FaultRef{ID: fault},
		Times:  recording.Times{WindowEnd: time.UnixMilli(1)}, // without one it could not be replayed
		Checks: []recording.CheckRun{}, PrometheusFailures: []recording.Failure{}, Files: files})
	write(".recordings/run-1/manifest.json", manifest)
	sum := sha256.Sum256([]byte(manifest))
	replay := result.Replay{Format: 1, Recording: "run-1", ManifestSHA256: hex.EncodeToString(sum[:]),
		Set: result.Set{Name: "made-up", SHA256: "v1"}, Rules: []result.Rule{}, Alerts: []result.Alert{},
		Load: result.Load{Missing: []string{}}}
	write(".runs/run-1/made-up.json", asJSON(replay))
	replay.Set.Name = "stack-defaults"
	replay.RanLive, replay.Agreement = true, &result.Agreement{Same: true, Differences: []result.Difference{}}
	write(".runs/run-1/stack-defaults.json", asJSON(replay))
	return root
}

// runScore runs the command on the trial run and gives what it said.
func runScore(args ...string) (status int, stdout, stderr string) {
	var out, errs strings.Builder
	status = run(append([]string{"score", "-recording", "run-1", "-set", "made-up"}, args...), &out, &errs)
	return status, out.String(), errs.String()
}

func readScore(t *testing.T, path string) result.Score {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	score, err := result.ReadScore(file)
	if err != nil {
		t.Fatal(err)
	}
	return score
}

// Without flags it reads and writes where the root of the repository has things.
// A run that is not scored is written too, with its reasons.
func TestScoreWritesARunThatIsNotScored(t *testing.T) {
	t.Chdir(trialRun(t))
	path := filepath.Join(".runs", "run-1", "made-up.score.json")

	status, stdout, stderr := runScore()

	if status != 0 || stdout != "wrote "+path+"\n" || stderr != "" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	score := readScore(t, path)
	trial := func(r result.Reason) bool { return r.Kind == "proof" && strings.Contains(r.Text, "trial") }
	if score.Recording != "run-1" || score.Scored || !slices.ContainsFunc(score.Problems, trial) {
		t.Errorf("recording %q, scored %t, problems %v", score.Recording, score.Scored, score.Problems)
	}
}

// A quiet run would be its own baseline: all that fired in it would be left out.
func TestScoreRefusesAQuietRun(t *testing.T) {
	t.Chdir(trialRunOf(t, "quiet"))

	status, stdout, stderr := runScore()

	if status != 2 || stdout != "" || !strings.Contains(stderr, "a quiet run is not scored") {
		t.Errorf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(".runs", "run-1", "made-up.score.json")); !os.IsNotExist(err) {
		t.Errorf("a score file was written: %v", err)
	}
}

// Each milestone has folders of its own. The test runs in cmd/noticed, where
// none of the default paths is there.
func TestScoreTakesOtherFolders(t *testing.T) {
	root := trialRun(t)
	at := func(name string) string { return filepath.Join(root, name) }
	for from, to := range map[string]string{".recordings": "m2-recordings", ".runs": "m2-runs"} {
		if err := os.Rename(at(from), at(to)); err != nil {
			t.Fatal(err)
		}
	}
	out := at("elsewhere/new/x.score.json")

	status, stdout, stderr := runScore("-recordings", at("m2-recordings"), "-runs", at("m2-runs"), "-out", out,
		"-index", at("none.tsv"), "-limits", at("specs/limits.yaml"), "-fault", at("specs/faults/02.yaml"),
		"-live", "stack-defaults")

	if status != 0 || stdout != "wrote "+out+"\n" {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	if want := "there is no " + at("none.tsv") + ": only the quiet runs in " + at("m2-recordings"); !strings.Contains(stderr, want) {
		t.Errorf("stderr %q, want it to say %q", stderr, want)
	}
	readScore(t, out)
}

// The old file is replaced by another one, and never written into: so it cannot
// be left half written. A second name of the old file keeps what it held.
func TestScoreReplacesAnOlderFileWhole(t *testing.T) {
	t.Chdir(trialRun(t))
	path := filepath.Join(".runs", "run-1", "made-up.score.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, "second-name"); err != nil {
		t.Fatal(err)
	}

	status, _, stderr := runScore()

	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	readScore(t, path)
	if old, err := os.ReadFile("second-name"); err != nil || string(old) != "old" {
		t.Errorf("the old file was written into: %.20q, error %v", old, err)
	}
	if left, err := filepath.Glob(path + "?*"); err != nil || len(left) != 0 {
		t.Errorf("left beside the score: %v, error %v", left, err)
	}
}

// Status 2, the reason, and nothing written. An older file stays, and the
// command says that it is still there.
func TestScoreThatFailsSaysSo(t *testing.T) {
	old := filepath.Join(".runs", "run-1", "made-up.score.json")
	noWrite := func(t *testing.T, dir string) {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	tests := []struct {
		args   []string
		breaks func(t *testing.T)
		says   string
	}{
		{args: []string{"more"}, says: `unknown argument "more"`},
		{args: []string{"-set", ""}, says: "-set is missing"},
		{args: []string{"-set", "a/b"}, says: "cannot name the output file"},
		{args: []string{"-set", "a.score"}, says: "cannot name the output file"},
		{args: []string{"-quiet", "x"}, says: "flag provided but not defined: -quiet"},
		{args: []string{"-limits", "none.yaml"}, says: "reading limits none.yaml"},
		{args: []string{"-live", "made-up"}, says: "ran_live is false"},
		{args: []string{"-index", "specs"}, says: "is a directory"},
		{args: []string{"-out", "specs/limits.yaml/x"}, says: "not a directory"},
		// The folder of the output is there, but takes no new file.
		{breaks: func(t *testing.T) { noWrite(t, filepath.Dir(old)) }, says: "permission denied"},
		// The output cannot take the name.
		{args: []string{"-out", "specs"}, says: "rename "},
	}
	for i, test := range tests {
		// A subtest each, so that the next one starts in the folder of the tests again.
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Chdir(trialRun(t))
			if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			if test.breaks != nil {
				test.breaks(t)
			}

			status, stdout, stderr := runScore(test.args...)

			if status != 2 || stdout != "" || !strings.Contains(stderr, test.says) {
				t.Errorf("status %d, stdout %q, stderr %q, want 2 and %q", status, stdout, stderr, test.says)
			}
			if text, err := os.ReadFile(old); err != nil || string(text) != "old" {
				t.Errorf("the old file holds %.20q, error %v", text, err)
			}
			if left, err := filepath.Glob("*.unfinished"); err != nil || len(left) != 0 {
				t.Errorf("left behind: %v, error %v", left, err)
			}
		})
	}
}

func TestScoreSaysThatTheOldFileIsStillThere(t *testing.T) {
	t.Chdir(trialRun(t))
	path := filepath.Join(".runs", "run-1", "made-up.score.json")
	if err := os.Remove(filepath.Join(".runs", "run-1", "stack-defaults.json")); err != nil {
		t.Fatal(err)
	}
	says := path + " is still there"

	if status, _, stderr := runScore(); status != 2 || strings.Contains(stderr, says) {
		t.Errorf("with no old file: status %d, stderr %q", status, stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a failed run left %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _, stderr := runScore(); status != 2 || !strings.Contains(stderr, says) {
		t.Errorf("with an old file: status %d, stderr %q, want it to say %q", status, stderr, says)
	}
}

// An accepted quiet run of the index has to be there. -index says which index.
func TestScoreReadsTheIndexItIsGiven(t *testing.T) {
	t.Chdir(trialRun(t))
	line := "id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\nquiet-9\tquiet\tyes\t\t1\ta\tu\tbed\n"
	manifest := filepath.Join(".recordings", "run-1", "manifest.json")
	text, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	// The run gets that bed, and its replays are made to fit the new manifest.
	changed := strings.Replace(string(text), `"bed_sha256": ""`, `"bed_sha256": "bed"`, 1)
	for path, content := range map[string]string{"m2.tsv": line, manifest: changed} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	status, _, stderr := runScore("-index", "m2.tsv")

	if want := "recordings/get.sh quiet-9"; status != 2 || !strings.Contains(stderr, want) {
		t.Errorf("status %d, stderr %q, want 2 and %q", status, stderr, want)
	}
}
