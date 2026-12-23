package agree_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// When two pairings are equally good, the times decide which is taken, not the
// side: each case is tried both ways round.
func TestEqualPairings(t *testing.T) {
	fire := func(times ...float64) []result.Alert {
		return healthy(list(alert("A", firing(times[0]), inactive(times[1]), firing(times[2]), inactive(times[3]))))
	}
	for _, c := range []struct {
		name       string
		one, other []result.Alert
		largest    float64
	}{
		// The later of the two would give 20 and 55.
		{"the one that started first is left out", fire(100, 101, 140, 141), fire(20, 110, 120, 130), 29},
		{"with the same start, the one that ended first", fire(100, 200, 205, 240), fire(100, 110, 150, 230), 50},
	} {
		for _, got := range []result.Agreement{compare(c.one, c.other), compare(c.other, c.one)} {
			if got.Compared != 1 || len(got.Differences) != 2 || got.LargestSeconds != c.largest {
				t.Errorf("%s: got %+v, want compared 1, 2 differences, largest %v", c.name, got, c.largest)
			}
		}
	}
}

// Two identical firings are the one case where the side decides: the replayed one
// is left out. That can change compared and largest_seconds, not the differences.
func TestIdenticalFirings(t *testing.T) {
	// fire makes one alert that fires for 5 s from each of the given seconds.
	fire := func(starts ...float64) []result.Alert {
		var changes []result.Change
		for _, s := range starts {
			changes = append(changes, firing(s), inactive(s+5))
		}
		return healthy(list(alert("A", changes...)))
	}
	// One that flaps every 30 s from before the injection to the end of the window.
	// The other side has the same first firing, and each later one 15 s after.
	flapping, late := []float64{-30}, []float64{-30}
	for s := 0.0; s <= windowEnd; s += 30 {
		if s < windowEnd {
			flapping = append(flapping, s)
		}
		late = append(late, s+15)
	}
	type counts struct {
		compared, differences int
		largest               float64
	}
	for _, c := range []struct {
		name                  string
		live, replayed        []result.Alert
		asGiven, swappedSides counts
	}{
		{"largest_seconds changes", fire(-110, -50, 0), fire(-50, 10), counts{1, 0, 60}, counts{1, 0, 10}},
		{"compared changes too", fire(flapping...), fire(late...), counts{151, 0, 45}, counts{150, 0, 15}},
	} {
		of := func(a result.Agreement) counts { return counts{a.Compared, len(a.Differences), a.LargestSeconds} }
		got, swapped := of(compare(c.live, c.replayed)), of(compare(c.replayed, c.live))
		if got != c.asGiven || swapped != c.swappedSides {
			t.Errorf("%s: got %+v and swapped %+v, want %+v and %+v", c.name, got, swapped, c.asGiven, c.swappedSides)
		}
	}
}

// flickers makes firings of one alert that are so short and close that several of
// one side can fit one of the other. They lie around the given second.
func flickers(r *rand.Rand, around float64) []one {
	var ones []one
	start := around - 150 + float64(r.IntN(100))
	for range r.IntN(5) {
		end := start + float64(1+r.IntN(40))
		if end == 0 {
			end = 1 // 0 stands for a firing that is still open
		}
		ones = append(ones, one{name: "A", start: start, end: end, firing: true})
		start = end + float64(1+r.IntN(40))
	}
	return ones
}

// fewestAlone tries every way of pairing, and gives how many firings that start
// in the window are left without a partner at the least.
func fewestAlone(a, b []one) int {
	needs := func(o one) int {
		if o.start > 0 && o.start <= windowEnd {
			return 1
		}
		return 0
	}
	near := func(x, y float64) bool { return max(x-y, y-x) <= within.Seconds() }
	taken := make([]bool, len(b))
	var try func(i int) int
	try = func(i int) int {
		if i == len(a) {
			left := 0
			for j := range b {
				if !taken[j] {
					left += needs(b[j])
				}
			}
			return left
		}
		best := needs(a[i]) + try(i+1)
		for j := range b {
			if !taken[j] && near(a[i].start, b[j].start) && near(a[i].end, b[j].end) {
				taken[j] = true
				best = min(best, try(i+1))
				taken[j] = false
			}
		}
		return best
	}
	return try(0)
}

// The pairing is checked against trying every pairing, at both ends of the window
// and in the middle.
func TestRandomPairing(t *testing.T) {
	s := *seed
	if s == 0 {
		s = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d. To run it again: go test -run RandomPairing -seed %d", s, s)
	r := rand.New(rand.NewPCG(s, 1))
	for round := range 20000 {
		around := []float64{0, 1000, windowEnd}[r.IntN(3)]
		ones, others := flickers(r, around), flickers(r, around)
		a, b := alerts(r, ones), alerts(r, others)
		got := compare(a, b)
		if want := fewestAlone(ones, others); len(got.Differences) != want {
			t.Fatalf("round %d: %d differences, the best pairing leaves %d\n%+v\n%+v\n%+v",
				round, len(got.Differences), want, got, a, b)
		}
		back := compare(b, a)
		if back.Compared != got.Compared || back.Same != got.Same {
			t.Fatalf("round %d, the sides swapped: %+v, against %+v\n%+v\n%+v", round, back, got, a, b)
		}
	}
}
