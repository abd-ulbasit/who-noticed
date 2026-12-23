package main

import (
	"strings"
	"testing"
)

// Nothing is built yet, so no input may end with status 0.
func TestRunDoesNothingAndSaysWhy(t *testing.T) {
	tests := []struct {
		args []string
		says string
	}{
		{nil, "usage: noticed <command>"},
		{[]string{"recrod"}, `unknown command "recrod"`},
		{[]string{"record"}, "noticed record: not built yet"},
		{[]string{"replay"}, "noticed replay: not built yet"},
		{[]string{"score"}, "noticed score: not built yet"},
		{[]string{"table"}, "noticed table: not built yet"},
	}
	for _, test := range tests {
		var stderr strings.Builder
		if status := run(test.args, &stderr); status != 2 {
			t.Errorf("run(%q) = %d, want 2", test.args, status)
		}
		if !strings.Contains(stderr.String(), test.says) {
			t.Errorf("run(%q) printed %q, want it to contain %q", test.args, stderr.String(), test.says)
		}
	}
}

func TestUsageListsEveryCommand(t *testing.T) {
	var stderr strings.Builder
	run(nil, &stderr)
	for _, command := range []string{"record", "replay", "score", "table"} {
		if !strings.Contains(stderr.String(), "\n  "+command+" ") {
			t.Errorf("usage does not list %q:\n%s", command, stderr.String())
		}
	}
}
