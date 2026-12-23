package record

// What takes too long is cut off, and the run goes on or stops early.

import (
	"slices"
	"testing"
	"time"
)

// A check that hangs is cut off at its limit: unclear, and the run goes on.
func TestACheckThatHangsIsCutOff(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		f.check = func(string) (string, time.Duration) {
			if f.broken {
				return "it is broken", time.Hour
			}
			return "it works", time.Second
		}
		start := time.Now()
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, "was broken within 3m0s")
		if want := []string{"before:02:works", "after:02:unclear"}; !slices.Equal(moments(r.Manifest), want) {
			t.Errorf("checks %q, want %q", moments(r.Manifest), want)
		}
		if took := time.Since(start); took > 14*time.Minute {
			t.Errorf("took %v: the after check was not cut off at 3m", took)
		}
	})
}

// The check is repeated until check.within is over, so a later try gets only
// what is left of it: one that hangs after 2 minutes is cut off 1 minute later.
func TestEachCheckGetsOnlyTheTimeThatIsLeft(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		var injected time.Time
		f.check = func(string) (string, time.Duration) {
			if f.broken && injected.IsZero() {
				injected = time.Now()
			}
			if f.broken && time.Since(injected) > 2*time.Minute {
				return "it works", time.Hour
			}
			return "it works", time.Second
		}
		_, r := recorded(t, o, f)
		last := r.Manifest.Checks[len(r.Manifest.Checks)-1]
		if took := last.End.Sub(r.Manifest.Times.InjectEnd); last.Answer != "unclear" || took > 3*time.Minute+time.Second {
			t.Errorf("the last check said %s, %v after the injection, want unclear after 3m", last.Answer, took)
		}
	})
}

func TestAnInjectionThatHangsIsCutOff(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		f.injects = time.Hour
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, "the run stopped early: the injection ended with status -1")
		times := r.Manifest.Times
		if took := times.InjectEnd.Sub(times.InjectStart); took < time.Minute || took > time.Minute+time.Second {
			t.Errorf("the injection took %v, want inject.within, which is 1m", took)
		}
	})
}
