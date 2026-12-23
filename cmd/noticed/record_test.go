package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	recorder "github.com/abd-ulbasit/who-noticed/internal/record"
)

// What is refused here never gets to a cluster: these tests need none.
func TestRecordRefuses(t *testing.T) {
	out := t.TempDir()
	t.Chdir("../..") // the recorder is run from the root of the repository
	tests := map[string]string{
		"":                                       "-fault is missing",
		"-fault specs/faults/02.yaml -window 5m": "a window is only for a trial",
		"-fault specs/faults/quiet.yaml -skip-injection": "a quiet run injects nothing",
		"-fault specs/faults/99.yaml":                    "99.yaml",
		"-fault specs/faults/02.yaml more":               `unknown argument "more"`,
		"-no-such-flag":                                  "flag provided but not defined",
	}
	for args, says := range tests {
		var stdout, stderr strings.Builder
		all := append([]string{"record", "-out", out}, strings.Fields(args)...)
		if status := run(all, &stdout, &stderr); status != 2 {
			t.Errorf("%q: status %d, want 2", args, status)
		}
		if !strings.Contains(stderr.String(), says) || stdout.Len() != 0 {
			t.Errorf("%q: stderr %q, stdout %q, want %q", args, stderr.String(), stdout.String(), says)
		}
	}
}

// A script that records must be able to tell a run that may be scored, or a good
// trial, from a run that was rejected.
func TestRecordStatus(t *testing.T) {
	for name, test := range map[string]struct {
		summary recorder.Summary
		status  int
	}{
		"accepted":              {recorder.Summary{Accepted: true, Problems: []string{}}, 0},
		"a trial":               {recorder.Summary{Trial: true, Problems: []string{"trial run: never scored"}}, 0},
		"a trial with more":     {recorder.Summary{Trial: true, Problems: []string{"trial run: never scored", "x"}}, 1},
		"one problem, no trial": {recorder.Summary{Problems: []string{"x"}}, 1},
	} {
		var stdout strings.Builder
		if status := answer(test.summary, "out", &stdout); status != test.status {
			t.Errorf("%s: status %d, want %d", name, status, test.status)
		}
		for _, says := range append(test.summary.Problems, "out") {
			if !strings.Contains(stdout.String(), says) {
				t.Errorf("%s: printed %q, want %q in it", name, stdout.String(), says)
			}
		}
	}
}

func TestPrometheusIsWhereTheBedPutsIt(t *testing.T) {
	env, err := os.ReadFile(filepath.Join("..", "..", "bed", "env.sh"))
	if err != nil || !strings.Contains(string(env), "PROM_URL="+prometheusURL+"\n") {
		t.Errorf("bed/env.sh does not set PROM_URL=%s (%v)", prometheusURL, err)
	}
}
