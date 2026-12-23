package spec

import "testing"

func sums(t *testing.T, old, new string) [3]string {
	t.Helper()
	text := change(t, example, old, new)
	f, err := ReadFault(write(t, "02.yaml", text))
	if err != nil {
		t.Fatal(err)
	}
	return [3]string{f.CheckSHA256(), f.TargetSHA256(), f.ActionSHA256()}
}

func TestChecksumsChangeWithWhatTheyCover(t *testing.T) {
	base := sums(t, "format: 1", "format: 1")
	tests := []struct {
		name, old, new string
		check, target  bool // which of the two changes. ActionSHA256 changes with check, or alone
		action         bool
	}{
		{"name", "name: scheduler", "name: the scheduler", false, false, false},
		{"breaks", "New Pods", "All new Pods", false, false, false},
		{"asks", "get a node?", "ever get a node?", false, false, false},
		{"because", "it never starts", "it stays", false, false, false},
		{"same time written another way", "within: 3m", "within: 180s", false, false, false},
		{"check.run", "--timeout=30s", "--timeout=31s", true, false, true},
		{"works", "condition met'", "condition is met'", true, false, true},
		{"broken", "for the condition'", "for condition'", true, false, true},
		{"check.within", "within: 3m", "within: 4m", true, false, true},
		{"inject.run", "/tmp/scheduler.yaml \"$f\"", "/tmp/scheduler.yaml  \"$f\"", false, false, true},
		{"inject.within", "within: 1m", "within: 2m", false, false, true},
		{"target", `"KubeSchedulerDown"`, `"SchedulerDown"`, false, true, false},
		{"consequence", `cronjob="report"`, `cronjob="reports"`, false, true, false},
		{"target moved to consequences", "  - '{alertname=\"KubeSchedulerDown\"}'\nconsequences:\n  - because: The CronJob makes a new Pod, and it never starts.\n    match:\n",
			"consequences:\n  - because: x\n    match:\n      - '{alertname=\"KubeSchedulerDown\"}'\n", false, true, false},
	}
	for _, test := range tests {
		got := sums(t, test.old, test.new)
		for i, want := range [3]bool{test.check, test.target, test.action} {
			if changed := got[i] != base[i]; changed != want {
				t.Errorf("%s: checksum %d changed = %v, want %v", test.name, i, changed, want)
			}
		}
	}
}

// The example has one consequence. A second one is covered too.
func TestChecksumsCoverASecondConsequence(t *testing.T) {
	const last = `cronjob="report"}'`
	second := func(job string) [3]string {
		return sums(t, last, last+"\n  - {because: x, match: ['{job=\""+job+"\"}']}")
	}
	one, two := second("a"), second("b")
	if base := sums(t, last, last); one[1] == base[1] || one[1] == two[1] {
		t.Errorf("target checksums are %s without it, then %s and %s, want three different ones", base[1], one[1], two[1])
	}
}

// Recordings keep these. If the way they are computed changes, every recording
// made before stops matching its fault file, so that must be a decision.
func TestChecksumsStayTheSame(t *testing.T) {
	want := [3]string{
		"9dec9330064bf610483f85d5d09fb968ba0f6521c03a7649bb478d27482ef847",
		"b49775d686147dd0c5b12374af571373c23c333ad9d3dda62caddf5d46ff4f15",
		"956359312676f2d45140c0cacd2ecfc60a3ef1bfebbb1e19cec473eb1d41e798",
	}
	if got := sums(t, "format: 1", "format: 1"); got != want {
		t.Errorf("checksums are %q, want %q", got, want)
	}
}

func TestChecksumsOfTheQuietRun(t *testing.T) {
	f, err := ReadFault("testdata/faults/quiet.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if f.CheckSHA256() != "" || f.ActionSHA256() != "" {
		t.Errorf("the quiet run has checksums %q and %q, want none", f.CheckSHA256(), f.ActionSHA256())
	}
}

// Text cannot move from one part to the next without changing the checksum.
func TestSumKeepsThePartsApart(t *testing.T) {
	if sum("ab", "c") == sum("a", "bc") || sum("a", "") == sum("a") {
		t.Error("two different lists have one checksum")
	}
}
