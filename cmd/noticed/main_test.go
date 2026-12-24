package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// With this variable set, the test binary is the noticed program.
const asProgram = "NOTICED_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(asProgram) != "" {
		main()
		os.Exit(0) // main returned, so the real program would end with status 0
	}
	os.Exit(m.Run())
}

// Only a real process has arguments and an exit status. The other tests call
// run() and cannot see what main() does with them.
func TestProgramEndsWithTheStatusOfRun(t *testing.T) {
	command := exec.Command(os.Args[0], "score")
	command.Env = append(os.Environ(), asProgram+"=1")
	var stderr strings.Builder
	command.Stderr = &stderr
	err := command.Run()
	if command.ProcessState == nil {
		t.Fatalf("starting %s score: %v", os.Args[0], err)
	}
	if status := command.ProcessState.ExitCode(); status != 2 {
		t.Errorf("noticed score ended with status %d, want 2", status)
	}
	if says := "noticed score: -recording is missing"; !strings.Contains(stderr.String(), says) {
		t.Errorf("noticed score printed %q, want it to contain %q", stderr.String(), says)
	}
}

// No input here may end with status 0 or print a result.
func TestRunDoesNothingAndSaysWhy(t *testing.T) {
	tests := []struct {
		args []string
		says string
	}{
		{nil, "usage: noticed <command>"},
		{[]string{"recrod"}, `unknown command "recrod"`},
		{[]string{"replay"}, "-recording is missing"},
		{[]string{"score"}, "-recording is missing"},
		{[]string{"table", "-runs", "no-such-folder"}, "no score file"},
		{[]string{"table", "-tsv", "-runs", "no-such-folder"}, "no score file"},
		{[]string{"compare"}, "-files is missing"},
	}
	for _, test := range tests {
		var stdout, stderr strings.Builder
		if status := run(test.args, &stdout, &stderr); status != 2 {
			t.Errorf("run(%q) = %d, want 2", test.args, status)
		}
		if !strings.Contains(stderr.String(), test.says) {
			t.Errorf("run(%q) printed %q, want it to contain %q", test.args, stderr.String(), test.says)
		}
		if stdout.Len() != 0 {
			t.Errorf("run(%q) printed %q on stdout, want nothing", test.args, stdout.String())
		}
	}
}

func TestUsageListsEveryCommand(t *testing.T) {
	var stdout, stderr strings.Builder
	run(nil, &stdout, &stderr)
	for _, command := range []string{"record", "replay", "score", "table", "compare"} {
		if !strings.Contains(stderr.String(), "\n  "+command+" ") {
			t.Errorf("usage does not list %q:\n%s", command, stderr.String())
		}
	}
}
