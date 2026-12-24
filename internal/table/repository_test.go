package table_test

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/table"
)

// The committed files, read as make table reads them: each accepted recording of a
// fault in the index is in a table with its row of predictions, on its test bed.
// And no run in the index is older than first.tsv says. So the pull request that
// lists a run of a new fault has to add its line to first.tsv.
func TestTheFilesOfTheRepositoryFitTogether(t *testing.T) {
	all := table.Table{
		Predictions: ofTheRepository(t, "predictions.csv", table.ReadPredictions),
		First:       ofTheRepository(t, "recordings/first.tsv", table.ReadFirst),
		Beds:        ofTheRepository(t, "recordings/milestones.tsv", table.ReadBeds),
		Written:     map[int]time.Time{},
	}
	// When the lines came to main is git's to say: here every line has some time.
	for line := range 1000 {
		all.Written[line] = firstStart
	}
	index, err := os.ReadFile("../../recordings/index.tsv")
	if err != nil {
		t.Fatal(err)
	}
	// make table sees the accepted runs alone, so the others are asked about here.
	if early := olderThanFirst(t, string(index), all.First); len(early) > 0 {
		t.Errorf("first.tsv has no start at or before these runs of the index: %q", early)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(index)), "\n")[1:] {
		cells := strings.Split(line, "\t")
		id, fault, accepted, bed := cells[0], cells[1], cells[2], cells[7]
		if accepted != "yes" || fault == "quiet" {
			continue
		}
		for _, set := range []string{"stack-defaults", "awesome"} {
			s := made(fault, set, id, "silent")
			s.BedSHA256 = bed
			all.Scores = append(all.Scores, s)
		}
	}
	if len(all.Scores) == 0 {
		t.Fatal("the index has no accepted recording of a fault")
	}
	render(t, all)
}

// What the reason of a run in the index says if it broke nothing: it was made to
// inject nothing, or it stopped before the injection. After any other reason the
// injection may have run, and the run counts.
var brokeNothing = []string{"the injection was skipped", "so nothing was broken"}

// olderThanFirst gives the ids in the text of recordings/index.tsv of the runs of
// a fault, accepted or not, that may have broken something before first.tsv says
// that the first recording of that fault started. A fault without a line there
// has no start, so each such run of it is one.
func olderThanFirst(t testing.TB, index string, first map[string]time.Time) []string {
	t.Helper()
	var early []string
	for _, line := range strings.Split(strings.TrimSpace(index), "\n")[1:] {
		cells := strings.Split(line, "\t")
		id, fault, reason := cells[0], cells[1], cells[3]
		says := func(words string) bool { return strings.Contains(reason, words) }
		if fault == "quiet" || slices.ContainsFunc(brokeNothing, says) {
			continue
		}
		// An id such as 02-20261223T203813Z-b7dc holds the time the run started.
		parts := strings.Split(id, "-")
		if len(parts) != 3 {
			t.Fatalf("run %q: its id is not fault, time and a name", id)
		}
		started, err := time.Parse("20060102T150405Z", parts[1])
		if err != nil {
			t.Fatalf("run %q: its id does not hold the time it started: %v", id, err)
		}
		if start, ok := first[fault]; !ok || started.Before(start) {
			early = append(early, id)
		}
	}
	return early
}

// A start in first.tsv that is too late errs in favour of a prediction, so a run
// that is not scored proves it wrong too.
func TestAlsoARunThatIsNotScoredCountsForTheFirstRecording(t *testing.T) {
	const tooEarly = "91-20260102T095959Z-000c"
	const stopped = "the run stopped early: "
	for _, test := range []struct {
		name, id, fault, accepted, reason string
		counts                            bool
	}{
		{"accepted", tooEarly, "91", "yes", "", true},
		{"rejected", tooEarly, "91", "no", "the machine was overloaded", true},
		{"the injection ran and did nothing", tooEarly, "91", "no",
			stopped + "the fault did not take effect: made up", true},
		{"the injection failed half way", tooEarly, "91", "no", stopped + "the injection ended with status 1: made up", true},
		{"at the same time", earlier, "91", "no", "made up", false},
		{"nothing was injected", tooEarly, "91", "no", "the injection was skipped; made up", false},
		{"etcd was slow", tooEarly, "91", "no",
			stopped + "etcd was slow before the injection, so nothing was broken: made up", false},
		{"etcd was not known", tooEarly, "91", "no",
			stopped + "etcd's commit time before the injection is not known, so nothing was broken", false},
		{"a quiet run", "quiet-20260102T095959Z-000c", "quiet", "no", "made up", false},
		{"first.tsv lacks the fault", "92-20260102T120000Z-000d", "92", "no", "made up", true},
	} {
		index := "a header\n" + strings.Join([]string{test.id, test.fault, test.accepted, test.reason,
			"1", "sum", "url", "bed"}, "\t") + "\n"
		var want []string
		if test.counts {
			want = []string{test.id}
		}
		got := olderThanFirst(t, index, map[string]time.Time{"91": firstStart})
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", test.name, got, want)
		}
	}
}

func ofTheRepository[T any](t *testing.T, path string, read func(io.Reader) (T, error)) T {
	t.Helper()
	file, err := os.Open("../../" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := read(file)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
