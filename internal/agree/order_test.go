package agree_test

import (
	"flag"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

var seed = flag.Uint64("seed", 0, "seed of TestRandomFirings, 0 for a new one")

// one is a time an alert was active: pending only, or firing. Times are seconds.
type one struct {
	name       string
	start, end float64 // end 0: still open when the data ends
	firing     bool
}

// someOnes makes a few alerts that come and go. Between two times of one alert
// lie more than twice the limit, so that shifting them never joins them.
func someOnes(r *rand.Rand) []one {
	var ones []one
	for n := range 1 + r.IntN(4) {
		for start := r.Float64()*600 - 300; start < dataEnd-600; {
			o := one{name: "A" + strconv.Itoa(n), start: start, end: start + 1 + r.Float64()*300, firing: r.IntN(3) > 0}
			if r.IntN(8) == 0 {
				o.end = 0
			}
			ones = append(ones, o)
			if o.end == 0 {
				break
			}
			start = o.end + 121 + r.Float64()*1500
		}
	}
	return ones
}

// alerts writes each time as an entry of its own, as if from rules of its own,
// in a random order, with the Watchdog.
func alerts(r *rand.Rand, ones []one) []result.Alert {
	out := healthy(nil)
	for _, o := range ones {
		state := pending
		if o.firing {
			state = firing
		}
		changes := []result.Change{state(o.start)}
		if o.end != 0 {
			changes = append(changes, inactive(o.end))
		}
		out = append(out, alert(o.name, changes...))
	}
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// shifted moves every time by its own amount, up to most seconds either way.
func shifted(r *rand.Rand, ones []one, most float64) []one {
	out := slices.Clone(ones)
	for i := range out {
		by := (2*r.Float64() - 1) * most
		out[i].start += by
		if out[i].end != 0 {
			out[i].end += by
		}
	}
	return out
}

// firingsInWindow counts the firings of which either side starts in the window.
func firingsInWindow(a, b []one) int {
	count := 0
	in := func(s float64) bool { return s > 0 && s <= windowEnd }
	for i := range a {
		if a[i].firing && (in(a[i].start) || in(b[i].start)) {
			count++
		}
	}
	return count
}

func TestRandomFirings(t *testing.T) {
	s := *seed
	if s == 0 {
		s = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d. To run it again: go test -run RandomFirings -seed %d", s, s)
	r := rand.New(rand.NewPCG(s, 0))
	differed := 0
	const rounds = 2000
	for round := range rounds {
		ones := someOnes(r)
		a := alerts(r, ones)

		self := compare(a, a)
		if !self.Same || self.LargestSeconds != 0 || self.PendingDifferences != 0 || self.Compared != firingsInWindow(ones, ones) {
			t.Fatalf("round %d, a list against itself: %+v\n%+v", round, self, a)
		}

		near := shifted(r, ones, within.Seconds()-0.001)
		b := alerts(r, near)
		got := compare(a, b)
		if !got.Same || got.PendingDifferences != 0 || got.Compared != firingsInWindow(ones, near) {
			t.Fatalf("round %d, shifted by less than the limit: %+v\n%+v\n%+v", round, got, a, b)
		}
		// The order of the list does not matter.
		if again := compare(alerts(r, ones), alerts(r, near)); !reflect.DeepEqual(got, again) {
			t.Fatalf("round %d, another order: %+v, before %+v", round, again, got)
		}

		// Now a side that may differ: moved a little too far, one lost, one new.
		far := shifted(r, ones, 1.1*within.Seconds())
		if r.IntN(4) == 0 {
			lost := r.IntN(len(far))
			far = slices.Delete(far, lost, lost+1)
		}
		if r.IntN(4) == 0 {
			far = append(far, someOnes(r)[0])
		}
		b = alerts(r, far)
		ab, ba := compare(a, b), compare(b, a)
		if ab.Same != ba.Same || ab.Compared != ba.Compared || ab.LargestSeconds != ba.LargestSeconds ||
			ab.PendingDifferences != ba.PendingDifferences || len(ab.Differences) != len(ba.Differences) {
			t.Fatalf("round %d, the sides swapped: %+v, against %+v\n%+v\n%+v", round, ba, ab, a, b)
		}
		if !ab.Same {
			differed++
		}
	}
	// Without both outcomes the swap above would prove little. The share is far
	// from both bounds with any seed.
	t.Logf("%d of %d changed sides differ", differed, rounds)
	if differed < rounds/10 || differed > rounds*9/10 {
		t.Errorf("%d of %d changed sides differ", differed, rounds)
	}
}
