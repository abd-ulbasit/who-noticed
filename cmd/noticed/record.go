package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/abd-ulbasit/who-noticed/internal/prom"
	recorder "github.com/abd-ulbasit/who-noticed/internal/record"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// PROM_URL in bed/env.sh.
const prometheusURL = "http://127.0.0.1:30090"

// The exit status when there is a recording that may not be scored.
const exitRejected = 1

// record records one run on a bed that is up. It is run from the root of the
// repository.
func record(args []string, stdout, stderr io.Writer) int {
	o := recorder.Options{Log: stderr}
	flags := flag.NewFlagSet("noticed record", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.Fault, "fault", "", "fault `file` to run, such as specs/faults/02.yaml")
	flags.StringVar(&o.Out, "out", ".recordings", "`folder` for the recording")
	flags.BoolVar(&o.Trial, "trial", false, "no warm-up and a short window, to try the machinery. Never scored")
	flags.DurationVar(&o.Window, "window", 0, "window of a trial (3m if not given)")
	flags.BoolVar(&o.SkipInjection, "skip-injection", false, "inject nothing, to see that the run is rejected")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	summary, err := recordWith(flags.Args(), o)
	if err != nil {
		fmt.Fprintf(stderr, "noticed record: %v\n", err)
		return exitNotDone
	}
	return answer(summary, o.Out, stdout)
}

func recordWith(extra []string, o recorder.Options) (recorder.Summary, error) {
	switch {
	case len(extra) > 0:
		return recorder.Summary{}, fmt.Errorf("unknown argument %q", extra[0])
	case o.Fault == "":
		return recorder.Summary{}, fmt.Errorf("-fault is missing")
	}
	limits, err := spec.ReadLimits("specs/limits.yaml")
	if err != nil {
		return recorder.Summary{}, err
	}
	o.Limits = limits
	return recorder.Run(context.Background(), o, recorder.Local{}, prom.New(prometheusURL))
}

// answer prints where the recording is and why it may not be scored. The status
// is 0 if it may, or if it is a trial with nothing else against it.
func answer(summary recorder.Summary, out string, stdout io.Writer) int {
	fmt.Fprintf(stdout, "recorded %s\n", filepath.Join(out, summary.Archive))
	for _, problem := range summary.Problems {
		fmt.Fprintf(stdout, "may not be scored: %s\n", problem)
	}
	// Every trial has the one problem that it is a trial.
	if summary.Accepted || summary.Trial && len(summary.Problems) == 1 {
		return 0
	}
	return exitRejected
}
