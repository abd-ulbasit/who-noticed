package record

// The injection, the checks and the window.

import (
	"context"
	"fmt"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

const (
	// The time from the end of one "after" check to the start of the next.
	betweenChecks = 5 * time.Second
	// The least time from the start of one check to the start of the next. A
	// check may name what it makes after the second it starts in, as fault 2's
	// does: two in one second would then make the same Pod.
	apart = time.Second
)

// check runs one check once and keeps what it printed.
func (r *recorder) check(ctx context.Context, moment string, f spec.Fault, limit time.Duration) (proof.Answer, error) {
	if err := pause(ctx, time.Until(r.checked.Add(apart))); err != nil {
		return "", err
	}
	start, err := r.now(ctx)
	if err != nil {
		return "", err
	}
	r.checked = time.Now()
	// The exit status says nothing: the answer comes from the output alone.
	output, _, err := r.bed.Script(ctx, f.Check.Run, false, limit)
	if err != nil {
		return "", fmt.Errorf("run the %s check of fault %s: %w", moment, f.ID, err)
	}
	end, err := r.now(ctx)
	if err != nil {
		return "", err
	}
	answer := proof.Classify(*f.Check, output)
	r.manifest.Checks = append(r.manifest.Checks, recording.CheckRun{
		Moment: moment, Fault: f.ID, CheckSHA256: f.CheckSHA256(),
		Start: start, End: end, Answer: string(answer), Output: output,
	})
	r.say("%s check of fault %s: %s", moment, f.ID, answer)
	return answer, nil
}

// checkAll runs every check once.
func (r *recorder) checkAll(ctx context.Context, moment string) error {
	for _, f := range r.faults {
		if _, err := r.check(ctx, moment, f, f.Check.Within); err != nil {
			return err
		}
	}
	return nil
}

// before runs every check once. A run that has stopped early asks nothing.
func (r *recorder) before(ctx context.Context) error {
	if r.manifest.StoppedEarly != "" {
		return nil
	}
	return r.checkAll(ctx, "before")
}

// inject breaks the cluster. In a quiet run, when skipped, and in a run that has
// stopped early, nothing runs and inject_start and inject_end are one mark.
func (r *recorder) inject(ctx context.Context) error {
	start, err := r.now(ctx)
	if err != nil {
		return err
	}
	r.manifest.Times.InjectStart, r.manifest.Times.InjectEnd = start, start
	if r.fault.Quiet() || r.SkipInjection || r.manifest.StoppedEarly != "" {
		return nil
	}
	r.say("injecting")
	inject := r.faults[0].Inject
	output, status, err := r.bed.Script(ctx, inject.Run, true, inject.Within)
	if err != nil {
		return fmt.Errorf("run the injection: %w", err)
	}
	if status != 0 {
		r.manifest.StoppedEarly = fmt.Sprintf("the injection ended with status %d: %s", status, output)
	}
	r.manifest.Times.InjectEnd, err = r.now(ctx)
	return err
}

func (r *recorder) after(ctx context.Context) error {
	switch {
	case r.manifest.StoppedEarly != "":
		return nil
	case r.fault.Quiet():
		return r.checkAll(ctx, "after")
	}
	return r.untilBroken(ctx, r.faults[0])
}

// untilBroken repeats the check until it says broken. Each try is cut off when
// the time of the fault file is up, and then the run stops early.
func (r *recorder) untilBroken(ctx context.Context, f spec.Fault) error {
	deadline := r.manifest.Times.InjectEnd.Add(f.Check.Within)
	for {
		now, err := r.now(ctx)
		if err != nil {
			return err
		}
		if !now.Before(deadline) {
			r.manifest.StoppedEarly = fmt.Sprintf("the fault did not take effect: no answer to %q was broken within %v of the injection",
				f.Check.Asks, f.Check.Within)
			r.say("%s", r.manifest.StoppedEarly)
			return nil
		}
		answer, err := r.check(ctx, "after", f, deadline.Sub(now))
		if err != nil || answer == proof.Broken {
			return err
		}
		if err := pause(ctx, betweenChecks); err != nil {
			return err
		}
	}
}

// end waits for the window to end, runs the checks once more, saves the metadata
// and records on for a little, so that an alert at the very end can be compared.
// A run that stopped early has no window: only the metadata is saved.
func (r *recorder) end(ctx context.Context) error {
	if r.manifest.StoppedEarly != "" {
		return r.keepMetadata(ctx, "metadata-end.json")
	}
	_, window := r.lengths()
	windowEnd := r.manifest.Times.InjectStart.Add(window)
	r.manifest.Times.WindowEnd = windowEnd
	r.say("waiting for the window to end")
	if err := r.waitUntil(ctx, windowEnd, window); err != nil {
		return err
	}
	if err := r.checkAll(ctx, "end"); err != nil {
		return err
	}
	if err := r.keepMetadata(ctx, "metadata-end.json"); err != nil {
		return err
	}
	return r.waitUntil(ctx, windowEnd.Add(r.Limits.AfterWindow), r.Limits.AfterWindow)
}
