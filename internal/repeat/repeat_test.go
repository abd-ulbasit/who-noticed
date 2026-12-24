package repeat_test

import (
	"flag"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/repeat"
	"github.com/abd-ulbasit/who-noticed/internal/repeatcase"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The cases written by hand from specs/README.md.
const repeats = "../../specs/repeats"

// repeatWithin is the limit of the judge, from its file.
func repeatWithin(t *testing.T) time.Duration {
	t.Helper()
	limits, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return limits.RepeatWithin
}

// A case does not say which bed is asked about, so every bed of it is. In each
// case only one bed has more than one recording, so only that one can answer.
func TestCases(t *testing.T) {
	cases, err := repeatcase.ReadAll(repeats)
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(repeats)
	if err != nil {
		t.Fatal(err)
	}
	within, ran := repeatWithin(t), 0
	for _, c := range cases {
		var scores []result.Score
		var beds []string
		for _, r := range c.Recordings {
			score := r.Score
			score.BedSHA256 = r.Bed
			scores = append(scores, score)
			if !slices.Contains(beds, r.Bed) {
				beds = append(beds, r.Bed)
			}
		}
		var differ []string
		third := false
		for _, bed := range beds {
			reasons, missing, err := repeat.Compare(bed, scores, within)
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			differ, third = append(differ, reasons...), third || missing
		}
		if !slices.Equal(differ, c.Differ) || third != c.ThirdMissing {
			t.Errorf("%s: differ %v, third missing %v, want %v, %v", c.Name, differ, third, c.Differ, c.ThirdMissing)
		}
		ran++
	}
	if ran != len(files) {
		t.Errorf("ran %d of the %d cases in %s", ran, len(files), repeats)
	}
}

// named is a scored recording with an alert that many minutes after the injection.
func named(minutes float64) result.Score {
	return result.Score{
		Fault: "02", Set: result.Set{Name: "a-set", SHA256: "1"}, BedSHA256: "a", Scored: true, Verdict: "named",
		EarnedBy: &result.Earned{Alert: "SchedulerGone", Severity: "warning", Seconds: 60 * minutes},
	}
}

func TestTheLimitIsTheOneGiven(t *testing.T) {
	for within, want := range map[time.Duration][]string{time.Minute: {"alert_time"}, 2 * time.Minute: nil} {
		got, err := repeat.Disagree(named(10), named(12), within)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("2 minutes apart with %s: %v, %v, want %v", within, got, err, want)
		}
	}
}

// Exactly 5 minutes apart, but not once each time is multiplied by 1000: the
// first product falls just below its whole millisecond, so cutting off instead of
// rounding would make this pair 300001 ms apart.
func TestExactlyTheLimitApart(t *testing.T) {
	a, b := named(0), named(0)
	a.EarnedBy.Seconds, b.EarnedBy.Seconds = 256.001, 556.001
	for _, pair := range [][2]result.Score{{a, b}, {b, a}} {
		if got, err := repeat.Disagree(pair[0], pair[1], 5*time.Minute); err != nil || got != nil {
			t.Errorf("answered %v, error %v, want no reason", got, err)
		}
	}
}

// Three recordings that differ in every point, so every place in the order of
// the table of specs/README.md is held. No pair differs in all six.
func TestAllReasonsInTheOrderOfTheTable(t *testing.T) {
	early, late := 600.0, 1200.0
	one, two, three := named(10), named(17), named(10)
	two.Verdict, two.EarnedBy.Alert, two.EarnedBy.Severity = "symptom", "TargetGone", "critical"
	one.AnyCriticalSeconds, three.AnyCriticalSeconds = &early, &late
	differ, _, err := repeat.Compare("a", []result.Score{one, two, three}, 5*time.Minute)
	want := []string{"verdict", "alert", "severity", "alert_time", "critical", "critical_time"}
	if err != nil || !slices.Equal(differ, want) {
		t.Errorf("differ %v, error %v, want %v", differ, err, want)
	}
}

// Two disagree among four, so three have been passed and no more is asked for.
func TestFourAreEnough(t *testing.T) {
	scores := []result.Score{named(10), named(20), named(10), named(10)}
	differ, third, err := repeat.Compare("a", scores, 5*time.Minute)
	if err != nil || third || !slices.Equal(differ, []string{"alert_time"}) {
		t.Errorf("differ %v, third missing %v, error %v", differ, third, err)
	}
}

var otherThan = map[string]func(*result.Score){
	"another fault":                func(s *result.Score) { s.Fault = "03" },
	"another rule set":             func(s *result.Score) { s.Set.Name = "b-set" },
	"another version of the rules": func(s *result.Score) { s.Set.SHA256 = "2" },
}

func TestDisagreeRefuses(t *testing.T) {
	refused := map[string]func(*result.Score){
		"another bed": func(s *result.Score) { s.BedSHA256 = "b" },
		"not scored":  func(s *result.Score) { s.Scored = false },
	}
	for name, change := range otherThan {
		refused[name] = change
	}
	for name, change := range refused {
		other := named(10)
		change(&other)
		for _, pair := range [][2]result.Score{{named(10), other}, {other, named(10)}} {
			if got, err := repeat.Disagree(pair[0], pair[1], time.Minute); err == nil || got != nil {
				t.Errorf("%s: answered %v, error %v, want only an error", name, got, err)
			}
		}
	}
}

// A score of another fault or set is a mistake of the caller, also when it is of
// another bed or not scored, and so would not have counted.
func TestCompareRefuses(t *testing.T) {
	for name, change := range otherThan {
		for _, scored := range []bool{true, false} {
			other := named(10)
			change(&other)
			other.Scored, other.BedSHA256 = scored, "b"
			differ, third, err := repeat.Compare("a", []result.Score{named(10), named(20), other}, time.Minute)
			if err == nil || differ != nil || third {
				t.Errorf("%s, scored %v: differ %v, third %v, error %v", name, scored, differ, third, err)
			}
		}
	}
}

func TestNoRecordingAsksForNothing(t *testing.T) {
	differ, third, err := repeat.Compare("a", nil, time.Minute)
	if err != nil || differ != nil || third {
		t.Errorf("differ %v, third %v, error %v", differ, third, err)
	}
}

var seed = flag.Uint64("seed", 0, "seed of TestOrderDoesNotMatter, 0 for a new one")

// some gives a recording of one fault and set. All its values come from small
// sets, so that two often differ in some points and not in others.
func some(r *rand.Rand) result.Score {
	s := named(float64(10 + 3*r.IntN(5)))
	s.BedSHA256 = []string{"a", "a", "a", "b"}[r.IntN(4)]
	s.Scored = r.IntN(5) > 0
	s.Verdict = []string{"named", "symptom"}[r.IntN(2)]
	s.EarnedBy.Alert = []string{"SchedulerGone", "TargetGone"}[r.IntN(2)]
	s.EarnedBy.Severity = []string{"critical", "warning"}[r.IntN(2)]
	if r.IntN(3) == 0 {
		s.EarnedBy = nil
	}
	if r.IntN(3) > 0 {
		at := float64(600 + 180*r.IntN(5))
		s.AnyCriticalSeconds = &at
	}
	return s
}

func TestOrderDoesNotMatter(t *testing.T) {
	s := *seed
	if s == 0 {
		s = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d, again with: go test ./internal/repeat -run OrderDoes -seed %d", s, s)
	r := rand.New(rand.NewPCG(s, 0))
	for range 1000 {
		scores := make([]result.Score, 2+r.IntN(3))
		for i := range scores {
			scores[i] = some(r)
		}
		differ, third, err := repeat.Compare("a", scores, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		r.Shuffle(len(scores), func(i, j int) { scores[i], scores[j] = scores[j], scores[i] })
		differ2, third2, err := repeat.Compare("a", scores, 5*time.Minute)
		if err != nil || !slices.Equal(differ, differ2) || third != third2 {
			t.Fatalf("in another order %v, %v, error %v, not %v, %v: %+v", differ2, third2, err, differ, third, scores)
		}
		one, two := scores[0], scores[1]
		two.BedSHA256, one.Scored, two.Scored = one.BedSHA256, true, true
		forth, err := repeat.Disagree(one, two, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		back, err := repeat.Disagree(two, one, 5*time.Minute)
		if err != nil || !slices.Equal(forth, back) {
			t.Fatalf("one way %v, the other %v, error %v: %+v and %+v", forth, back, err, one, two)
		}
	}
}
