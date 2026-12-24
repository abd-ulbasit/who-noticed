package table_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/table"
)

// of is a made-up recording of fault 91, scored "named it" the given seconds
// after the injection. The number in its name says how old it is.
func of(run, bed string, seconds float64) result.Score {
	s := made("91", "set-a", run, "named")
	s.BedSHA256, s.EarnedBy, s.Compared = bed, earned("MadeUpGone", "warning", seconds), 4
	return s
}

func notScored(run, bed string) result.Score {
	s := of(run, bed, 0)
	s.Scored, s.Verdict, s.VerdictIfPendingCounted, s.EarnedBy = false, "", "", nil
	s.Problems = []result.Reason{{Kind: "overload", Text: "made-up load over its limit"}}
	return s
}

// render gives both forms of the table.
func render(t testing.TB, all table.Table) (markdown, tsv string) {
	t.Helper()
	markdown, err := all.Markdown(within)
	if err != nil {
		t.Fatal(err)
	}
	tsv, err = all.TSV(within)
	if err != nil {
		t.Fatal(err)
	}
	return markdown, tsv
}

func leftOut(why string) result.LeftOut {
	return result.LeftOut{Rule: "made-up.yaml/group/0", Labels: map[string]string{"alertname": "MadeUpThere"}, Why: why}
}

// rows gives each row of the TSV of the scores: the cells of the named columns,
// with " / " between them.
func rows(t *testing.T, columns []string, scores ...result.Score) []string {
	t.Helper()
	tsv, err := table.Table{Scores: scores}.TSV(within)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(tsv, "\n"), "\n")
	header := strings.Split(lines[0], "\t")
	var got []string
	for _, line := range lines[1:] {
		cells := strings.Split(line, "\t")
		var picked []string
		for _, column := range columns {
			i := slices.Index(header, column)
			if i < 0 {
				t.Fatalf("no column %q in %q", column, header)
			}
			picked = append(picked, cells[i])
		}
		got = append(got, strings.Join(picked, " / "))
	}
	return got
}

func TestWhichRecordingsShareARow(t *testing.T) {
	// The first two agree: their times are a minute apart.
	one, two := of("91-1", "bed", 600), of("91-2", "bed", 660)
	second := of("92-1", "new", 60)
	second.Fault = "92"
	otherSet := of("91-1", "old", 600)
	otherSet.Set.Name = "set-b"
	columns := []string{"recordings", "minutes", "note", "bed_sha256", "scored recordings", "third missing"}
	shared := []string{"91-1, 91-2 / 10, 11 / - / bed / 2 / no"}
	for _, test := range []struct {
		name   string
		scores []result.Score
		want   []string
	}{
		{"two agree", []result.Score{one, two}, shared},
		{"the two swapped", []result.Score{two, one}, shared},
		{"one dropped", []result.Score{one}, []string{"91-1 / 10 / - / bed / 1 / no"}},
		{"exactly 5 minutes apart", []result.Score{one, of("91-2", "bed", 900)},
			[]string{"91-1, 91-2 / 10, 15 / - / bed / 2 / no"}},
		{"5 minutes and 1 second apart, oldest first", []result.Score{of("91-2", "bed", 901), one}, []string{
			"91-1 / 10 / the recordings disagree: alert_time / bed / 2 / yes",
			"91-2 / 15 / the recordings disagree: alert_time / bed / 2 / yes"}},
		// Two agree, and each still gets a row of its own: no majority.
		{"a third that differs", []result.Score{one, two, of("91-3", "bed", 1200)}, []string{
			"91-1 / 10 / the recordings disagree: alert_time / bed / 3 / no",
			"91-2 / 11 / the recordings disagree: alert_time / bed / 3 / no",
			"91-3 / 20 / the recordings disagree: alert_time / bed / 3 / no"}},
		{"an older test bed", []result.Score{two, of("91-0", "old", 60), one}, []string{
			"91-0 / 1 / another bed / old / 1 / no",
			"91-1, 91-2 / 10, 11 / - / bed / 2 / no"}},
		// The new one is the newest, so the others are of another bed now. What is counted of them stays.
		{"a recording of a later test bed added", []result.Score{one, two, of("91-3", "new", 60)}, []string{
			"91-1, 91-2 / 10, 11 / another bed / bed / 2 / no",
			"91-3 / 1 / - / new / 1 / no"}},
		{"two of an older bed disagree", []result.Score{of("91-0", "old", 60), of("91-1", "old", 600), two}, []string{
			"91-0 / 1 / another bed; the recordings disagree: alert_time / old / 2 / yes",
			"91-1 / 10 / another bed; the recordings disagree: alert_time / old / 2 / yes",
			"91-2 / 11 / - / bed / 1 / no"}},
		{"one that is not scored", []result.Score{one, notScored("91-3", "bed"), two}, []string{
			"91-1, 91-2 / 10, 11 / - / bed / 2 / no",
			"91-3 / - / - / bed / 2 / no"}},
		// It is never compared, so it does not take the note of the two that disagree.
		{"one that is not scored beside two that disagree",
			[]result.Score{one, of("91-2", "bed", 901), notScored("91-3", "bed")}, []string{
				"91-1 / 10 / the recordings disagree: alert_time / bed / 2 / yes",
				"91-2 / 15 / the recordings disagree: alert_time / bed / 2 / yes",
				"91-3 / - / - / bed / 2 / yes"}},
		{"one of an older bed that is not scored", []result.Score{notScored("91-0", "old"), one}, []string{
			"91-0 / - / another bed / old / 0 / no",
			"91-1 / 10 / - / bed / 1 / no"}},
		// The newest bed is that of the fault, also for a set that has no score on it.
		{"a rule set with a score on the older bed only", []result.Score{otherSet, two}, []string{
			"91-1 / 10 / another bed / old / 1 / no",
			"91-2 / 11 / - / bed / 1 / no"}},
		{"none scored", []result.Score{notScored("91-1", "bed")}, []string{"91-1 / - / - / bed / 0 / no"}},
		{"a later test bed of another fault", []result.Score{one, two, second}, []string{
			"91-1, 91-2 / 10, 11 / - / bed / 2 / no",
			"92-1 / 1 / - / new / 1 / no"}},
		// Every run counts for which bed is the newest, scored or not.
		{"the newest one is not scored", []result.Score{one, notScored("91-2", "new")}, []string{
			"91-1 / 10 / another bed / bed / 1 / no",
			"91-2 / - / - / new / 0 / no"}},
	} {
		if got := rows(t, columns, test.scores...); !slices.Equal(got, test.want) {
			t.Errorf("%s: got\n%s\nwant\n%s", test.name, strings.Join(got, "\n"), strings.Join(test.want, "\n"))
		}
	}
}

func TestTheNoteNamesEveryReason(t *testing.T) {
	other := of("91-2", "bed", 600)
	other.Verdict, other.VerdictIfPendingCounted = "symptom", "symptom"
	other.EarnedBy = earned("MadeUpStuck", "warning", 600)
	got := rows(t, []string{"note"}, of("91-1", "bed", 600), other)
	want := "the recordings disagree: verdict, alert"
	if !slices.Equal(got, []string{want, want}) {
		t.Errorf("got %q, want twice %q", got, want)
	}
}

// What agreement does not look at may differ in one row, and none of it is lost.
func TestASharedRowHidesNothing(t *testing.T) {
	other := of("91-2", "bed", 600)
	other.Compared, other.TargetChanged, other.CannotBeJudged = 5, true, []result.Unjudged{unjudged("A", "a")}
	other.VerdictIfPendingCounted = "silent"
	other.LeftOut = []result.LeftOut{{Why: result.FiredInQuietRun + "quiet-1"}}
	got := rows(t, []string{"verdict", "alert", "compared", "rules not judged", "left out because of a quiet run",
		"if pending counted"}, of("91-1", "bed", 600), other)
	want := "named it, named it* (target changed) / MadeUpGone / 4, 5 / 0, 1 / 0, 1 / -, silent"
	if !slices.Equal(got, []string{want}) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOnlyWhatAQuietRunTookOutIsCounted(t *testing.T) {
	s := of("91-1", "bed", 600)
	for _, why := range []string{result.FiredInQuietRun + "quiet-1", "severity info",
		result.FiredInQuietRun + "quiet-2, from a rule that cannot be judged", "made by the check",
		"cannot be judged"} {
		s.LeftOut = append(s.LeftOut, result.LeftOut{Why: why})
	}
	got := rows(t, []string{"left out because of a quiet run"}, s, notScored("91-2", "bed"))
	if !slices.Equal(got, []string{"2", "-"}) {
		t.Errorf("got %q, want 2, and - for the run that is not scored", got)
	}
}

// Scores of two versions of a rule set may not be compared, so there is no table,
// also when the other one is of another test bed or is not scored.
func TestAnotherVersionOfTheSetIsAnError(t *testing.T) {
	for name, other := range map[string]result.Score{
		"the same test bed": of("91-2", "bed", 600),
		"another test bed":  of("91-2", "old", 600),
		"not scored":        notScored("91-2", "bed"),
	} {
		other.Set.SHA256 = "v2"
		both := table.Table{Scores: []result.Score{of("91-1", "bed", 600), other}}
		markdown, err := both.Markdown(within)
		tsv, errTSV := both.TSV(within)
		for _, err := range []error{err, errTSV} {
			if err == nil || !strings.Contains(err.Error(), `"91-1" and "91-2"`) {
				t.Errorf("%s: error %v, want one that names both recordings", name, err)
			}
		}
		if markdown != "" || tsv != "" {
			t.Errorf("%s: gave a table with the error: %q %q", name, markdown, tsv)
		}
	}
}
