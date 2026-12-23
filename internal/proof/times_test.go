package proof_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

const ms = time.Millisecond

// Each limit is met exactly, which passes, and missed by 1 ms, which does not.
func TestTimeLimits(t *testing.T) {
	beforeEnds := func(d time.Duration) change {
		return func(r *recording.Recording) { move(r, 0, at(d-2*time.Second)) }
	}
	// The snapshot and the last sample move together, so only one rule speaks.
	snapshotAt := func(d time.Duration) change {
		return func(r *recording.Recording) { r.Manifest.Times.Snapshot, r.LastSample = end(d), end(d) }
	}
	// A check is repeated until it says broken, so "works" often comes first.
	brokenAfterWorks := func(d time.Duration) change {
		return func(r *recording.Recording) {
			answered(r, 1, proof.Works)
			r.Manifest.Checks = append(r.Manifest.Checks, ran("after", "02", proof.Broken, at(d-2*time.Second)))
		}
	}
	for name, test := range map[string]struct {
		run          func() recording.Recording
		passes, over change
		want         string
	}{
		"warm-up": {good,
			func(r *recording.Recording) { r.Manifest.Times.Healthy = at(-10 * time.Minute) },
			func(r *recording.Recording) { r.Manifest.Times.Healthy = at(-10*time.Minute + ms) },
			"inject_start is 9m59.999s after healthy, want at least 10m0s"},
		"before ends at the injection": {good, beforeEnds(0), beforeEnds(ms),
			"a check before the injection ended 1ms after inject_start"},
		"before ends long before": {good, beforeEnds(-15 * time.Second), beforeEnds(-15*time.Second - ms),
			"the last check before the injection ended 15.001s before inject_start, more than 15s"},
		"injection takes long": {good,
			func(r *recording.Recording) { r.Manifest.Times.InjectEnd = at(time.Minute); moveAfter(r, time.Minute) },
			func(r *recording.Recording) {
				r.Manifest.Times.InjectEnd = at(time.Minute + ms)
				moveAfter(r, time.Minute+ms)
			},
			`the injection took 1m0.001s, more than the 1m0s of fault "02"`},
		"injection ends before it starts": {good,
			func(r *recording.Recording) { r.Manifest.Times.InjectEnd = inject },
			func(r *recording.Recording) { r.Manifest.Times.InjectEnd = at(-ms) },
			"inject_end is 1ms before inject_start"},
		"the mark of a quiet run": {quiet,
			func(*recording.Recording) {},
			func(r *recording.Recording) { r.Manifest.Times.InjectEnd = at(ms) },
			"inject_start and inject_end of a quiet run are 1ms apart, want the same mark"},
		"the mark of a quiet run, the other way": {quiet,
			func(*recording.Recording) {},
			func(r *recording.Recording) { r.Manifest.Times.InjectEnd = at(-ms) },
			"inject_start and inject_end of a quiet run are 1ms apart, want the same mark"},
		"after starts too soon": {good,
			func(r *recording.Recording) { r.Manifest.Checks[1].Start = at(time.Second) },
			func(r *recording.Recording) { r.Manifest.Checks[1].Start = at(time.Second - ms) },
			`the after check of fault "02" started 1ms before inject_end`},
		"quiet, after starts too soon": {quiet,
			func(r *recording.Recording) { r.Manifest.Checks[3].Start = inject },
			func(r *recording.Recording) { r.Manifest.Checks[3].Start = at(-ms) },
			`the after check of fault "03" started 1ms before inject_end`},
		"broken comes late": {good,
			func(r *recording.Recording) { r.Manifest.Checks[1].End = at(time.Second + 3*time.Minute) },
			func(r *recording.Recording) { r.Manifest.Checks[1].End = at(time.Second + 3*time.Minute + ms) },
			`the first broken answer came 3m0.001s after inject_end, more than the 3m0s of fault "02"`},
		"broken comes late, after an early works": {good,
			brokenAfterWorks(time.Second + 3*time.Minute), brokenAfterWorks(time.Second + 3*time.Minute + ms),
			`the first broken answer came 3m0.001s after inject_end, more than the 3m0s of fault "02"`},
		"window_end too late": {good, func(*recording.Recording) {},
			func(r *recording.Recording) { r.Manifest.Times.WindowEnd = end(ms) },
			"window_end is 1h15m0.001s after inject_start, want 1h15m0s"},
		"window_end too soon": {good, func(*recording.Recording) {},
			func(r *recording.Recording) { r.Manifest.Times.WindowEnd = end(-ms) },
			"window_end is 1h14m59.999s after inject_start, want 1h15m0s"},
		"end starts too soon": {good,
			func(r *recording.Recording) { r.Manifest.Checks[2].Start = end(0) },
			func(r *recording.Recording) { r.Manifest.Checks[2].Start = end(-ms) },
			`the end check of fault "02" started 1ms before window_end`},
		"end starts too late": {good,
			func(r *recording.Recording) { move(r, 2, end(15*time.Second)) },
			func(r *recording.Recording) { move(r, 2, end(15*time.Second+ms)) },
			"the first check at the end started 15.001s after window_end, more than 15s"},
		"before check ends before it starts": {good,
			func(r *recording.Recording) { r.Manifest.Checks[0].Start = at(-time.Second) },
			func(r *recording.Recording) { r.Manifest.Checks[0].Start = at(-time.Second + ms) },
			`the before check of fault "02" ended 1ms before it started`},
		"after check ends before it starts": {good,
			func(r *recording.Recording) { r.Manifest.Checks[1].End = at(2 * time.Second) },
			func(r *recording.Recording) { r.Manifest.Checks[1].End = at(2*time.Second - ms) },
			`the after check of fault "02" ended 1ms before it started`},
		"end check ends before it starts": {good,
			func(r *recording.Recording) { r.Manifest.Checks[2].End = end(time.Second) },
			func(r *recording.Recording) { r.Manifest.Checks[2].End = end(time.Second - ms) },
			`the end check of fault "02" ended 1ms before it started`},
		"snapshot too soon": {good, snapshotAt(90 * time.Second), snapshotAt(90*time.Second - ms),
			"the snapshot was made 1ms before it was due"},
		"snapshot too late": {good, snapshotAt(105 * time.Second), snapshotAt(105*time.Second + ms),
			"the snapshot was made 15.001s after it was due, more than 15s"},
		"last sample too soon": {good,
			func(r *recording.Recording) { r.LastSample = end(76 * time.Second) },
			func(r *recording.Recording) { r.LastSample = end(76*time.Second - ms) },
			"the last sample is -15.001s from the snapshot, more than 15s"},
		"last sample too late": {good,
			func(r *recording.Recording) { r.LastSample = end(106 * time.Second) },
			func(r *recording.Recording) { r.LastSample = end(106*time.Second + ms) },
			"the last sample is 15.001s from the snapshot, more than 15s"},
	} {
		t.Run(name, func(t *testing.T) {
			passes, over := test.run(), test.run()
			test.passes(&passes)
			test.over(&over)
			expect(t, passes, limits(), []string{})
			expect(t, over, limits(), []string{test.want})
		})
	}
}

// move puts check i at start. It still takes 2 s, as every check of ran does.
func move(r *recording.Recording, i int, start time.Time) {
	c := &r.Manifest.Checks[i]
	c.Start, c.End = start, start.Add(2*time.Second)
}

// moveAfter puts the after check at d, for an injection that ends there.
func moveAfter(r *recording.Recording, d time.Duration) {
	r.Manifest.Checks[1] = ran("after", "02", proof.Broken, at(d))
}

// With several checks at one moment, the last to END counts before the
// injection, the first to START and the last to END after the window, and the
// first broken answer to END after the injection. Each check here starts in
// another order than it ends.
func TestSeveralChecksAtAMoment(t *testing.T) {
	r := severalQuiet()
	expect(t, r, limits(), []string{})
	r.Manifest.Times.Snapshot, r.LastSample = end(91*time.Second), end(91*time.Second)
	expect(t, r, limits(), []string{"the snapshot was made 29s before it was due"})
	expect(t, severalFault(), limits(), []string{})
}

func severalQuiet() recording.Recording {
	r := quiet()
	checks := r.Manifest.Checks
	checks[0].Start, checks[0].End = at(-30*time.Second), at(0)
	checks[1].Start, checks[1].End = at(-25*time.Second), at(-20*time.Second)
	checks[4].End = end(2 * time.Minute)
	checks[5].Start, checks[5].End = end(20*time.Second), end(22*time.Second)
	r.Manifest.Times.Snapshot, r.LastSample = end(121*time.Second), end(121*time.Second)
	return r
}

// severalFault has a broken answer that started first and ended too late, and
// one that started later and ended in time.
func severalFault() recording.Recording {
	r := good()
	r.Manifest.Checks[1].End = at(10 * time.Minute)
	r.Manifest.Checks = append(r.Manifest.Checks,
		ran("after", "02", proof.Unclear, at(3*time.Second)), ran("after", "02", proof.Broken, at(4*time.Second)))
	return r
}

// The limits come from the arguments, not from numbers in the code.
func TestOtherLimits(t *testing.T) {
	l := limits()
	l.Warmup, l.Window, l.AfterWindow = 11*time.Minute, time.Hour, 2*time.Minute
	expect(t, good(), l, []string{"the warm-up was set to 10m0s, want 11m0s",
		"the window was set to 1h15m0s, want 1h0m0s", "the snapshot was made 29s before it was due"})

	l = limits()
	l.ClockWithin = 10 * ms
	expect(t, good(), l, []string{
		"the last check before the injection ended 1s before inject_start, more than 10ms",
		"the first check at the end started 1s after window_end, more than 10ms",
		"the snapshot was made 1s after it was due, more than 10ms",
		"the last sample is -20ms from the snapshot, more than 10ms"})
}

// The order in which the manifest lists the checks changes nothing.
func TestOrderOfChecks(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	for range 200 {
		for _, run := range []recording.Recording{severalQuiet(), severalFault()} {
			random.Shuffle(len(run.Manifest.Checks), func(i, j int) {
				run.Manifest.Checks[i], run.Manifest.Checks[j] = run.Manifest.Checks[j], run.Manifest.Checks[i]
			})
			expect(t, run, limits(), []string{})
		}
		if t.Failed() {
			t.FailNow()
		}
	}
}

// The PRD: a "broken" that is earlier than the injection is not scored. Here the
// check starts after the injection, but the clock jumped back before it ended.
func TestBrokenBeforeTheInjection(t *testing.T) {
	r := good()
	r.Manifest.Checks[1].End = at(-5 * time.Minute)
	expect(t, r, limits(), []string{`the after check of fault "02" ended 5m2s before it started`})
}

// A quiet run has a check of every fault at each moment, so each early one is named.
func TestEveryEarlyCheckIsNamed(t *testing.T) {
	r := quiet()
	move(&r, 4, end(-2*time.Second))
	move(&r, 5, end(-time.Second))
	expect(t, r, limits(), []string{`the end check of fault "02" started 2s before window_end`,
		`the end check of fault "03" started 1s before window_end`})
}

// Without window_end there is nothing to measure the end check or the snapshot
// from, so no time is made up. The answers at the end are still asked for.
func TestNoWindowEnd(t *testing.T) {
	r := good()
	r.Manifest.Times.WindowEnd = time.Time{}
	answered(&r, 2, proof.Works)
	expect(t, r, limits(), []string{"window_end is missing",
		`the end check of fault "02" says works, want broken`})
	r.Manifest.Checks = r.Manifest.Checks[:2]
	expect(t, r, limits(), []string{`fault "02" has no check at moment "end"`, "window_end is missing"})
}

// Mistakes planted in the times of a good run. Each must be refused, but for the
// last two, which show how small a wrong clock goes unseen. Only the start of
// each message is compared.
func TestPlantedTimeMistakes(t *testing.T) {
	start := func(r *recording.Recording) []*time.Time {
		return []*time.Time{&r.Manifest.Times.InjectStart}
	}
	checks := func(r *recording.Recording, indexes ...int) []*time.Time {
		var times []*time.Time
		for _, i := range indexes {
			times = append(times, &r.Manifest.Checks[i].Start, &r.Manifest.Checks[i].End)
		}
		return times
	}
	fromInjection := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 1, 2), &m.InjectStart, &m.InjectEnd, &m.WindowEnd, &m.Snapshot, &r.LastSample)
	}
	manifest := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1, 2), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd, &m.Snapshot)
	}
	allButSnapshot := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1, 2), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd)
	}
	allButTheEnd := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd)
	}
	const (
		notTheWindow = "window_end is "
		endLate      = "the first check at the end started 2m1s after window_end, more than 15s"
	)
	for name, test := range map[string]struct {
		times func(*recording.Recording) []*time.Time
		shift time.Duration
		want  []string
	}{
		"inject_start alone 10 min later": {start, 10 * time.Minute, []string{
			"the last check before", "inject_end is", notTheWindow}},
		"inject_start alone 10 min earlier": {start, -10 * time.Minute, []string{
			"inject_start is", "a check before the injection ended", "the injection took", notTheWindow}},
		"inject_start alone 16 s later":   {start, 16 * time.Second, []string{"the last check before", "inject_end is", notTheWindow}},
		"inject_start alone 14 s later":   {start, 14 * time.Second, []string{"inject_end is", notTheWindow}},
		"inject_start alone 14 s earlier": {start, -14 * time.Second, []string{"a check before the injection ended", notTheWindow}},
		"all from the injection on 16 s later": {fromInjection, 16 * time.Second, []string{
			"the last check before the injection ended 17s before inject_start"}},
		"the whole manifest 2 min later":   {manifest, 2 * time.Minute, []string{"the last sample is -2m0.02s"}},
		"the whole manifest 2 min earlier": {manifest, -2 * time.Minute, []string{"the last sample is 1m59.98s"}},
		"all but the snapshot 2 min earlier": {allButSnapshot, -2 * time.Minute, []string{
			"the snapshot was made 2m1s after it was due"}},
		"all before the end checks 2 min earlier": {allButTheEnd, -2 * time.Minute, []string{
			endLate, "the snapshot was made 1m28s after it was due"}},
		"NOT caught: the whole manifest 14 s later":   {manifest, 14 * time.Second, []string{}},
		"NOT caught: the whole manifest 14 s earlier": {manifest, -14 * time.Second, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			r := good()
			for _, moment := range test.times(&r) {
				*moment = moment.Add(test.shift)
			}
			got := proof.Problems(r, limits())
			if !slices.EqualFunc(got, test.want, strings.HasPrefix) {
				t.Errorf("problems:\n got %q\nwant these beginnings %q", got, test.want)
			}
		})
	}
}
