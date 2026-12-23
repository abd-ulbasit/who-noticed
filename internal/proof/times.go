package proof

import (
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

func byStart(a, b recording.CheckRun) int { return a.Start.Compare(b.Start) }

func byEnd(a, b recording.CheckRun) int { return a.End.Compare(b.End) }

// beforeInjection asks whether the bed had its warm-up, and worked right up to
// the injection.
func (p *problems) beforeInjection(m recording.Manifest, before []recording.CheckRun, l spec.Limits) {
	start := m.Times.InjectStart
	if got, want := start.Sub(m.Times.Healthy), seconds(m.Settings.WarmupSeconds); got < want {
		p.add("inject_start is %v after healthy, want at least %v", got, want)
	}
	p.every(before, Works)
	if len(before) == 0 {
		return // already reported as missing
	}
	switch gap := start.Sub(slices.MaxFunc(before, byEnd).End); {
	case gap < 0:
		p.add("a check before the injection ended %v after inject_start", -gap)
	case gap > l.ClockWithin:
		p.add("the last check before the injection ended %v before inject_start, more than %v", gap, l.ClockWithin)
	}
}

// injection asks how long the injection took. In a quiet run nothing runs, so
// its start and end are one mark.
func (p *problems) injection(t recording.Times, faults []spec.Fault, quiet bool) {
	took := t.InjectEnd.Sub(t.InjectStart)
	if quiet {
		if took != 0 {
			p.add("inject_start and inject_end of a quiet run are %v apart, want the same mark", took.Abs())
		}
		return
	}
	if took < 0 {
		p.add("inject_end is %v before inject_start", -took)
	}
	for _, f := range faults {
		if took > f.Inject.Within {
			p.add("the injection took %v, more than the %v of fault %q", took, f.Inject.Within, f.ID)
		}
	}
}

// afterInjection asks whether the fault showed in time. Answers before the
// first "broken" may be anything. In a quiet run every answer must be "works".
func (p *problems) afterInjection(t recording.Times, after []recording.CheckRun, faults []spec.Fault, quiet bool) {
	tooSoon := func(c recording.CheckRun) bool { return c.Start.Before(t.InjectEnd) }
	if slices.ContainsFunc(after, tooSoon) {
		p.add("a check after the injection started before inject_end")
	}
	if quiet {
		p.every(after, Works)
		return
	}
	var broken []recording.CheckRun
	for _, c := range after {
		if c.Answer == string(Broken) {
			broken = append(broken, c)
		}
	}
	if len(broken) == 0 {
		p.add("no check after the injection says broken")
		return
	}
	took := slices.MinFunc(broken, byEnd).End.Sub(t.InjectEnd)
	for _, f := range faults {
		if took > f.Check.Within {
			p.add("the first broken answer came %v after inject_end, more than the %v of fault %q", took, f.Check.Within, f.ID)
		}
	}
}

// endOfWindow asks whether the window is as long as set, and whether the check
// right after it still showed the harm, or in a quiet run still worked.
func (p *problems) endOfWindow(m recording.Manifest, end []recording.CheckRun, quiet bool, l spec.Limits) {
	windowEnd, window := m.Times.WindowEnd, seconds(m.Settings.WindowSeconds)
	if !windowEnd.Equal(m.Times.InjectStart.Add(window)) {
		p.add("window_end is not %v after inject_start", window)
	}
	tooSoon := func(c recording.CheckRun) bool { return c.Start.Before(windowEnd) }
	if slices.ContainsFunc(end, tooSoon) {
		p.add("a check at the end started before window_end")
	}
	if len(end) > 0 {
		if late := slices.MinFunc(end, byStart).Start.Sub(windowEnd); late > l.ClockWithin {
			p.add("the first check at the end started %v after window_end, more than %v", late, l.ClockWithin)
		}
	}
	want := Broken
	if quiet {
		want = Works
	}
	p.every(end, want)
}

// snapshot asks whether the snapshot was made when it was due, and whether the
// recorded data reaches it. This ties the times in the manifest to the data.
func (p *problems) snapshot(r recording.Recording, end []recording.CheckRun, l spec.Limits) {
	t := r.Manifest.Times
	// Due after the recording past the window, or after the last check if later.
	due := t.WindowEnd.Add(l.AfterWindow)
	for _, c := range end {
		if c.End.After(due) {
			due = c.End
		}
	}
	switch late := t.Snapshot.Sub(due); {
	case late < 0:
		p.add("the snapshot was made %v before it was due", -late)
	case late > l.ClockWithin:
		p.add("the snapshot was made %v after it was due, more than %v", late, l.ClockWithin)
	}
	if gap := r.LastSample.Sub(t.Snapshot); gap.Abs() > l.ClockWithin {
		p.add("the last sample is %v from the snapshot, more than %v", gap, l.ClockWithin)
	}
}
