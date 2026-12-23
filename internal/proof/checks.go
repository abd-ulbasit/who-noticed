package proof

import (
	"slices"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

var moments = []string{"before", "after", "end"}

// faultFiles asks whether the recording holds the fault files that belong to
// its manifest, and returns those that have a check. A quiet run runs the check
// of every file it holds, so for it any number of files is right.
func (p *problems) faultFiles(r recording.Recording, quiet bool) []spec.Fault {
	ran := r.Manifest.Fault
	switch {
	case len(r.Faults) == 0:
		p.add("the recording has no fault file")
	case quiet: // every file is a check to run, and checks asks for each
	case len(r.Faults) != 1 || r.Faults[0].ID != ran.ID:
		p.add("faults/ must hold the file of fault %q and no other", ran.ID)
	case r.Faults[0].ActionSHA256() != ran.ActionSHA256:
		p.add("the manifest ran another action than faults/%s.yaml has", ran.ID)
	}
	var checked []spec.Fault
	for _, f := range r.Faults {
		if f.Check == nil {
			p.add("faults/%s.yaml has no check", f.ID)
			continue
		}
		checked = append(checked, f)
	}
	return checked
}

// checks asks whether every check ran at every moment, as its fault file in the
// recording has it, and ended no earlier than it started. It returns the runs
// by moment. In them, Answer is the one that the output gives: the stored one
// is only for people.
func (p *problems) checks(recorded []recording.CheckRun, faults []spec.Fault) map[string][]recording.CheckRun {
	for _, moment := range moments {
		for _, f := range faults {
			ran := func(c recording.CheckRun) bool { return c.Moment == moment && c.Fault == f.ID }
			if !slices.ContainsFunc(recorded, ran) {
				p.add("fault %q has no check at moment %q", f.ID, moment)
			}
		}
	}
	byMoment := map[string][]recording.CheckRun{}
	for _, c := range recorded {
		i := slices.IndexFunc(faults, func(f spec.Fault) bool { return f.ID == c.Fault })
		if i < 0 {
			p.add("a check of fault %q ran, of which faults/ has no check", c.Fault)
			continue
		}
		if !slices.Contains(moments, c.Moment) {
			p.add("a check of fault %q has the unknown moment %q", c.Fault, c.Moment)
		}
		// The other time rules look at one end of a check and trust the other.
		if took := c.End.Sub(c.Start); took < 0 {
			p.add("the %s check of fault %q ended %v before it started", c.Moment, c.Fault, -took)
		}
		if c.CheckSHA256 != faults[i].CheckSHA256() {
			p.add("the %s check of fault %q did not run what its fault file has", c.Moment, c.Fault)
		}
		answer := string(Classify(*faults[i].Check, c.Output))
		if c.Answer != answer {
			p.add("the %s check of fault %q is stored as %q, but its output says %q", c.Moment, c.Fault, c.Answer, answer)
		}
		c.Answer = answer
		byMoment[c.Moment] = append(byMoment[c.Moment], c)
	}
	return byMoment
}

// every asks each of these runs for the wanted answer.
func (p *problems) every(runs []recording.CheckRun, want Answer) {
	for _, c := range runs {
		if c.Answer != string(want) {
			p.add("the %s check of fault %q says %s, want %s", c.Moment, c.Fault, c.Answer, want)
		}
	}
}
