package table_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/table"
)

const predictionsHeader = "fault,name,rule_set,verdict,severity,minutes_to_firing,why,counts\n"

func predictions(t testing.TB, rows ...string) table.Predictions {
	t.Helper()
	got, err := table.ReadPredictions(strings.NewReader(predictionsHeader + strings.Join(rows, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestThePredictionIsTheLastColumn(t *testing.T) {
	for _, test := range []struct{ name, row, want string }{
		{"nothing written", "91,made up,set-a,,,,,yes", "not written"},
		{"a verdict alone", "91,made up,set-a,silent,,,,yes", "silent"},
		{"all of it, and why is not shown", `91,made up,set-a,named it,warning,12,"a made-up reason, long",yes`,
			"named it, severity warning, minutes 12"},
		{"had seen", "91,made up,set-a,symptom,,5,,no", "symptom, minutes 5 (had seen an early result)"},
		{"had seen, nothing written", "91,made up,set-a,,,,,no", "not written (had seen an early result)"},
		{"no verdict, so no prediction", "91,made up,set-a,,critical,3,,yes", "not written"},
	} {
		// A row for a fault without scores is ignored.
		all := table.Table{Scores: []result.Score{of("91-1", "bed", 600), of("91-2", "bed", 660)},
			Predictions: predictions(t, test.row, "99,made up,set-a,silent,,,,yes")}
		markdown, tsv := render(t, all)
		if row := strings.Split(markdown, "\n")[2]; !strings.HasSuffix(row, "| - | "+test.want+" |") {
			t.Errorf("%s: row %q, want it to end with %q", test.name, row, test.want)
		}
		lines := strings.Split(tsv, "\n")
		header, cells := strings.Split(lines[0], "\t"), strings.Split(lines[1], "\t")
		if i := slices.Index(header, "predicted"); i < 0 || cells[i] != test.want {
			t.Errorf("%s: TSV %q, want %q under predicted", test.name, lines[:2], test.want)
		}
	}
}

func TestWithoutPredictionsThereIsNoSuchColumn(t *testing.T) {
	markdown, tsv := render(t, table.Table{Scores: []result.Score{of("91-1", "bed", 600)}})
	if strings.Contains(markdown+tsv, "predicted") {
		t.Errorf("there is a column of predictions:\n%s%s", markdown, tsv)
	}
}

// Also a run that is not scored is in the table, so its fault and set need a row.
func TestEveryFaultAndSetInTheTableNeedsAPredictionRow(t *testing.T) {
	for name, scores := range map[string][]result.Score{
		"a scored run":     {of("91-1", "bed", 600)},
		"one that was not": {notScored("91-1", "bed")},
	} {
		all := table.Table{Scores: scores,
			Predictions: predictions(t, "91,made up,set-b,silent,,,,yes", "92,made up,set-a,silent,,,,yes")}
		markdown, err := all.Markdown(within)
		if err == nil || !strings.Contains(err.Error(), `no row for fault "91" and rule set "set-a"`) || markdown != "" {
			t.Errorf("%s: gave %q and %v, want no table and an error that says which row is missing", name, markdown, err)
		}
		if _, err := all.TSV(within); err == nil {
			t.Errorf("%s: a TSV without the row", name)
		}
	}
}

func TestReadPredictionsRefuses(t *testing.T) {
	row := "91,made up,set-a,silent,,,,yes\n"
	for name, test := range map[string]struct{ text, says string }{
		"nothing":                {"", "first line"},
		"another header":         {strings.Replace(predictionsHeader, "counts", "count", 1) + row, "first line"},
		"a column too few":       {predictionsHeader + "91,made up,set-a,silent,,,yes\n", "wrong number of fields"},
		"a column too many":      {predictionsHeader + "91,made up,set-a,silent,,,,yes,\n", "wrong number of fields"},
		"a quote without an end": {predictionsHeader + `91,"made up,set-a,silent,,,,yes`, "quote"},
		"no fault":               {predictionsHeader + ",made up,set-a,silent,,,,yes\n", "row 1"},
		"no rule set":            {predictionsHeader + "91,made up,,silent,,,,yes\n", "row 1"},
		"counts is neither":      {predictionsHeader + "91,made up,set-a,silent,,,,maybe\n", `"maybe"`},
		"one fault and set twice": {predictionsHeader + row + "91,again,set-a,symptom,,,,yes\n",
			`two rows for fault "91" and rule set "set-a"`},
	} {
		got, err := table.ReadPredictions(strings.NewReader(test.text))
		if err == nil || !strings.Contains(err.Error(), test.says) || got != nil {
			t.Errorf("%s: gave %v and %v, want nothing and an error with %q", name, got, err, test.says)
		}
	}
}

// The file of the owner is read as it is, and has a row for what milestone 2 puts
// in the table.
func TestThePredictionsOfTheRepositoryCanBeRead(t *testing.T) {
	file, err := os.Open("../../predictions.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := table.ReadPredictions(file)
	if err != nil {
		t.Fatal(err)
	}
	var scores []result.Score
	for _, fault := range []string{"01", "02", "03", "06", "09", "10"} {
		for _, set := range []string{"stack-defaults", "awesome"} {
			scores = append(scores, made(fault, set, fault+"-made-up", "silent"))
		}
	}
	render(t, table.Table{Scores: scores, Predictions: got})
}

func FuzzReadPredictions(f *testing.F) {
	for _, text := range []string{predictionsHeader, predictionsHeader + "91,a,set-a,named it,critical,1,why,no\n",
		predictionsHeader + "\"91\",\"a\nb\",set-a,\"a|b\",,,,yes\r\n", "fault\n91\n", "\"", ""} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got, err := table.ReadPredictions(strings.NewReader(text))
		if (err == nil) == (got == nil) {
			t.Errorf("%q: gave %v and %v, want predictions or an error", text, got, err)
		}
		for key, cell := range got {
			if cell == "" {
				t.Errorf("%q: nothing to show for %v", text, key)
			}
		}
	})
}
