package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// The limits of the judge, from the folder that the tests run in.
const limitsFile = "../../specs/limits.yaml"

// scoreFolder is a folder of runs with one made-up score.
func scoreFolder(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	writeScore(t, runs, result.Score{Recording: "made-up-run", Fault: "91"})
	return runs
}

// predictionsFile holds a made-up prediction for the score of scoreFolder.
func predictionsFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "predictions.csv")
	text := "fault,name,rule_set,verdict,severity,minutes_to_firing,why,counts\n91,x,made-up,made up,,,,no\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeScore puts a score of the made-up rule set where noticed score would.
func writeScore(t *testing.T, runs string, s result.Score) {
	t.Helper()
	s.Format, s.Set = 1, result.Set{Name: "made-up"}
	s.QuietUsed, s.QuietRefused, s.Problems = []string{}, []result.Refused{}, []result.Reason{}
	s.New, s.LeftOut = []result.NewAlert{}, []result.LeftOut{}
	s.CannotBeJudged, s.Notes = []result.Unjudged{}, []string{}
	if err := os.Mkdir(filepath.Join(runs, s.Recording), 0o755); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	if err := result.WriteJSON(&text, s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runs, s.Recording, "made-up.score.json")
	if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTablePrintsTheScoresOfTheFolderGiven(t *testing.T) {
	runs := scoreFolder(t)
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"table", "-limits", limitsFile, "-runs", runs}, "| made-up | made-up-run | not scored |"},
		{[]string{"table", "-limits", limitsFile, "-runs", runs, "-tsv"}, "made-up\tmade-up-run\tnot scored\t"},
		{[]string{"table", "-limits", limitsFile, "-runs", runs, "-predictions", predictionsFile(t)},
			"| made up (had seen an early result) |"},
		// What recordings/table.sh asks for the table.tsv of a milestone.
		{[]string{"table", "-limits", limitsFile, "-runs", runs, "-tsv", "-predictions", predictionsFile(t)},
			"\tmade up (had seen an early result)\t"},
	} {
		var stdout, stderr strings.Builder
		status := run(test.args, &stdout, &stderr)
		if status != 0 || !strings.Contains(stdout.String(), test.says) || stderr.Len() != 0 {
			t.Errorf("run(%q) = %d, printed %q and %q, want 0 and %q", test.args, status, stdout.String(),
				stderr.String(), test.says)
		}
	}
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestTableThatDidNothingSaysWhy(t *testing.T) {
	runs := scoreFolder(t)
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"-runs", runs, "extra"}, `unknown argument "extra"`},
		{[]string{"-runs", runs, "-limits", "not-there.yaml"}, "reading limits not-there.yaml"},
		{[]string{"-runs", runs, "-limits", limitsFile, "-predictions", "not-there.csv"}, "not-there.csv"},
		{[]string{"-runs", runs, "-limits", limitsFile, "-predictions", limitsFile}, "predictions " + limitsFile},
		{[]string{"-nothing"}, "flag provided but not defined"},
	} {
		var stdout, stderr strings.Builder
		status := table(test.args, &stdout, &stderr)
		if status != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.says) {
			t.Errorf("table(%q) = %d, printed %q and %q, want 2, nothing and %q", test.args, status, stdout.String(),
				stderr.String(), test.says)
		}
	}
	var stderr strings.Builder
	if status := table([]string{"-limits", limitsFile, "-runs", runs}, full{}, &stderr); status != 2 || !strings.Contains(stderr.String(), "disk full") {
		t.Errorf("a table that could not be written gave %d and %q", status, stderr.String())
	}
}

// Two made-up recordings whose alerts are 400 seconds apart share a row only if
// repeat_within of the limits file allows it.
func TestTableTakesRepeatWithinFromTheLimits(t *testing.T) {
	runs := t.TempDir()
	for run, seconds := range map[string]float64{"made-up-1": 100, "made-up-2": 500} {
		writeScore(t, runs, result.Score{Recording: run, Scored: true, Verdict: "named", VerdictIfPendingCounted: "named",
			EarnedBy: &result.Earned{Alert: "MadeUp", Severity: "warning", Seconds: seconds, Labels: map[string]string{}}})
	}
	limits, err := os.ReadFile(limitsFile)
	if err != nil {
		t.Fatal(err)
	}
	for within, says := range map[string]string{"5m": "| made-up-1 | named it |", "10m": "| made-up-1, made-up-2 | named it |"} {
		path := filepath.Join(t.TempDir(), "limits.yaml")
		text := strings.Replace(string(limits), "repeat_within: 5m", "repeat_within: "+within, 1)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr strings.Builder
		status := table([]string{"-runs", runs, "-limits", path}, &stdout, &stderr)
		if status != 0 || !strings.Contains(stdout.String(), says) {
			t.Errorf("repeat_within %s: status %d, printed %q and %q, want %q", within, status, stdout.String(),
				stderr.String(), says)
		}
	}
}
