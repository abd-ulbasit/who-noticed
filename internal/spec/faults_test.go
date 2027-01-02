package spec

// The checks and targets of the faults, with one loop for each thing that is judged. What is expected of a fault
// stands in one file for each group, faults_*_test.go, and allFaults joins them. Fault 2 has tests of its own, in
// fault02_test.go.
//
// testdata/faultNN holds what ran on GitHub runners: inject.run and check.run, and what the check printed. Each group
// says which output is which.

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"
)

// faultWant is what is expected of one fault.
type faultWant struct {
	id string
	// The longest times. Zero is the usual one: 1m for inject, 3m for check. Another one has its reason beside it.
	inject, check time.Duration
	// The answers of the real outputs, by the name of the file in testdata/faultNN without ".out".
	real   map[string]answer
	madeUp []madeUp
	// The lists are exact: one wide selector would turn "misleading" into "symptom" or into "named it".
	target, consequences []string
}

// madeUp is an output written by hand, not taken from a run.
type madeUp struct {
	name, output string
	want         answer
}

// Each group has a comment line of its own here and adds its name under it, so that two groups that are built at the
// same time do not change the same lines.
var allFaults = slices.Concat(
	// 4 and 5
	faults4and5,
	// 1, 3, 6, 9 and 10
	faultsOfMilestone2,
	// 7, 8, 15 and 18
	faults07081518,
	// 11, 13, 14 and 16
	faults11to16,
	// 12 and 17
	faults12and17,
	// 19 to 24
	faults19to24,
)

// What a check must make of an output: works, broken or, as neither, unclear.
type answer struct{ works, broken bool }

var (
	works   = answer{works: true}
	broken  = answer{broken: true}
	unclear = answer{}
)

const (
	refusedByServer = "The connection to the server was refused - did you specify the right host or port?"
	// What kubectl adds in front of a line when curl in a Pod was refused.
	exit7 = "command terminated with exit code 7\n"
)

// Each fault file has its expectations here, and each expectation its file.
func TestFaultFilesAreThese(t *testing.T) {
	want := []string{"02", quietID}
	for _, w := range allFaults {
		want = append(want, w.id)
	}
	slices.Sort(want)
	var ids []string
	for _, f := range faultFiles(t) {
		ids = append(ids, f.ID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("specs/faults holds %q, want %q", ids, want)
	}
}

// A fault file may hold only text that was tried on a cluster.
func TestFaultsAreWhatRan(t *testing.T) {
	for _, w := range allFaults {
		f := theFault(t, w.id)
		if strings.TrimSpace(f.Inject.Run) != ranOf(t, w.id, "inject.run") {
			t.Errorf("fault %s: inject.run is not the text that ran", w.id)
		}
		if strings.TrimSpace(f.Check.Run) != ranOf(t, w.id, "check.run") {
			t.Errorf("fault %s: check.run is not the text that ran", w.id)
		}
		inject, check := cmp.Or(w.inject, time.Minute), cmp.Or(w.check, 3*time.Minute)
		if f.Inject.Within != inject || f.Check.Within != check {
			t.Errorf("fault %s: within is %v for inject and %v for check, want %v and %v", w.id, f.Inject.Within, f.Check.Within, inject, check)
		}
	}
}

func TestFaultPatterns(t *testing.T) {
	for _, w := range allFaults {
		check := theFault(t, w.id).Check
		expect := func(name, output string, want answer) {
			if got := (answer{check.Works.MatchString(output), check.Broken.MatchString(output)}); got != want {
				t.Errorf("fault %s, %s: works and broken are %v, want %v", w.id, name, got, want)
			}
		}
		for name, want := range w.real {
			expect(name, ranOf(t, w.id, name+".out"), want)
		}
		expect("nothing said", "", unclear)
		expect("no API server", refusedByServer, unclear)
		for _, m := range w.madeUp {
			expect(m.name, m.output, m.want)
		}
	}
}

func TestFaultTargetsAndConsequences(t *testing.T) {
	for _, w := range allFaults {
		f := theFault(t, w.id)
		if got := texts(f.Target); !slices.Equal(got, w.target) {
			t.Errorf("fault %s: target is %q, want %q", w.id, got, w.target)
		}
		if got := texts(consequenceSelectors(f)); !slices.Equal(got, w.consequences) {
			t.Errorf("fault %s: consequences match %q, want %q", w.id, got, w.consequences)
		}
	}
}
