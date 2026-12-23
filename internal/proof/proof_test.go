package proof_test

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Every run in these tests is injected at inject, and its window ends at windowEnd.
var (
	inject    = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	windowEnd = inject.Add(75 * time.Minute)
)

func at(d time.Duration) time.Time  { return inject.Add(d) }
func end(d time.Duration) time.Time { return windowEnd.Add(d) }

func limits() spec.Limits {
	return spec.Limits{Window: 75 * time.Minute, Warmup: 10 * time.Minute, ClockWithin: 15 * time.Second, AfterWindow: 90 * time.Second}
}

func fault(id string) spec.Fault {
	return spec.Fault{
		ID:     id,
		Inject: &spec.Script{Within: time.Minute, Run: "break " + id},
		Check: &spec.Check{Within: 3 * time.Minute, Run: "look at " + id,
			Works: regexp.MustCompile(id + " works"), Broken: regexp.MustCompile(id + " is broken")},
	}
}

// ran is one check that took 2 s and printed what belongs to its answer.
func ran(moment, id string, answer proof.Answer, start time.Time) recording.CheckRun {
	output := map[proof.Answer]string{proof.Works: id + " works", proof.Broken: id + " is broken", proof.Unclear: "no idea"}
	return recording.CheckRun{Moment: moment, Fault: id, CheckSHA256: fault(id).CheckSHA256(),
		Start: start, End: start.Add(2 * time.Second), Answer: string(answer), Output: output[answer]}
}

func run(id string, faults []spec.Fault, injectEnd time.Time, checks ...recording.CheckRun) recording.Recording {
	return recording.Recording{
		Faults:     faults,
		LastSample: end(91*time.Second - 20*time.Millisecond),
		Manifest: recording.Manifest{
			Format: 1, CommitClean: true, Commit: "c0ffee",
			Fault:    recording.FaultRef{ID: id},
			Settings: recording.Settings{WarmupSeconds: 600, WindowSeconds: 4500},
			Times: recording.Times{Healthy: at(-11 * time.Minute), InjectStart: inject, InjectEnd: injectEnd,
				WindowEnd: windowEnd, Snapshot: end(91 * time.Second)},
			Checks: checks,
		},
	}
}

// good is a fault run that may be scored. Its checks: 0 before, 1 after, 2 end.
func good() recording.Recording {
	r := run("02", []spec.Fault{fault("02")}, at(time.Second),
		ran("before", "02", proof.Works, at(-3*time.Second)),
		ran("after", "02", proof.Broken, at(2*time.Second)),
		ran("end", "02", proof.Broken, end(time.Second)))
	r.Manifest.Fault.ActionSHA256 = fault("02").ActionSHA256()
	return r
}

// quiet is a quiet run that may be scored, with the checks of two faults.
// Its checks: 0 and 1 before, 2 and 3 after, 4 and 5 end.
func quiet() recording.Recording {
	return run("quiet", []spec.Fault{fault("02"), fault("03")}, inject,
		ran("before", "02", proof.Works, at(-6*time.Second)),
		ran("before", "03", proof.Works, at(-3*time.Second)),
		ran("after", "02", proof.Works, at(time.Second)),
		ran("after", "03", proof.Works, at(4*time.Second)),
		ran("end", "02", proof.Works, end(time.Second)),
		ran("end", "03", proof.Works, end(4*time.Second)))
}

// answered changes what a check printed and what was stored about it, together.
func answered(r *recording.Recording, i int, answer proof.Answer) {
	c := r.Manifest.Checks[i]
	changed := ran(c.Moment, c.Fault, answer, c.Start)
	r.Manifest.Checks[i].Answer, r.Manifest.Checks[i].Output = changed.Answer, changed.Output
}

type change = func(r *recording.Recording)

func expect(t *testing.T, r recording.Recording, l spec.Limits, want []string) {
	t.Helper()
	got := proof.Problems(r, l)
	if got == nil {
		t.Error("the list is nil, which is written to JSON as null")
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems:\n got %q\nwant %q", got, want)
	}
}

func TestClassify(t *testing.T) {
	for output, want := range map[string]proof.Answer{
		"02 works":                 proof.Works,
		"then: 02 is broken":       proof.Broken,
		"02 works, 02 is broken":   proof.Unclear,
		"Error: connection closed": proof.Unclear,
		"":                         proof.Unclear,
	} {
		if got := proof.Classify(*fault("02").Check, output); got != want {
			t.Errorf("Classify(%q) = %q, want %q", output, got, want)
		}
	}
}

// noHealthy takes away the time at which the bed was healthy.
func noHealthy(r *recording.Recording) { r.Manifest.Times.Healthy = time.Time{} }

// shortTrial turns good() into a trial: no warm-up, and a window of 3 minutes.
// The bed was healthy 5 s before the injection, far less than a full run needs.
func shortTrial(r *recording.Recording) {
	r.Manifest.Trial = true
	r.Manifest.Settings = recording.Settings{WindowSeconds: 180}
	r.Manifest.Times.Healthy = at(-5 * time.Second)
	r.Manifest.Times.WindowEnd = at(3 * time.Minute)
	r.Manifest.Checks[2] = ran("end", "02", proof.Broken, at(3*time.Minute))
	r.Manifest.Times.Snapshot, r.LastSample = at(271*time.Second), at(271*time.Second)
}

// skipInjection turns good() into a run in which nothing was injected.
func skipInjection(r *recording.Recording) {
	r.Manifest.InjectionSkipped = true
	r.Manifest.Times.InjectEnd = inject
	answered(r, 1, proof.Works)
	answered(r, 2, proof.Works)
}

func TestProblems(t *testing.T) {
	for name, test := range map[string]struct {
		run    func() recording.Recording
		change change
		want   []string
	}{
		"a good fault run": {good, func(*recording.Recording) {}, nil},
		"a good quiet run": {quiet, func(*recording.Recording) {}, nil},
		"format": {good, func(r *recording.Recording) { r.Manifest.Format = 2 },
			[]string{"the manifest has format 2, want 1"}},
		"a good trial": {good, shortTrial, []string{"trial run: never scored"}},
		"a skipped injection": {good, skipInjection, []string{"the injection was skipped",
			"no check after the injection says broken", `the end check of fault "02" says works, want broken`}},
		"a trial that skips the injection": {good,
			func(r *recording.Recording) { shortTrial(r); skipInjection(r) },
			[]string{"trial run: never scored", "the injection was skipped",
				"no check after the injection says broken", `the end check of fault "02" says works, want broken`}},
		"a commit that is not clean": {good, func(r *recording.Recording) { r.Manifest.CommitClean = false },
			[]string{`the code had changes that were not committed, on commit "c0ffee"`}},
		"a trial of code that was not committed": {good,
			func(r *recording.Recording) { shortTrial(r); r.Manifest.CommitClean = false },
			[]string{"trial run: never scored", `the code had changes that were not committed, on commit "c0ffee"`}},
		"a trial that skips the injection and stops early": {good,
			func(r *recording.Recording) {
				shortTrial(r)
				skipInjection(r)
				r.Manifest.StoppedEarly = "never broken"
				r.Manifest.Times.WindowEnd = time.Time{}
				r.Manifest.Checks = r.Manifest.Checks[:2]
			},
			[]string{"trial run: never scored", "the injection was skipped", "the run stopped early: never broken"}},
		"healthy was never set":                 {good, noHealthy, []string{"healthy is missing"}},
		"healthy was never set, in a quiet run": {quiet, noHealthy, []string{"healthy is missing"}},
		"healthy was never set, in a trial": {good,
			func(r *recording.Recording) { shortTrial(r); noHealthy(r) },
			[]string{"trial run: never scored", "healthy is missing"}},
		"another warm-up": {good, func(r *recording.Recording) { r.Manifest.Settings.WarmupSeconds = 599 },
			[]string{"the warm-up was set to 9m59s, want 10m0s"}},
		"a longer warm-up": {good, func(r *recording.Recording) { r.Manifest.Settings.WarmupSeconds = 601 },
			[]string{"the warm-up was set to 10m1s, want 10m0s"}},
		"another window": {good, func(r *recording.Recording) {
			r.Manifest.Settings.WindowSeconds = 4501
			r.Manifest.Times.WindowEnd = end(time.Second)
		}, []string{"the window was set to 1h15m1s, want 1h15m0s"}},

		"no fault file": {good, func(r *recording.Recording) { r.Faults, r.Manifest.Checks = nil, nil },
			[]string{"the recording has no fault file", "no check after the injection says broken"}},
		"a quiet run with no fault file": {quiet, func(r *recording.Recording) { r.Faults, r.Manifest.Checks = nil, nil },
			[]string{"the recording has no fault file"}},
		"the file of another fault": {good, func(r *recording.Recording) { r.Manifest.Fault.ID = "03" },
			[]string{`faults/ must hold the file of fault "03" and no other`}},
		"one file too many": {good, func(r *recording.Recording) { r.Faults = append(r.Faults, fault("03")) },
			[]string{`faults/ must hold the file of fault "02" and no other`,
				`fault "03" has no check at moment "before"`, `fault "03" has no check at moment "after"`,
				`fault "03" has no check at moment "end"`}},
		"another action": {good, func(r *recording.Recording) { r.Manifest.Fault.ActionSHA256 = "old" },
			[]string{"the manifest ran another action than faults/02.yaml has"}},
		"no action checksum": {good, func(r *recording.Recording) { r.Manifest.Fault.ActionSHA256 = "" },
			[]string{"the manifest ran another action than faults/02.yaml has"}},
		"the quiet file among the faults": {quiet, func(r *recording.Recording) {
			r.Faults = append(r.Faults, spec.Fault{ID: "quiet"})
		}, []string{"faults/quiet.yaml has no check"}},

		"stopped early, and nothing later is asked": {good, func(r *recording.Recording) {
			r.Manifest.StoppedEarly = "never broken"
			r.Manifest.Times.WindowEnd = time.Time{}
			r.Manifest.Checks = nil
		}, []string{"the run stopped early: never broken"}},

		"a file whose check did not run": {quiet, func(r *recording.Recording) { r.Faults = append(r.Faults, fault("04")) },
			[]string{`fault "04" has no check at moment "before"`, `fault "04" has no check at moment "after"`,
				`fault "04" has no check at moment "end"`}},
		"one check missing": {quiet, func(r *recording.Recording) { r.Manifest.Checks = slices.Delete(r.Manifest.Checks, 1, 2) },
			[]string{`fault "03" has no check at moment "before"`}},
		"a check of a fault without a file": {good, func(r *recording.Recording) {
			r.Manifest.Checks = append(r.Manifest.Checks, ran("end", "03", proof.Works, end(time.Second)))
		}, []string{`a check of fault "03" ran, of which faults/ has no check`}},
		"a moment that does not exist": {good, func(r *recording.Recording) {
			r.Manifest.Checks = append(r.Manifest.Checks, ran("later", "02", proof.Broken, at(time.Minute)))
		}, []string{`a check of fault "02" has the unknown moment "later"`}},
		"another check, at every moment": {good, func(r *recording.Recording) {
			for i := range r.Manifest.Checks {
				r.Manifest.Checks[i].CheckSHA256 = "old"
			}
		}, []string{`the before check of fault "02" did not run what its fault file has`,
			`the after check of fault "02" did not run what its fault file has`,
			`the end check of fault "02" did not run what its fault file has`}},
		"a stored answer that the output does not give": {good, func(r *recording.Recording) {
			r.Manifest.Checks[0].Output = "02 is broken"
		}, []string{`the before check of fault "02" is stored as "works", but its output says "broken"`,
			`the before check of fault "02" says broken, want works`}},

		"another stored answer, at every moment": {good, func(r *recording.Recording) {
			for i := range r.Manifest.Checks {
				r.Manifest.Checks[i].Answer = string(proof.Unclear)
			}
		}, []string{`the before check of fault "02" is stored as "unclear", but its output says "works"`,
			`the after check of fault "02" is stored as "unclear", but its output says "broken"`,
			`the end check of fault "02" is stored as "unclear", but its output says "broken"`}},

		"unclear before": {good, func(r *recording.Recording) { answered(r, 0, proof.Unclear) },
			[]string{`the before check of fault "02" says unclear, want works`}},
		"works after, then never broken": {good, func(r *recording.Recording) { answered(r, 1, proof.Works) },
			[]string{"no check after the injection says broken"}},
		"unclear at the end": {good, func(r *recording.Recording) { answered(r, 2, proof.Unclear) },
			[]string{`the end check of fault "02" says unclear, want broken`}},
		"quiet, broken before": {quiet, func(r *recording.Recording) { answered(r, 0, proof.Broken) },
			[]string{`the before check of fault "02" says broken, want works`}},
		"quiet, unclear after": {quiet, func(r *recording.Recording) { answered(r, 3, proof.Unclear) },
			[]string{`the after check of fault "03" says unclear, want works`}},
		"quiet, broken at the end": {quiet, func(r *recording.Recording) { answered(r, 5, proof.Broken) },
			[]string{`the end check of fault "03" says broken, want works`}},

		// The rules that both kinds of run have, on a quiet run too.
		"quiet, format": {quiet, func(r *recording.Recording) { r.Manifest.Format = 0 },
			[]string{"the manifest has format 0, want 1"}},
		"quiet, a trial": {quiet, func(r *recording.Recording) { r.Manifest.Trial = true },
			[]string{"trial run: never scored"}},
		"quiet, marked as skipped": {quiet, func(r *recording.Recording) { r.Manifest.InjectionSkipped = true },
			[]string{"the injection was skipped"}},
		"quiet, a commit that is not clean": {quiet, func(r *recording.Recording) { r.Manifest.CommitClean = false },
			[]string{`the code had changes that were not committed, on commit "c0ffee"`}},
		"quiet, a shorter warm-up": {quiet, func(r *recording.Recording) { r.Manifest.Settings.WarmupSeconds = 599 },
			[]string{"the warm-up was set to 9m59s, want 10m0s"}},
		"quiet, a shorter window": {quiet, func(r *recording.Recording) {
			r.Manifest.Settings.WindowSeconds = 4499
			r.Manifest.Times.WindowEnd = end(-time.Second)
		}, []string{"the window was set to 1h14m59s, want 1h15m0s"}},
		"quiet, stopped early": {quiet, func(r *recording.Recording) { r.Manifest.StoppedEarly = "never healthy" },
			[]string{"the run stopped early: never healthy"}},
		"quiet, a check of a fault without a file": {quiet, func(r *recording.Recording) {
			r.Manifest.Checks = append(r.Manifest.Checks, ran("end", "04", proof.Works, end(time.Second)))
		}, []string{`a check of fault "04" ran, of which faults/ has no check`}},
		"quiet, a moment that does not exist": {quiet, func(r *recording.Recording) {
			r.Manifest.Checks = append(r.Manifest.Checks, ran("later", "02", proof.Works, at(time.Minute)))
		}, []string{`a check of fault "02" has the unknown moment "later"`}},
		"quiet, another check and no checksum": {quiet, func(r *recording.Recording) {
			r.Manifest.Checks[3].CheckSHA256, r.Manifest.Checks[5].CheckSHA256 = "old", ""
		}, []string{`the after check of fault "03" did not run what its fault file has`,
			`the end check of fault "03" did not run what its fault file has`}},
		"quiet, no stored answer": {quiet, func(r *recording.Recording) { r.Manifest.Checks[3].Answer = "" },
			[]string{`the after check of fault "03" is stored as "", but its output says "works"`}},
	} {
		t.Run(name, func(t *testing.T) {
			r := test.run()
			test.change(&r)
			if test.want == nil {
				test.want = []string{}
			}
			expect(t, r, limits(), test.want)
		})
	}
}
