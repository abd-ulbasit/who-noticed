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
		{"spaces beside no verdict are no text", "91,made up,set-a,, , , ,yes", "not written"},
		{"nor beside a verdict", "91,made up,set-a,silent, , ,,yes", "silent"},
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

// Two faults, two rule sets, one pair whose recordings disagree and so has two
// rows, and one recording of another test bed. Each pair has its own prediction,
// so that none can stand beside another.
func TestEachRowHasThePredictionOfItsFaultAndSet(t *testing.T) {
	second := func(fault, set, run string) result.Score { return made(fault, set, run, "silent") }
	all := table.Table{
		Scores: []result.Score{
			of("91-0", "another-bed", 600),
			second("91", "set-a", "91-1"), made("91", "set-a", "91-2", "symptom"),
			second("91", "set-b", "91-1"), second("91", "set-b", "91-2"),
			second("92", "set-a", "92-1"), second("92", "set-b", "92-1"),
		},
		Predictions: predictions(t, "92,made up,set-b,misleading,,,,yes", "92,made up,set-a,symptom,,,,yes",
			"91,made up,set-b,silent,,,,yes", "91,made up,set-a,named it,,,,yes"),
	}
	want := []string{
		"91 / set-a / 91-0 / named it",
		"91 / set-a / 91-1 / named it",
		"91 / set-b / 91-1, 91-2 / silent",
		"91 / set-a / 91-2 / named it",
		"92 / set-a / 92-1 / symptom",
		"92 / set-b / 92-1 / misleading",
	}
	markdown, tsv := render(t, all)
	// The table of Markdown ends at its first empty line.
	printed, _, _ := strings.Cut(markdown, "\n\n")
	var ofMarkdown []string
	for _, line := range strings.Split(printed, "\n") {
		if line != "" && !strings.HasPrefix(line, "|---") {
			ofMarkdown = append(ofMarkdown, strings.TrimSuffix(strings.TrimPrefix(line, "| "), " |"))
		}
	}
	for form, lines := range map[string][][]string{
		"Markdown": split(ofMarkdown, " | "),
		"TSV":      split(strings.Split(strings.TrimSuffix(tsv, "\n"), "\n"), "\t"),
	} {
		var got []string
		for _, cells := range lines[1:] {
			var picked []string
			for _, column := range []string{"fault", "rule set", "recordings", "predicted"} {
				picked = append(picked, cells[slices.Index(lines[0], column)])
			}
			got = append(got, strings.Join(picked, " / "))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: rows %q, want %q", form, got, want)
		}
	}
}

// split makes the cells of each line.
func split(lines []string, separator string) [][]string {
	var cells [][]string
	for _, line := range lines {
		cells = append(cells, strings.Split(line, separator))
	}
	return cells
}

func TestWithoutPredictionsThereIsNoSuchColumn(t *testing.T) {
	markdown, tsv := render(t, table.Table{Scores: []result.Score{of("91-1", "bed", 600)}})
	if strings.Contains(markdown+tsv, "predicted") {
		t.Errorf("there is a column of predictions:\n%s%s", markdown, tsv)
	}
}

// Also a run that is not scored is in the table, so its fault and set need a row.
func TestEveryFaultAndSetInTheTableNeedsAPredictionRow(t *testing.T) {
	scored := []result.Score{of("91-1", "bed", 600)}
	others := []string{"91,made up,set-b,silent,,,,yes", "92,made up,set-a,silent,,,,yes"}
	for name, test := range map[string]struct {
		scores []result.Score
		rows   []string
	}{
		"a scored run":     {scored, others},
		"one that was not": {[]result.Score{notScored("91-1", "bed")}, others},
		// The column is not left out, as it is without the flag.
		"a file with its first line alone": {scored, nil},
	} {
		all := table.Table{Scores: test.scores, Predictions: predictions(t, test.rows...)}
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
	const halfFilled = `fault "91", rule set "set-a": the verdict is empty or only spaces`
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
		// A forgotten verdict must not read as nothing written.
		"a severity without a verdict": {predictionsHeader + "91,made up,set-a,,critical,,,yes\n", halfFilled},
		"minutes without a verdict":    {predictionsHeader + "91,made up,set-a,,,3,,yes\n", halfFilled},
		"a why without a verdict":      {predictionsHeader + "91,made up,set-a,,,,a reason,no\n", halfFilled},
		"a verdict of spaces":          {predictionsHeader + "91,made up,set-a, ,,,,yes\n", halfFilled},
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
