package table_test

import (
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/table"
)

const (
	firstHeader   = "fault\tstart\trun\n"
	writtenHeader = "line\tseconds\n"
	bedsHeader    = "milestone\tbed_sha256\n"

	// Made-up recordings. Their ids hold the time they started, as real ones do.
	earlier = "91-20260102T100000Z-000a"
	later   = "91-20260102T120000Z-000b"

	before = ", written before the first recording of this outage"
	after  = ", written after it"
)

// firstStart is when the recording "earlier" started.
var firstStart = time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

// dated is a table of two recordings of fault 91 with one row of predictions,
// whose first recording started at firstStart. writtenAt has the time of each
// line of predictions.csv from line 2, the first under the header, as seconds
// after firstStart.
func dated(t testing.TB, row string, writtenAt ...int) table.Table {
	t.Helper()
	written := map[int]time.Time{}
	for i, seconds := range writtenAt {
		written[i+2] = firstStart.Add(time.Duration(seconds) * time.Second)
	}
	return table.Table{Scores: []result.Score{of(earlier, "bed", 600), of(later, "bed", 660)},
		Predictions: predictions(t, row), Written: written, First: map[string]time.Time{"91": firstStart}}
}

// cell is the cell of a column in the first row of the TSV.
func cell(t testing.TB, all table.Table, column string) string {
	t.Helper()
	_, tsv := render(t, all)
	lines := strings.Split(tsv, "\n")
	i := slices.Index(strings.Split(lines[0], "\t"), column)
	if i < 0 {
		t.Fatalf("no column %q in %q", column, lines[0])
	}
	return strings.Split(lines[1], "\t")[i]
}

func TestAPredictionSaysWhetherItCameBeforeTheFirstRecording(t *testing.T) {
	const silent = "91,made up,set-a,silent,,,,yes"
	for _, test := range []struct {
		name, row string
		writtenAt []int
		want      string
	}{
		{"a second before", silent, []int{-1}, "silent" + before},
		{"at the same time", silent, []int{0}, "silent" + after},
		{"a second after", silent, []int{1}, "silent" + after},
		{"all of it, and one that does not count", "91,made up,set-a,named it,warning,12,why,no", []int{-60},
			"named it, severity warning, minutes 12" + before + " (had seen an early result)"},
		// A row over two lines is as late as the latest of them.
		{"the last line came later", "91,made up,set-a,silent,,,\"why\nand why\",yes", []int{-60, 60}, "silent" + after},
		{"the first line came later", "91,made up,set-a,silent,,,\"why\nand why\",yes", []int{60, -60}, "silent" + after},
		{"both lines before", "91,made up,set-a,silent,,,\"why\nand why\",yes", []int{-60, -30}, "silent" + before},
		// What is not written has no date, so it needs none.
		{"not written", "91,made up,set-a,,,,,yes", nil, "not written"},
		{"not written, had seen", "91,made up,set-a,,,,,no", nil, "not written (had seen an early result)"},
	} {
		if got := cell(t, dated(t, test.row, test.writtenAt...), "predicted"); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

// A wrong answer here would say that the owner knew less than he did.
func TestADateThatCannotBeToldIsAnError(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*table.Table)
		says   string
	}{
		"a line of the row has no time": {func(all *table.Table) { delete(all.Written, 3) },
			"line 3 of predictions.csv"},
		"first.tsv lacks the fault": {func(all *table.Table) { all.First = map[string]time.Time{"92": firstStart} },
			`first.tsv has no line for fault "91"`},
		"a recording is older than first.tsv says": {
			func(all *table.Table) { all.First["91"] = firstStart.Add(time.Second) },
			"recording " + earlier + " started before"},
		"also one that was not scored": {func(all *table.Table) {
			all.Scores = append(all.Scores, notScored("91-20260101T000000Z-000c", "bed"))
		}, "recording 91-20260101T000000Z-000c started before"},
		"an id without a time": {func(all *table.Table) { all.Scores = append(all.Scores, of("91-made-up", "bed", 600)) },
			`recording "91-made-up"`},
	} {
		all := dated(t, "91,made up,set-a,silent,,,\"why\nand why\",yes", -60, -60)
		test.change(&all)
		refuses(t, name, all, test.says)
	}
}

// A fault without a written prediction needs its line in first.tsv too: the
// check of its recordings' times needs it.
func TestAlsoAFaultWithNothingWrittenNeedsALineInFirst(t *testing.T) {
	all := dated(t, "91,made up,set-a,,,,,yes")
	all.First = nil
	refuses(t, "nothing written", all, `first.tsv has no line for fault "91"`)
}

// refuses wants no table from either form, and an error that says why.
func refuses(t *testing.T, name string, all table.Table, says string) {
	t.Helper()
	for _, form := range []func(time.Duration) (string, error){all.Markdown, all.TSV} {
		got, err := form(within)
		if err == nil || !strings.Contains(err.Error(), says) || got != "" {
			t.Errorf("%s: gave %q and %v, want no table and an error with %q", name, got, err, says)
		}
	}
}

// The column is new. Every other cell stays as it was.
func TestEachRowNamesItsTestBed(t *testing.T) {
	all := table.Table{Scores: []result.Score{of("91-1", "old", 600), of("91-2", "new", 660)}}
	_, without := render(t, all)
	all.Beds = map[string]string{"old": "1", "new": "2"}
	markdown, with := render(t, all)
	if !strings.Contains(markdown, "| note | test bed |\n") || !strings.Contains(markdown, "| bed of milestone 2 |\n") {
		t.Errorf("Markdown does not name the beds:\n%s", markdown)
	}
	var beds []string
	old, lines := strings.Split(without, "\n"), strings.Split(with, "\n")
	for i := range len(lines) - 1 {
		cells := strings.Split(lines[i], "\t")
		at := slices.Index(strings.Split(lines[0], "\t"), "test bed")
		beds = append(beds, cells[at])
		if rest := strings.Join(slices.Delete(cells, at, at+1), "\t"); rest != old[i] {
			t.Errorf("line %d: the other cells are %q, were %q", i, rest, old[i])
		}
	}
	if want := []string{"test bed", "bed of milestone 1", "bed of milestone 2"}; !slices.Equal(beds, want) {
		t.Errorf("the column is %q, want %q", beds, want)
	}

	delete(all.Beds, "new")
	refuses(t, "a bed in no milestone", all, "test bed new")
}

// The readers of the three small files, each as a function that loses what it read.
var smallReaders = map[string]func(io.Reader) (int, error){
	"first":   func(r io.Reader) (int, error) { got, err := table.ReadFirst(r); return len(got), err },
	"written": func(r io.Reader) (int, error) { got, err := table.ReadWritten(r); return len(got), err },
	"beds":    func(r io.Reader) (int, error) { got, err := table.ReadBeds(r); return len(got), err },
}

func TestTheSmallFilesAreRead(t *testing.T) {
	first, err := table.ReadFirst(strings.NewReader(firstHeader + "91\t2026-01-02T10:00:00Z\thttps://example.com/1\n"))
	if err != nil || len(first) != 1 || !first["91"].Equal(firstStart) {
		t.Errorf("first: %v and %v", first, err)
	}
	// git counts seconds since 1970, so no time zone comes into it.
	seconds := strconv.FormatInt(firstStart.Unix(), 10)
	written, err := table.ReadWritten(strings.NewReader(writtenHeader + "7\t" + seconds + "\n"))
	if err != nil || len(written) != 1 || !written[7].Equal(firstStart) {
		t.Errorf("written: %v and %v", written, err)
	}
	beds, err := table.ReadBeds(strings.NewReader(bedsHeader + "1\taaa\n1\tbbb\n2\tccc\n"))
	if err != nil || len(beds) != 3 || beds["bbb"] != "1" || beds["ccc"] != "2" {
		t.Errorf("beds: %v and %v", beds, err)
	}
}

func TestTheSmallFilesRefuse(t *testing.T) {
	const run = "\thttps://example.com/1\n"
	for name, test := range map[string]struct{ reader, text, says string }{
		"first: nothing":           {"first", "", "first line"},
		"first: another header":    {"first", "fault\tstarted\trun\n", "first line"},
		"first: a column too few":  {"first", firstHeader + "91\t2026-01-02T10:00:00Z\n", "number of fields"},
		"first: another time zone": {"first", firstHeader + "91\t2026-01-02T15:00:00+05:00" + run, `"91"`},
		"first: no time zone":      {"first", firstHeader + "91\t2026-01-02T10:00:00" + run, `"91"`},
		"first: no fault":          {"first", firstHeader + "\t2026-01-02T10:00:00Z" + run, "fault"},
		"first: no link":           {"first", firstHeader + "91\t2026-01-02T10:00:00Z\t\n", "link"},
		"first: a fault twice": {"first", firstHeader + "91\t2026-01-02T10:00:00Z" + run +
			"91\t2026-01-03T10:00:00Z" + run, "twice"},
		"written: nothing":            {"written", "", "first line"},
		"written: no line number":     {"written", writtenHeader + "x\t5\n", `"x"`},
		"written: no time":            {"written", writtenHeader + "7\t\n", "line 7"},
		"written: a date, no seconds": {"written", writtenHeader + "7\t2026-01-02\n", "line 7"},
		"written: a line twice":       {"written", writtenHeader + "7\t5\n7\t6\n", "twice"},
		"beds: nothing":               {"beds", "", "first line"},
		"beds: no milestone":          {"beds", bedsHeader + "\taaa\n", "row 1"},
		"beds: a bed twice":           {"beds", bedsHeader + "1\taaa\n2\taaa\n", "twice"},
	} {
		got, err := smallReaders[test.reader](strings.NewReader(test.text))
		if err == nil || !strings.Contains(err.Error(), test.says) || got != 0 {
			t.Errorf("%s: gave %d and %v, want nothing and an error with %q", name, got, err, test.says)
		}
	}
}

func FuzzReadTheSmallFiles(f *testing.F) {
	for _, text := range []string{firstHeader + "91\t2026-01-02T10:00:00Z\tu\n", writtenHeader + "1\t2\n",
		bedsHeader + "1\taaa\n", "\"", "fault\tstart\trun\n\"91\"\t\t\n", ""} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		for name, reader := range smallReaders {
			if got, err := reader(strings.NewReader(text)); err != nil && got != 0 {
				t.Errorf("%s of %q: %d entries with the error %v", name, text, got, err)
			}
		}
	})
}

// The committed files, read as make table reads them: each accepted recording of a
// fault in the index is in a table with its row of predictions, on its test bed,
// and none of them is older than first.tsv says. So the pull request that lists
// a recording of a new fault has to add its line to first.tsv.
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
