// Package record does one run on a test bed that is up: it waits until the bed
// is healthy, injects the fault, shows that it took effect, waits, and saves
// what Prometheus recorded, with a manifest that says what happened and when. It
// exists so that an outage is recorded once and judged as often as needed. If it
// were wrong, a recording could hold times or answers that never were, and every
// verdict on it would be wrong.
//
// Each step of a run is one method, and Run lists them in order. Whether the run
// may be scored is not decided here: package proof does that.
package record

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The window of a trial that gives none.
const trialWindow = 3 * time.Minute

// Options is what "noticed record" was asked to do.
type Options struct {
	Fault         string        // path of the fault file to run
	Out           string        // folder for the recording
	Trial         bool          // no warm-up and a short window. Never scored
	Window        time.Duration // of a trial. 0 means 3 minutes
	SkipInjection bool          // inject nothing, to see that such a run is rejected
	Limits        spec.Limits
	Log           io.Writer // is told what the run is doing
}

type recorder struct {
	Options
	bed      Bed
	prom     Prometheus
	fault    spec.Fault   // the one asked for
	faults   []spec.Fault // those whose check runs
	dir      string       // of the unpacked recording
	checked  time.Time    // when the last check started, by this machine's clock
	manifest recording.Manifest
	summary  Summary
}

// Run records one run and says whether it may be scored. An error means that
// there is no archive.
func Run(ctx context.Context, o Options, bed Bed, prom Prometheus) (Summary, error) {
	r := &recorder{Options: o, bed: bed, prom: prom, manifest: recording.Manifest{
		Format: 1, Trial: o.Trial, InjectionSkipped: o.SkipInjection,
		// Empty lists, not nil: nil is written as null, which the reader refuses.
		Checks: []recording.CheckRun{}, PrometheusFailures: []recording.Failure{},
	}}
	for _, step := range []func(context.Context) error{
		r.refuse,   // what must not start, and a second run on a cluster
		r.prepare,  // a healthy bed, and a folder with the fault files
		r.describe, // versions, machine, rules and metadata
		r.warmUp,   // healthy for the whole warm-up
		r.askEtcd,  // a slow disk stops the run before anything is broken
		r.before,   // the checks say that all works
		r.inject,   // break it
		r.after,    // the checks show the harm
		r.end,      // the window, the checks once more, metadata
		r.save,     // snapshot, manifest, proof, archive
	} {
		if err := step(ctx); err != nil {
			return Summary{}, fmt.Errorf("record %s: %w", o.Fault, err)
		}
	}
	return r.summary, nil
}

func (r *recorder) refuse(ctx context.Context) error {
	fault, err := spec.ReadFault(r.Fault)
	switch {
	case err != nil:
		return err
	case r.Window != 0 && !r.Trial:
		return errors.New("a window is only for a trial")
	case r.Window < 0:
		return fmt.Errorf("the window is %v, want above 0", r.Window)
	case r.SkipInjection && fault.Quiet():
		return errors.New("there is nothing to skip: a quiet run injects nothing")
	}
	r.fault = fault
	// One run per cluster. mkdir fails if the folder is there.
	output, status, err := r.bed.Script(ctx, `docker exec "$MONITORING_NODE" mkdir /who-noticed-used`, true, time.Minute)
	if err == nil && status != 0 {
		err = fmt.Errorf("status %d: %s", status, output)
	}
	if err != nil {
		return fmt.Errorf("mark the cluster as used (one run per cluster): %w", err)
	}
	return nil
}

func (r *recorder) lengths() (warmup, window time.Duration) {
	switch {
	case !r.Trial:
		return r.Limits.Warmup, r.Limits.Window
	case r.Window == 0:
		return 0, trialWindow
	}
	return 0, r.Window
}

func (r *recorder) say(format string, args ...any) {
	fmt.Fprintf(r.Log, time.Now().UTC().Format("15:04:05")+" "+format+"\n", args...)
}
