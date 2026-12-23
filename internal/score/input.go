// Package score gives the verdict of one rule set on one outage, from the run,
// the quiet runs and the fault file. It exists so that a verdict comes from code
// that reads no files and no clock, and so never from a person. If it were wrong,
// the table would say that a rule set named an outage, missed it or misled about
// it when it did not.
//
// The scorer is not written yet: the expected scores in specs/scores come first.
package score

import (
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Input is everything a verdict is made from.
type Input struct {
	Fault  spec.Fault // the fault file as it is now: its target may be newer than the recording
	Limits spec.Limits
	Run    Side
	Quiet  []Side // every quiet run there is. Score decides which fit
}

// Side is one run as the scorer sees it.
type Side struct {
	Recording recording.Recording
	Replay    result.Replay    // of the rule set being scored
	Agreement result.Agreement // from the replay of the set that ran live
}
