// Package repeat says whether recordings of the same outage disagree, and
// whether a third one is needed, as "When two recordings disagree" in
// specs/README.md defines it. It exists so that code, not a person, decides which
// outages are recorded again and which rows the table may put together. If it
// were wrong, two recordings with different results could pass for the same, and
// the table would show one of them as if it happened every time.
package repeat

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// The reasons why two recordings disagree, in the order of specs/README.md.
var order = []string{"verdict", "alert", "severity", "alert_time", "critical", "critical_time"}

// With this many scored recordings no further one is asked for.
const enough = 3

// Compare looks at the scores of one fault and rule set. Those of the test bed
// bed that are scored count. differ holds what any two of them differ in, each
// reason once. A third recording is missing when two differ and fewer than
// three count.
func Compare(bed string, scores []result.Score, within time.Duration) (differ []string, thirdMissing bool, err error) {
	var counted []result.Score
	for _, s := range scores {
		// Also for a score that does not count: it should not be in this list.
		if err := sameFaultAndSet(scores[0], s); err != nil {
			return nil, false, err
		}
		if s.Scored && s.BedSHA256 == bed {
			counted = append(counted, s)
		}
	}
	for i, a := range counted {
		for _, b := range counted[i+1:] {
			// They may be compared: one fault, set and bed, and both scored.
			differ = append(differ, reasons(a, b, within)...)
		}
	}
	slices.SortFunc(differ, func(a, b string) int {
		return cmp.Compare(slices.Index(order, a), slices.Index(order, b))
	})
	differ = slices.Compact(differ)
	return differ, len(differ) > 0 && len(counted) < enough, nil
}

// Disagree gives the reasons why two recordings disagree, in the order of
// specs/README.md, or none when they agree. within is repeat_within from
// specs/limits.yaml. Scores that may not be compared are an error, not an answer.
func Disagree(a, b result.Score, within time.Duration) ([]string, error) {
	if err := mayCompare(a, b); err != nil {
		return nil, err
	}
	return reasons(a, b, within), nil
}

// reasons is Disagree for two scores that may be compared.
func reasons(a, b result.Score, within time.Duration) []string {
	var found []string
	add := func(differs bool, reason string) {
		if differs {
			found = append(found, reason)
		}
	}
	add(a.Verdict != b.Verdict, "verdict")
	// A silent recording has no alert, so there is nothing to hold against it.
	if x, y := a.EarnedBy, b.EarnedBy; x != nil && y != nil {
		add(x.Alert != y.Alert, "alert")
		add(x.Severity != y.Severity, "severity")
		add(apart(x.Seconds, y.Seconds, within), "alert_time")
	}
	x, y := a.AnyCriticalSeconds, b.AnyCriticalSeconds
	add((x == nil) != (y == nil), "critical")
	add(x != nil && y != nil && apart(*x, *y, within), "critical_time")
	return found
}

// mayCompare holds the conditions of specs/README.md for comparing two recordings.
func mayCompare(a, b result.Score) error {
	if err := sameFaultAndSet(a, b); err != nil {
		return err
	}
	switch {
	case a.BedSHA256 != b.BedSHA256:
		return refuse(a, b, fmt.Errorf("test beds %q and %q", a.BedSHA256, b.BedSHA256))
	case !a.Scored || !b.Scored:
		return refuse(a, b, errors.New("one of them is not scored"))
	}
	return nil
}

func sameFaultAndSet(a, b result.Score) error {
	switch {
	case a.Fault != b.Fault:
		return refuse(a, b, fmt.Errorf("faults %q and %q", a.Fault, b.Fault))
	case a.Set != b.Set:
		return refuse(a, b, fmt.Errorf("rule sets %v and %v", a.Set, b.Set))
	}
	return nil
}

func refuse(a, b result.Score, why error) error {
	return fmt.Errorf("compare recordings %q and %q: %w", a.Recording, b.Recording, why)
}

// apart says whether two times in seconds are more than within apart. Each is
// rounded to the millisecond first, as a score has it: subtracted as they are,
// two times exactly 5 minutes apart can come out as a little more.
func apart(a, b float64, within time.Duration) bool {
	ms := math.Round(a*1000) - math.Round(b*1000)
	return math.Abs(ms) > float64(within.Milliseconds())
}
