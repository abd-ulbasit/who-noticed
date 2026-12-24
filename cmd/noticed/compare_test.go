package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// compareArgs hold made-up files in the form of BlindSpot's: one fault file and
// one result file with this outcome. Our one score of the fault is silent.
func compareArgs(t *testing.T, outcome string) (args []string, out string) {
	t.Helper()
	dir := t.TempDir()
	list := "fault\tset\tpath\tsha256\n"
	for _, f := range [][3]string{
		{"-", "fault.yaml", "id: made-up\nrelevant: [{alertname: MadeUpDown}]\n"},
		{"made-up", "result.json", `{"fault": "made-up", "status": "valid", "outcome": "` + outcome + `",
			"first_relevant_alert": "MadeUpDown", "harm_after_t0_s": 1, "seconds_after_harm": 2}`},
	} {
		if err := os.WriteFile(filepath.Join(dir, f[1]), []byte(f[2]), 0o644); err != nil {
			t.Fatal(err)
		}
		list += fmt.Sprintf("91\t%s\t%s\t%x\n", f[0], f[1], sha256.Sum256([]byte(f[2])))
	}
	runs := t.TempDir()
	writeScore(t, runs, result.Score{Recording: madeUpRun, Fault: "91", BedSHA256: "made-up-bed", Scored: true})
	out = filepath.Join(t.TempDir(), "answer.json")
	return []string{"compare", "-files", dir, "-list", textFile(t, list), "-runs", runs, "-limits", limitsFile,
		"-out", out}, out
}

// The screen may be a public log, so it says only where the answer is, whatever
// the answer is.
func TestCompareWritesTheAnswerAndShowsNoneOfIt(t *testing.T) {
	for outcome, answer := range map[string]string{"missed": `"agree"`, "caught": `"do not agree"`} {
		args, out := compareArgs(t, outcome)
		var stdout, stderr strings.Builder
		if status := run(args, &stdout, &stderr); status != 0 {
			t.Fatalf("status %d: %s", status, stderr.String())
		}
		if stdout.String() != "wrote "+out+"\n" || stderr.Len() != 0 {
			t.Errorf("printed %q and %q, want only where the file is", stdout.String(), stderr.String())
		}
		text, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range []string{`"fault": "91"`, `"answer": ` + answer, `"recording": "` + madeUpRun} {
			if !strings.Contains(string(text), part) {
				t.Errorf("outcome %s: the file lacks %s:\n%s", outcome, part, text)
			}
		}
	}
}

func TestCompareWritesNothingWhenItCannotAnswer(t *testing.T) {
	for _, test := range []struct {
		name, says string
		more       []string // given after the good arguments, so that they win
	}{
		{"no folder of their files", "-files is missing", []string{"-files", ""}},
		{"no file for the answer", "-out is missing", []string{"-out", ""}},
		{"a word too many", `unknown argument "more"`, []string{"more"}},
		{"an unknown flag", "flag provided but not defined", []string{"-more"}},
		{"no limits", "no-such-file", []string{"-limits", "no-such-file"}},
		{"no list", "no-such-file", []string{"-list", "no-such-file"}},
		{"no score", "no score file", []string{"-runs", "no-such-folder"}},
		// The score is of the set "made-up", and the list asks for another one.
		{"a score of another set", "not with the set", nil},
	} {
		args, out := compareArgs(t, "caught")
		if test.more == nil {
			text, err := os.ReadFile(args[slices.Index(args, "-list")+1])
			if err != nil {
				t.Fatal(err)
			}
			args = append(args, "-list", textFile(t, strings.Replace(string(text), "made-up\tresult", "other\tresult", 1)))
		}
		var stdout, stderr strings.Builder
		if status := run(append(args, test.more...), &stdout, &stderr); status != 2 {
			t.Errorf("%s: status %d, want 2", test.name, status)
		}
		if !strings.Contains(stderr.String(), test.says) || stdout.Len() != 0 {
			t.Errorf("%s: printed %q and %q, want %q", test.name, stdout.String(), stderr.String(), test.says)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s: an answer was written", test.name)
		}
	}
}

// An answer of an earlier run stays where it is, and must not pass for this one.
func TestCompareWarnsOfAnAnswerFromBefore(t *testing.T) {
	args, out := compareArgs(t, "caught")
	if err := os.WriteFile(out, []byte("from before"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if status := run(append(args, "-runs", "no-such-folder"), &stdout, &stderr); status != 2 {
		t.Fatalf("status %d, want 2", status)
	}
	says := out + " is still there, unchanged, from before. It is not the answer asked for now"
	if !strings.Contains(stderr.String(), says) || stdout.Len() != 0 {
		t.Errorf("printed %q and %q, want %q", stdout.String(), stderr.String(), says)
	}
	if text, err := os.ReadFile(out); err != nil || string(text) != "from before" {
		t.Errorf("the old file is now %q, %v", text, err)
	}
}
