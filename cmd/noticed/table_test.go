package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// scoreFolder is a folder of runs with one made-up score.
func scoreFolder(t *testing.T) string {
	t.Helper()
	runs := t.TempDir()
	if err := os.Mkdir(filepath.Join(runs, "made-up-run"), 0o755); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	err := result.WriteJSON(&text, result.Score{Format: 1, Recording: "made-up-run", Set: result.Set{Name: "made-up"},
		QuietUsed: []string{}, QuietRefused: []result.Refused{}, Problems: []result.Reason{},
		New: []result.NewAlert{}, LeftOut: []result.LeftOut{}, CannotBeJudged: []result.Unjudged{}, Notes: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runs, "made-up-run", "made-up.score.json")
	if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestTablePrintsTheScoresOfTheFolderGiven(t *testing.T) {
	runs := scoreFolder(t)
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"table", "-runs", runs}, "| made-up | made-up-run | not scored |"},
		{[]string{"table", "-runs", runs, "-tsv"}, "made-up\tmade-up-run\tnot scored\t"},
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
	if status := table([]string{"-runs", runs}, full{}, &stderr); status != 2 || !strings.Contains(stderr.String(), "disk full") {
		t.Errorf("a table that could not be written gave %d and %q", status, stderr.String())
	}
}
