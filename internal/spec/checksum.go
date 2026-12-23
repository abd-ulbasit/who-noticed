package spec

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// CheckSHA256 covers what a quiet run must share with the fault: the same
// check, run the same way. It is empty for the quiet run itself.
func (f Fault) CheckSHA256() string {
	if f.Check == nil {
		return ""
	}
	return sum(f.Check.Run, f.Check.Works.String(), f.Check.Broken.String(), f.Check.Within.String())
}

// TargetSHA256 covers the selectors of the target and the consequences, in file
// order, so that a change made after a recording shows.
func (f Fault) TargetSHA256() string {
	var parts []string
	for _, s := range f.Target {
		parts = append(parts, s.Text)
	}
	parts = append(parts, "") // no selector is empty, so this ends the target
	for _, c := range f.Consequences {
		for _, s := range c.Match {
			parts = append(parts, s.Text)
		}
	}
	return sum(parts...)
}

// ActionSHA256 covers what was done to the cluster and how it was checked. A
// change here needs a new recording. Target and consequences are left out: a
// change there only needs a new score. It is empty for the quiet run.
func (f Fault) ActionSHA256() string {
	if f.Inject == nil {
		return ""
	}
	return sum(f.CheckSHA256(), f.Inject.Run, f.Inject.Within.String())
}

func sum(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		// The length goes first, so that text cannot move from one part to the next.
		fmt.Fprintf(hash, "%d:%s", len(part), part)
	}
	return hex.EncodeToString(hash.Sum(nil))
}
