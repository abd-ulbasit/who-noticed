package scorecase

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The expected scores of this repository.
const scores = "../../specs/scores"

func readScores(t *testing.T) []Case {
	t.Helper()
	cases, err := ReadAll(scores)
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

// Every case there must be. One that is deleted has to show.
var allCases = strings.Fields(`
	named symptom misleading silent silent-with-unjudged-rules wrong-target
	target-after-consequence same-moment same-second critical-elsewhere
	injection-still-active injection-cleared-pending injection-cleared-firing
	injection-cleared-before injection-fires-at-it window-fires-at-end window-fires-after-end
	two-rules-one-active two-rules-look-back-active earliest-misleading exact-time
	quiet-other-pod quiet-other-job quiet-pending quiet-from-unjudged-rule
	quiet-in-warmup quiet-started-before-healthy quiet-ended-before-healthy quiet-after-window
	quiet-fourth-run quiet-fourth-run-other-bed
	missing-metric-fired look-back-on-target look-back-on-consequence look-back-on-neither
	look-back-target-after-consequence look-back-and-symptom look-back-and-misleading
	look-back-and-named look-back-in-quiet look-back-active look-back-active-and-symptom
	severity-info severity-none severity-unset made-by-check
	quiet-other-namespace quiet-other-name injection-pending-at-it
	target-and-consequence-at-once window-fires-twice same-moment-unset
	overloaded not-scored-trial not-scored-load-missing not-scored-differs
	not-scored-old-check not-scored-old-inject
	few-quiet-two few-quiet-twice few-quiet-trial few-quiet-overloaded few-quiet-differs
	few-quiet-other-bed few-quiet-other-fault few-quiet-old-check few-quiet-other-set
	scored-quiet-old-inject scored-compared-zero
	injection-fires-through quiet-ended-at-healthy quiet-fires-at-end
`)

func TestEveryCaseLoads(t *testing.T) {
	var names []string
	for _, c := range readScores(t) {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	want := slices.Sorted(slices.Values(allCases))
	if !slices.Equal(names, want) {
		t.Errorf("cases %v, want %v", names, want)
	}
}

// A case that asks about one thing must not be refused for another. A made-up
// run fails the rules for accepting a run, is overloaded or differs from its
// replay only where its case expects that. Its changes are within its data.
func TestMadeUpRunsAreWrongOnlyWhereTheCaseSays(t *testing.T) {
	// The cases that do not have three quiet runs.
	quietRuns := map[string]int{"few-quiet-two": 2, "quiet-fourth-run": 4, "quiet-fourth-run-other-bed": 4}
	for _, c := range readScores(t) {
		if want := cmp.Or(quietRuns[c.Name], 3); len(c.Input.Quiet) != want {
			t.Errorf("%s: %d quiet runs, want %d", c.Name, len(c.Input.Quiet), want)
		}
		check := func(side score.Side, expected []string) {
			id := side.Recording.Manifest.ID
			found := map[string]bool{
				"proof":     len(proof.Problems(side.Recording, c.Input.Limits)) > 0,
				"overload":  len(agree.Overloaded(side.Replay.Load, c.Input.Limits)) > 0,
				"agreement": !side.Agreement.Same,
			}
			for kind, is := range found {
				if is != slices.Contains(expected, kind) {
					t.Errorf("%s, %s: has a problem of kind %s: %t", c.Name, id, kind, is)
				}
			}
			for _, alert := range side.Replay.Alerts {
				for _, change := range alert.Changes {
					if change.At.Before(side.Replay.From) || change.At.After(side.Replay.To) {
						t.Errorf("%s, %s: %s changes at %v, outside its data", c.Name, id, alert.Rule, change.At)
					}
				}
			}
		}
		check(c.Input.Run, c.Want.NotScored)
		for _, side := range c.Input.Quiet {
			check(side, c.Want.QuietRefused[side.Recording.Manifest.ID])
		}
	}
}

// The cases about older and other fault files ask their question only if those
// files differ from the made-up fault where their names say, and nowhere else.
func TestOtherFaultFilesDifferAsNamed(t *testing.T) {
	read := func(name string) spec.Fault {
		f, err := spec.ReadFault(scores + "/faults/" + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	now := read("example")
	for _, other := range []struct {
		file                          string
		sameID, sameCheck, sameAction bool
	}{
		{"old-check/example", true, false, false},
		{"old-inject/example", true, true, false},
		{"other/other", false, true, true},
	} {
		f := read(other.file)
		got := []bool{f.ID == now.ID, f.CheckSHA256() == now.CheckSHA256(), f.ActionSHA256() == now.ActionSHA256(),
			f.TargetSHA256() == now.TargetSHA256()}
		if want := []bool{other.sameID, other.sameCheck, other.sameAction, true}; !slices.Equal(got, want) {
			t.Errorf("%s: same id, check, action, target %v, want %v", other.file, got, want)
		}
	}
}
