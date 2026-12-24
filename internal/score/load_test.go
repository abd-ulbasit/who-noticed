package score_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/scorecase"
)

// world is the expected score "named" on disk, as the recorder and replay leave
// it: the run "run" and the quiet runs quiet1 to quiet3, with an index that has
// no line. "made-up" is the set to score, "live" the one that ran live.
type world struct {
	t     *testing.T
	root  string
	job   score.Job
	named scorecase.Case
}

const header = "id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256\n"

func caseNamed(t *testing.T, name string) scorecase.Case {
	t.Helper()
	cases := readCases(t)
	return cases[slices.IndexFunc(cases, func(c scorecase.Case) bool { return c.Name == name })]
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, root: t.TempDir(), named: caseNamed(t, "named")}
	w.job = score.Job{ID: "run", Set: "made-up", Live: "live", Fault: scores + "/faults/example.yaml",
		Recordings: filepath.Join(w.root, "recordings"), Runs: filepath.Join(w.root, "runs"),
		Index: filepath.Join(w.root, "index.tsv"), Limits: w.named.Input.Limits}
	for _, side := range append([]score.Side{w.named.Input.Run}, w.named.Input.Quiet...) {
		w.add(side)
	}
	w.write("index.tsv", header)
	return w
}

// add writes a run: its recording, and what the replay of each set said.
func (w *world) add(side score.Side) {
	w.t.Helper()
	manifest := side.Recording.Manifest
	dir := filepath.Join("recordings", manifest.ID)
	fault, err := os.ReadFile(scores + "/faults/example.yaml")
	if err != nil {
		w.t.Fatal(err)
	}
	w.write(filepath.Join(dir, "faults", "example.yaml"), string(fault))
	// The last sample is one millisecond before the end of the block.
	w.write(filepath.Join(dir, "tsdb", "block", "meta.json"),
		fmt.Sprintf(`{"maxTime": %d}`, side.Recording.LastSample.UnixMilli()+1))
	manifest.PrometheusFailures = []recording.Failure{}
	if manifest.Files, err = recording.Files(filepath.Join(w.root, dir)); err != nil {
		w.t.Fatal(err)
	}
	text := w.json(filepath.Join(dir, "manifest.json"), manifest)
	sum := sha256.Sum256(text)

	replay := side.Replay
	replay.Recording, replay.ManifestSHA256 = manifest.ID, hex.EncodeToString(sum[:])
	w.replay(manifest.ID, "made-up", replay)
	replay.Set = result.Set{Name: "live", SHA256: "live-v1"}
	replay.RanLive, replay.Agreement = true, &side.Agreement
	w.replay(manifest.ID, "live", replay)
}

func (w *world) write(name, text string) {
	w.t.Helper()
	path := filepath.Join(w.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) json(name string, v any) []byte {
	w.t.Helper()
	var text strings.Builder
	if err := result.WriteJSON(&text, v); err != nil {
		w.t.Fatal(err)
	}
	w.write(name, text.String())
	return []byte(text.String())
}

func (w *world) replay(id, set string, replay result.Replay) {
	w.t.Helper()
	w.json(filepath.Join("runs", id, set+".json"), replay)
}

// change reads a replay file of the world and writes it back changed.
func (w *world) change(id, set string, edit func(*result.Replay)) {
	w.t.Helper()
	file, err := os.Open(filepath.Join(w.job.Runs, id, set+".json"))
	if err != nil {
		w.t.Fatal(err)
	}
	defer file.Close()
	replay, err := result.ReadReplay(file)
	if err != nil {
		w.t.Fatal(err)
	}
	edit(&replay)
	w.replay(id, set, replay)
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) path(name string) string { return filepath.Join(w.root, name) }

// stopEarly makes a run what the recorder leaves of one that stopped early: it
// has no window_end, so there is no replay of it.
func (w *world) stopEarly(side score.Side) {
	w.t.Helper()
	side.Recording.Manifest.StoppedEarly = "never broken"
	side.Recording.Manifest.Times.WindowEnd = time.Time{}
	// add lists the files of the folder, which may not hold an older manifest.
	w.must(os.RemoveAll(w.path("recordings/" + side.Recording.Manifest.ID)))
	w.add(side)
	w.must(os.RemoveAll(w.path("runs/" + side.Recording.Manifest.ID)))
}

// quietRun is quiet1 of the world under another id, on the bed given.
func (w *world) quietRun(id, bed string) score.Side {
	side := w.named.Input.Quiet[0]
	side.Recording.Manifest.ID, side.Recording.Manifest.BedSHA256 = id, bed
	return side
}

func ids(sides []score.Side) string {
	var all []string
	for _, side := range sides {
		all = append(all, side.Recording.Manifest.ID)
	}
	return strings.Join(all, " ")
}

// What Load reads from disk must give the score that was worked out by hand.
func TestLoadHandsOverWhatScoreNeeds(t *testing.T) {
	w := newWorld(t)
	// The recorder leaves its archive and report beside each folder.
	w.write("recordings/run.tar.gz", "not read")

	in, note, err := score.Load(w.job)

	if err != nil || note != "" || ids(in.Quiet) != "quiet1 quiet2 quiet3" {
		t.Fatalf("note %q, quiet runs %q, error %v", note, ids(in.Quiet), err)
	}
	got := score.Score(in)
	for _, difference := range w.named.Differences(got) {
		t.Error(difference)
	}
	if got.Set.Name != "made-up" || got.Compared != 2 {
		t.Errorf("set %q, compared %d; want made-up and the 2 of the live set", got.Set.Name, got.Compared)
	}
}

// The file of -fault is scored against, not the copy inside the recording: here
// only its target differs, so this is the expected score "wrong-target".
func TestLoadScoresAgainstTheFaultFileGiven(t *testing.T) {
	w := newWorld(t)
	text, err := os.ReadFile(w.job.Fault)
	w.must(err)
	now := strings.Replace(string(text), `target: ['{job="scheduler"}']`, `target: ['{job="etcd"}']`, 1)
	if now == string(text) {
		t.Fatal("the target of the made-up fault is not the one this test changes")
	}
	w.write("wrong/example.yaml", now)
	w.job.Fault = w.path("wrong/example.yaml")

	in, _, err := score.Load(w.job)

	w.must(err)
	for _, difference := range caseNamed(t, "wrong-target").Differences(score.Score(in)) {
		t.Error(difference)
	}
}

// Every quiet run in the folder is handed over, whatever is wrong with it. Score
// refuses the ones that do not fit, with a reason.
func TestLoadTakesEveryQuietRunOfTheFolder(t *testing.T) {
	w := newWorld(t)
	w.add(w.quietRun("quiet0", "bed-old"))
	trial := w.quietRun("quiet-trial", "bed-a")
	trial.Recording.Manifest.Trial = true
	w.add(trial)
	differs := w.quietRun("quiet-differs", "bed-a")
	differs.Agreement.Same = false
	w.add(differs)
	w.add(w.quietRun("elsewhere", "bed-a"))
	w.must(os.Rename(w.path("recordings/elsewhere"), w.path("elsewhere")))
	w.must(os.Symlink(w.path("elsewhere"), w.path("recordings/elsewhere")))

	in, _, err := score.Load(w.job)

	if want := "elsewhere quiet-differs quiet-trial quiet0 quiet1 quiet2 quiet3"; err != nil || ids(in.Quiet) != want {
		t.Fatalf("quiet runs %q, want %q, error %v", ids(in.Quiet), want, err)
	}
	var refused []string
	for _, r := range score.Score(in).QuietRefused {
		for _, reason := range r.Reasons {
			refused = append(refused, r.ID+" "+reason.Kind)
		}
	}
	slices.Sort(refused)
	if want := []string{"quiet-differs agreement", "quiet-trial proof", "quiet0 bed"}; !slices.Equal(refused, want) {
		t.Errorf("refused %v, want %v", refused, want)
	}
}

// The run being scored is not a quiet run, and neither is another fault run.
func TestLoadTakesNoFaultRunAsQuiet(t *testing.T) {
	w := newWorld(t)
	other := w.named.Input.Run
	other.Recording.Manifest.ID = "another-run"
	w.add(other)

	in, _, err := score.Load(w.job)

	if err != nil || ids(in.Quiet) != "quiet1 quiet2 quiet3" {
		t.Errorf("quiet runs %q, error %v", ids(in.Quiet), err)
	}
}

// Only an accepted quiet run of this bed has to be there: no other could count.
func TestLoadAsksOnlyForWhatCouldCount(t *testing.T) {
	w := newWorld(t)
	w.write("index.tsv", header+
		"quiet1\tquiet\tyes\t\t1\ta\tu\tbed-a\n"+
		"quiet-rejected\tquiet\tno\ttrial\t1\ta\tu\tbed-a\n"+
		"quiet-older\tquiet\tyes\t\t1\ta\tu\tbed-old\n"+
		"fault-run\texample\tyes\t\t1\ta\tu\tbed-a\n")

	if _, note, err := score.Load(w.job); err != nil || note != "" {
		t.Errorf("note %q, error %v", note, err)
	}
}

func TestLoadSaysThatThereIsNoIndex(t *testing.T) {
	w := newWorld(t)
	w.job.Index = w.path("none.tsv")

	in, note, err := score.Load(w.job)

	if want := "there is no " + w.job.Index; err != nil || !strings.Contains(note, want) || len(in.Quiet) != 3 {
		t.Errorf("note %q, %d quiet runs, error %v", note, len(in.Quiet), err)
	}
}

// Every one of these ends the reading. None may leave a quiet run out, or read a
// file that does not belong, without a word.
func TestLoadRefuses(t *testing.T) {
	tests := []struct {
		breaks func(w *world)
		says   string
	}{
		{func(w *world) { w.job.ID = "gone" }, "open the recording in"},
		{func(w *world) { w.job.ID = "quiet1" }, "quiet1 is a quiet run: a quiet run is not scored"},
		{func(w *world) {
			w.must(os.Rename(w.path("recordings/run"), w.path("recordings/renamed")))
			w.job.ID = "renamed"
		}, "holds recording run"},
		{func(w *world) { w.job.Fault = w.path("example.yaml") }, "reading fault file"},
		{func(w *world) { w.job.Fault = scores + "/faults/other/other.yaml" },
			`is the file of fault "other", but the run is of fault "example"`},
		{func(w *world) { w.job.Fault = "" }, "reading fault file specs/faults/example.yaml"},
		{func(w *world) { // It can be entered, so the run opens, but not listed.
			w.must(os.Chmod(w.job.Recordings, 0o300))
			w.t.Cleanup(func() { w.must(os.Chmod(w.job.Recordings, 0o755)) })
		}, "permission denied"},
		{func(w *world) { w.must(os.Symlink("nowhere", w.path("recordings/zz"))) }, "stat "},
		{func(w *world) { w.must(os.Mkdir(w.path("recordings/zz"), 0o755)) }, "zz/manifest.json: no such file"},
		{func(w *world) { w.write("recordings/zz/manifest.json", "{}") }, "zz/manifest.json: read manifest"},
		{func(w *world) { w.must(os.Rename(w.path("recordings/quiet1"), w.path("recordings/zz"))) },
			"holds recording quiet1"},
		{func(w *world) { w.write("recordings/quiet2/extra", "") }, "extra is not listed in the manifest"},
		{func(w *world) { w.job.Index = w.root }, "is a directory"},
		{func(w *world) { w.write("index.tsv", "id\tfault\n") }, "does not start with the header of the index"},
		{func(w *world) { w.write("index.tsv", "") }, "does not start with the header of the index"},
		{func(w *world) { w.write("index.tsv", header+"quiet9\tquiet\tyes\n") }, "index.tsv has a line 2 that is not a run"},
		{func(w *world) { w.write("index.tsv", header+"quiet9\tquiet\tYes\t\t1\ta\tu\tbed-a\n") }, "index.tsv has a line 2 that is not a run"},
		{func(w *world) { w.write("index.tsv", header+"quiet9\tquiet\tyes\t\t1\ta\tu\t\n") }, "index.tsv has a line 2 that is not a run"},
		{func(w *world) { w.write("index.tsv", header+"\tquiet\tyes\t\t1\ta\tu\tbed-a\n") },
			"line 2 that is not a run"},
		// The lines before it need not be there, or are. Reading goes on after each.
		{func(w *world) {
			w.write("index.tsv", header+
				"fault-run\texample\tyes\t\t1\ta\tu\tbed-a\n"+
				"quiet-rejected\tquiet\tno\ttrial\t1\ta\tu\tbed-a\n"+
				"quiet-older\tquiet\tyes\t\t1\ta\tu\tbed-old\n"+
				"quiet1\tquiet\tyes\t\t1\ta\tu\tbed-a\n"+
				"quiet9\tquiet\tyes\t\t1\ta\tu\tbed-a\n")
		}, "recordings/get.sh quiet9"},
		{func(w *world) { w.must(os.Remove(w.path("runs/run/made-up.json"))) },
			"run/made-up.json: no such file or directory. To make it: noticed replay -recording run -set made-up -rules DIR"},
		{func(w *world) { w.must(os.Remove(w.path("runs/quiet2/live.json"))) },
			"To make it: noticed replay -recording quiet2 -set live -rules DIR -recordings"},
		{func(w *world) { w.write("runs/run/made-up.json", "{}") }, "made-up.json: read replay output"},
		{func(w *world) { w.stopEarly(w.named.Input.Run) },
			"recording run stopped early, so it cannot be replayed and gets no score file: never broken"},
		{func(w *world) { w.stopEarly(w.quietRun("quiet5", "bed-a")) }, "recording quiet5 stopped early"},
		{func(w *world) { w.change("run", "made-up", func(r *result.Replay) { r.Set.Name = "copied" }) },
			`made-up.json is of rule set "copied"`},
		{func(w *world) { w.change("quiet1", "live", func(r *result.Replay) { r.Set.Name = "other-live" }) },
			`live.json is of rule set "other-live"`},
		{func(w *world) { w.change("run", "made-up", func(r *result.Replay) { r.Recording = "quiet1" }) },
			`made-up.json is of recording "quiet1"`},
		{func(w *world) { w.change("quiet1", "live", func(r *result.Replay) { r.ManifestSHA256 = "other" }) },
			"live.json was made from another manifest"},
		{func(w *world) {
			w.change("run", "live", func(r *result.Replay) { r.RanLive, r.Agreement = false, nil })
		}, "live.json: ran_live is false"},
		{func(w *world) { w.change("run", "live", func(r *result.Replay) { r.Agreement = nil }) },
			"agreement is there only if the set ran live"},
		{func(w *world) { w.change("quiet3", "made-up", func(r *result.Replay) { r.Set.SHA256 = "v2" }) },
			"quiet run quiet3 and run run were replayed with other versions of the rule set made-up"},
	}
	for i, test := range tests {
		w := newWorld(t)
		test.breaks(w)

		_, _, err := score.Load(w.job)

		if err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("case %d: error %v, want one with %q", i, err, test.says)
		}
	}
}
