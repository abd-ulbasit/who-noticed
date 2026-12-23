// Package proof says whether a recorded run may be scored: is it a full run of
// committed code, did its checks show that the fault took effect, and do its
// times fit together. It exists so that the recorder and the scorer refuse the
// same runs. If it were wrong, a run in which nothing broke, or whose times are
// off, would get a verdict like any other.
//
// The words and the numbers are those of specs/README.md. It reads no files.
// Overload, live against replay and the quiet runs are not judged here.
package proof

import (
	"fmt"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Answer is what a check says about the cluster.
type Answer string

// The three answers. "Broken" needs the error that the fault file names.
const (
	Works   Answer = "works"
	Broken  Answer = "broken"
	Unclear Answer = "unclear"
)

// Classify works out the answer from what a check printed. Output that fits
// neither pattern, or both, is unclear.
func Classify(c spec.Check, output string) Answer {
	works, broken := c.Works.MatchString(output), c.Broken.MatchString(output)
	switch {
	case works == broken:
		return Unclear
	case works:
		return Works
	}
	return Broken
}

// Problems says why a run may not be scored, always in the same order. An empty
// list means that it may be. The list is never nil, as it is written to JSON.
func Problems(r recording.Recording, l spec.Limits) []string {
	p := &problems{found: []string{}}
	m := r.Manifest
	quiet := spec.Fault{ID: m.Fault.ID}.Quiet()
	p.kindOfRun(m, l)
	faults := p.faultFiles(r, quiet)
	// A run that stopped early has no later times to ask about.
	if m.StoppedEarly != "" {
		p.add("the run stopped early: %s", m.StoppedEarly)
		return p.found
	}
	checks := p.checks(m.Checks, faults)
	p.beforeInjection(m, checks["before"], l)
	p.injection(m.Times, faults, quiet)
	p.afterInjection(m.Times, checks["after"], faults, quiet)
	p.endOfWindow(m, checks["end"], quiet, l)
	p.snapshot(r, checks["end"], l)
	return p.found
}

// problems collects why a run may not be scored.
type problems struct{ found []string }

func (p *problems) add(format string, args ...any) {
	p.found = append(p.found, fmt.Sprintf(format, args...))
}

// kindOfRun asks whether this is a full run of committed code, as the limits
// want it. A trial is short on purpose, so its settings are not asked about.
func (p *problems) kindOfRun(m recording.Manifest, l spec.Limits) {
	if m.Format != 1 {
		p.add("the manifest has format %d, want 1", m.Format)
	}
	if m.Trial {
		p.add("trial run: never scored")
	}
	if m.InjectionSkipped {
		p.add("the injection was skipped")
	}
	if !m.CommitClean {
		p.add("the code had changes that were not committed, on commit %q", m.Commit)
	}
	if m.Trial {
		return
	}
	if warmup := seconds(m.Settings.WarmupSeconds); warmup != l.Warmup {
		p.add("the warm-up was set to %v, want %v", warmup, l.Warmup)
	}
	if window := seconds(m.Settings.WindowSeconds); window != l.Window {
		p.add("the window was set to %v, want %v", window, l.Window)
	}
}
