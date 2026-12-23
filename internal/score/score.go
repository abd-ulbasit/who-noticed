// Package score gives the verdict of one rule set on one outage, from the run,
// the quiet runs and the fault file. It exists so that a verdict comes from code
// and never from a person: Score reads no files and no clock, and Load reads the
// files for it. If it were wrong, the table would say that a rule set named an
// outage, missed it or misled about it when it did not.
//
// The words used here are those of specs/README.md.
package score

import (
	"fmt"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Score gives the verdict, or says why the run is not scored. It does not depend
// on the order of the quiet runs, rules or alerts.
func Score(in Input) result.Score {
	manifest := in.Run.Recording.Manifest
	used, refused := fitQuiet(in)
	s := result.Score{
		Format: 1, Recording: manifest.ID, Fault: manifest.Fault.ID, Set: in.Run.Replay.Set,
		BedSHA256: manifest.BedSHA256,
		Compared:  in.Run.Agreement.Compared, PendingDifferences: in.Run.Agreement.PendingDifferences,
		QuietUsed: []string{}, QuietRefused: refused, Problems: problems(in, len(used)),
		New: []result.NewAlert{}, LeftOut: []result.LeftOut{}, CannotBeJudged: []result.Unjudged{}, Notes: []string{},
	}
	for _, q := range used {
		s.QuietUsed = append(s.QuietUsed, q.Recording.Manifest.ID)
	}
	// A run with a problem gets no verdict, and no alert of it is listed.
	if len(s.Problems) > 0 {
		return s
	}
	s.Scored = true
	// A scored run holds one fault file, the one that ran: proof made sure.
	s.TargetChanged = in.Run.Recording.Faults[0].TargetSHA256() != in.Fault.TargetSHA256()
	alerts := firedInWindow(in.Run, in.Limits)
	j := judge(in, alerts, used, firing)
	s.Verdict, s.EarnedBy, s.UnjudgedMatch = j.verdict, j.earnedBy, j.unjudgedMatch
	s.New, s.LeftOut = j.newAlerts, j.leftOut
	// The same decision again, as if pending in a quiet run counted like firing.
	s.VerdictIfPendingCounted = judge(in, alerts, used, pending, firing).verdict
	s.AnyCriticalSeconds = firstCritical(s.New)
	s.CannotBeJudged, s.Notes = cannotBeJudged(in.Run.Replay)
	return s
}

// problems says why a run is not scored: every reason, in a fixed order.
func problems(in Input, quietUsed int) []result.Reason {
	found := runProblems(in.Run, in.Limits)
	// Target and consequences may differ: a change there only needs a new score.
	if in.Run.Recording.Manifest.Fault.ActionSHA256 != in.Fault.ActionSHA256() {
		found = append(found, result.Reason{Kind: "action",
			Text: fmt.Sprintf("the run did not run the injection and check that fault %q has now", in.Fault.ID)})
	}
	if quietUsed < in.Limits.QuietRuns {
		found = append(found, result.Reason{Kind: "quiet_count",
			Text: fmt.Sprintf("%d quiet runs fit, want at least %d", quietUsed, in.Limits.QuietRuns)})
	}
	return found
}

// runProblems is what both a fault run and a quiet run must pass. The list is
// never nil, as it is written to JSON.
func runProblems(side Side, l spec.Limits) []result.Reason {
	found := []result.Reason{}
	for _, text := range proof.Problems(side.Recording, l) {
		found = append(found, result.Reason{Kind: "proof", Text: text})
	}
	for _, text := range agree.Overloaded(side.Replay.Load, l) {
		found = append(found, result.Reason{Kind: "overload", Text: text})
	}
	if !side.Agreement.Same {
		found = append(found, result.Reason{Kind: "agreement",
			Text: fmt.Sprintf("live and replay differ, %d differences", len(side.Agreement.Differences))})
	}
	return found
}
