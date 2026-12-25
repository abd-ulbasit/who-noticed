package table_test

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
	"github.com/abd-ulbasit/who-noticed/internal/table"
)

// repeat_within of specs/limits.yaml.
const within = 5 * time.Minute

// made is a made-up score with the lists the reader asks for.
func made(fault, set, run, verdict string) result.Score {
	return result.Score{
		Format: 1, Recording: run, Fault: fault, Set: result.Set{Name: set, SHA256: "v1"}, BedSHA256: "bed",
		QuietUsed: []string{"quiet-1", "quiet-2", "quiet-3"}, QuietRefused: []result.Refused{},
		Scored: true, Problems: []result.Reason{}, Verdict: verdict, VerdictIfPendingCounted: verdict,
		New: []result.NewAlert{}, LeftOut: []result.LeftOut{}, CannotBeJudged: []result.Unjudged{}, Notes: []string{},
	}
}

func earned(alert, severity string, seconds float64) *result.Earned {
	return &result.Earned{Alert: alert, Rule: "made-up.yaml/group/0", Severity: severity, Seconds: seconds,
		Labels: map[string]string{"alertname": alert}}
}

func fresh(alert, severity string, seconds float64) result.NewAlert {
	return result.NewAlert{Rule: "made-up.yaml/group/0", Labels: map[string]string{"alertname": alert},
		Severity: severity, Seconds: seconds, Is: "other"}
}

func unjudged(alert, rule string, why ...string) result.Unjudged {
	u := result.Unjudged{Rule: rule, Alert: alert}
	for _, text := range why {
		u.Why = append(u.Why, result.Reason{Kind: "look_back", Text: text})
	}
	return u
}

// scores is each verdict, a second recording of one of the faults, which agrees
// with the first, a recording of an older test bed and two that disagree, one run
// that is not scored and one trial. The alert name with a | and a line break may
// not break a row.
func scores() []result.Score {
	dayOld := unjudged("MadeUpDayOld", "made-up.yaml/group/1", "looks back 24h5m")

	named := made("91", "set-a", "91-run", "named")
	named.EarnedBy, named.Compared = earned("MadeUpGone", "critical", 719.999), 4
	critical := 719.999
	named.AnyCriticalSeconds = &critical

	symptom := made("91", "set-b", "91-run", "symptom")
	symptom.EarnedBy, symptom.Compared = earned("MadeUpStuck", "warning", 720), 4
	symptom.PendingDifferences, symptom.VerdictIfPendingCounted = 1, "silent"
	symptom.UnjudgedMatch, symptom.CannotBeJudged = earned("MadeUpDayOld", "warning", 360), []result.Unjudged{dayOld}

	misleading := made("92", "set-a", "92-run", "misleading")
	misleading.EarnedBy, misleading.Compared = earned("MadeUp|Odd\nName", "unset", 300), 2
	misleading.TargetChanged = true
	misleading.New = []result.NewAlert{fresh("MadeUp|Odd\nName", "unset", 300), fresh("MadeUpLater", "critical", 420)}
	// Its "any critical" alert is not the one that earned the verdict.
	misleading.AnyCriticalSeconds = &misleading.New[1].Seconds
	misleading.UnjudgedMatch = earned("MadeUpDayOld", "warning", 360)
	misleading.CannotBeJudged = []result.Unjudged{dayOld}

	// Both sets on a second recording of fault 91.
	again := made("91", "set-a", "91-run-2", "named")
	again.EarnedBy, again.Compared = earned("MadeUpGone", "critical", 600), 4
	again.AnyCriticalSeconds = &again.EarnedBy.Seconds

	againOther := made("91", "set-b", "91-run-2", "symptom")
	againOther.EarnedBy, againOther.Compared = earned("MadeUpStuck", "warning", 660), 4
	againOther.VerdictIfPendingCounted = "unjudged"
	againOther.UnjudgedMatch = earned("MadeUpDayOld", "warning", 360)
	againOther.CannotBeJudged = []result.Unjudged{dayOld}

	cannot := made("92", "set-b", "92-run", "unjudged")
	cannot.EarnedBy, cannot.Compared = earned("MadeUpDayOld", "warning", 360), 2
	cannot.UnjudgedMatch, cannot.CannotBeJudged = cannot.EarnedBy, []result.Unjudged{dayOld}

	silent := made("93", "set-a", "93-run", "silent")
	silent.Compared = 3
	silent.QuietRefused = []result.Refused{{ID: "quiet-4", Reasons: []result.Reason{
		{Kind: "bed", Text: "another test bed"}, {Kind: "set", Text: "replayed with another version of the rule set"}}}}
	silent.LeftOut = []result.LeftOut{leftOut(result.FiredInQuietRun + "quiet-1"), leftOut("severity info")}
	silent.CannotBeJudged = []result.Unjudged{dayOld,
		unjudged("MadeUpNoData", "made-up.yaml/group/2", "no metric made_up_total", "looks back 48h0m")}
	// A rule that looks back counts also when it fired (specs/README.md).
	silent.CannotBeJudged[0].Fired = true

	refused := made("93", "set-b", "93-run", "")
	refused.Scored, refused.QuietUsed = false, []string{}
	refused.Problems = []result.Reason{{Kind: "overload", Text: "made-up load over its limit"},
		{Kind: "quiet_count", Text: "0 quiet runs fit, want at least 3"}}

	trial := made("91", "set-a", "91-trial", "")
	trial.Scored, trial.Problems = false, []result.Reason{{Kind: "proof", Text: "trial run: never scored"}}

	older := of("94-1", "older-bed", 60)
	quick := of("94-2", "bed", 100)
	slow := of("94-3", "bed", 500)
	older.Fault, quick.Fault, slow.Fault = "94", "94", "94"

	return []result.Score{named, symptom, again, againOther, misleading, cannot, silent, refused, older, quick, slow,
		trial}
}

// write puts a score where noticed score would.
func write(t testing.TB, runs, run, set string, s result.Score) {
	t.Helper()
	var text strings.Builder
	if err := result.WriteJSON(&text, s); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(runs, run, set+".score.json"), text.String())
}

func put(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t testing.TB, all []result.Score) table.Table {
	t.Helper()
	runs := t.TempDir()
	for _, s := range all {
		write(t, runs, s.Recording, s.Set.Name, s)
	}
	// What stands beside the score files is not looked at.
	put(t, filepath.Join(runs, "91-run", "set-a.json"), "a replay")
	put(t, filepath.Join(runs, "notes.txt"), "a file, not the folder of a run")
	got, err := table.Read(runs)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs. Got:\n%s", name, got)
	}
}

func TestTableOfMadeUpScores(t *testing.T) {
	markdown, tsv := render(t, read(t, scores()))
	golden(t, "table.md", markdown)
	golden(t, "table.tsv", tsv)
}

func TestOrderOfTheScoresDoesNotMatter(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	got := read(t, scores())
	var rows []string
	for _, s := range got.Scores {
		rows = append(rows, s.Fault+",made up,"+s.Set.Name+",silent,,,,yes")
	}
	slices.Sort(rows)
	got.Predictions = predictions(t, slices.Compact(rows)...)
	// The dates of the predictions need ids that hold a time, and first recordings.
	got.First, got.Written = map[string]time.Time{}, map[int]time.Time{}
	for i, s := range got.Scores {
		got.Scores[i].Recording = s.Fault + "-20260102T100000Z-" + s.Recording
		got.First[s.Fault] = firstStart
	}
	for line := range len(rows) + 2 {
		got.Written[line] = firstStart
	}
	markdown, tsv := render(t, got)
	for range 100 {
		random.Shuffle(len(got.Scores), func(i, j int) { got.Scores[i], got.Scores[j] = got.Scores[j], got.Scores[i] })
		if again, againTSV := render(t, got); again != markdown || againTSV != tsv {
			t.Fatalf("seed %d: the table depends on the order %v", seed, got.Scores)
		}
	}
}

func TestATrialIsOnlyMentionedIfThereWasOne(t *testing.T) {
	all := scores()
	without, _ := render(t, read(t, all[:len(all)-1]))
	if strings.Contains(without, "trial") {
		t.Errorf("there was no trial, but the text says:\n%s", without)
	}
}

// The score file says that a run was a trial only in the words of proof.
func TestATrialIsKnownByTheWordsOfProof(t *testing.T) {
	trial := recording.Recording{Manifest: recording.Manifest{Trial: true, StoppedEarly: "made up"}}
	s := made("91", "set-a", "91-trial", "")
	for _, text := range proof.Problems(trial, spec.Limits{}) {
		s.Problems = append(s.Problems, result.Reason{Kind: "proof", Text: text})
	}
	other := made("91", "set-a", "91-run", "silent")
	got := read(t, []result.Score{s, other})
	if !got.TrialSeen || !slices.EqualFunc(got.Scores, []string{"91-run"},
		func(s result.Score, run string) bool { return s.Recording == run }) {
		t.Errorf("trial seen %t, listed %v, want only 91-run", got.TrialSeen, got.Scores)
	}
}

func TestReadRefusesAndNamesTheFile(t *testing.T) {
	good := made("91", "set-a", "91-run", "silent")
	cases := map[string]struct {
		file  string // the file that the error must name
		plant func(t *testing.T, runs string)
	}{
		"same recording and set twice": {"copy/set-a.score.json", func(t *testing.T, runs string) {
			write(t, runs, "copy", "set-a", good)
		}},
		"another recording than its folder": {"91-other/set-a.score.json", func(t *testing.T, runs string) {
			write(t, runs, "91-other", "set-a", good)
		}},
		"another set than its name": {"91-run/set-b.score.json", func(t *testing.T, runs string) {
			write(t, runs, "91-run", "set-b", good)
		}},
		"not a score": {"92-run/set-a.score.json", func(t *testing.T, runs string) {
			put(t, filepath.Join(runs, "92-run", "set-a.score.json"), `{"format": 1}`)
		}},
		"cannot be read": {"92-run/set-a.score.json", func(t *testing.T, runs string) {
			put(t, filepath.Join(runs, "92-run", "set-a.score.json", "inside"), "a folder, not a file")
		}},
		"a run folder that cannot be read": {"92-run", func(t *testing.T, runs string) {
			folder := filepath.Join(runs, "92-run")
			write(t, runs, "92-run", "set-a", made("92", "set-a", "92-run", "silent"))
			if err := os.Chmod(folder, 0); err != nil {
				t.Fatal(err)
			}
			// So that the temporary folder can be removed.
			t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
		}},
		"a link that leads nowhere": {"92-run", func(t *testing.T, runs string) {
			if err := os.Symlink("nowhere", filepath.Join(runs, "92-run")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for name, c := range cases {
		runs := t.TempDir()
		write(t, runs, "91-run", "set-a", good)
		c.plant(t, runs)
		got, err := table.Read(runs)
		if want := filepath.Join(runs, c.file); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want one that names %s", name, err, want)
		}
		if len(got.Scores) != 0 {
			t.Errorf("%s: gave %d scores with the error", name, len(got.Scores))
		}
	}
}

func TestWithoutAScoreTheErrorSaysHowToMakeOne(t *testing.T) {
	empty, replayed := t.TempDir(), t.TempDir()
	put(t, filepath.Join(replayed, "91-run", "set-a.json"), "a replay")
	for _, runs := range []string{empty, replayed, filepath.Join(empty, "not-there")} {
		_, err := table.Read(runs)
		for _, want := range []string{"no score file", "noticed replay", "noticed score"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Read(%s): error %v, want one with %q", runs, err, want)
			}
		}
	}
}

// A name comes from a rule file or a fault file and may hold anything. It may
// not add a column or a line.
func FuzzNamesDoNotBreakTheTable(f *testing.F) {
	for _, name := range []string{"a|b", `a\|b`, "a\nb", "a\r\tb", "a\u2028b", `a\`, "*", "\r\r\n"} {
		f.Add(name)
	}
	f.Fuzz(func(t *testing.T, name string) {
		s := made(name, name, name, "misleading")
		s.EarnedBy = earned(name, name, 1)
		s.New = []result.NewAlert{fresh(name, name, 1)}
		s.QuietUsed = []string{name}
		s.CannotBeJudged = []result.Unjudged{unjudged(name, name, name)}
		// In a file of predictions a \r\n in quotes is read as \n, so the fault and set
		// of the score are the name as it is read.
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		read := strings.ReplaceAll(name, "\r\n", "\n")
		if read == "" {
			return
		}
		s.Fault, s.Set.Name, s.Recording = read, read, earlier
		// A verdict of only spaces is refused, so this one has a letter before the name.
		verdict := `"v` + strings.TrimPrefix(quoted, `"`)
		got := table.Table{Scores: []result.Score{s},
			Predictions: predictions(t, quoted+",made up,"+quoted+","+verdict+",,,,yes"),
			Written:     map[int]time.Time{}, First: map[string]time.Time{read: firstStart}}
		for line := range 3 + 3*strings.Count(name, "\n") {
			got.Written[line] = firstStart
		}

		asMarkdown, asTSV := render(t, got)
		tsv := strings.Split(strings.TrimSuffix(asTSV, "\n"), "\n")
		if len(tsv) != 2 || strings.Count(tsv[1], "\t") != strings.Count(tsv[0], "\t") || strings.ContainsRune(asTSV, '\r') {
			t.Errorf("name %q broke the TSV:\n%q", name, asTSV)
		}
		markdown := strings.Split(asMarkdown, "\n")
		if want := 27; len(markdown) != want || strings.ContainsRune(asMarkdown, '\r') {
			t.Errorf("name %q: %d lines of Markdown, want %d:\n%q", name, len(markdown), want, asMarkdown)
		}
		// A | that ends a cell is one without a \ of its own before it.
		row := strings.NewReplacer(`\\`, "", `\|`, "").Replace(markdown[2])
		if bars := strings.Count(row, "|"); bars != 14 {
			t.Errorf("name %q: the row has %d cell borders, want 14: %q", name, bars, markdown[2])
		}
	})
}
