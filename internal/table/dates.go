package table

// Whether a prediction was written before the first recording of its outage.

import (
	"fmt"
	"strings"
	"time"
)

// The words of the design of milestone 3, "Predictions".
const (
	writtenBefore = "written before the first recording of this outage"
	writtenAfter  = "written after it"
)

// The time in the id of a recording, such as 02-20261223T203813Z-b7dc.
const idTime = "20060102T150405Z"

// predicted is the cell "predicted" of one row: what the prediction says, when
// it was written, and whether it counts.
func (t Table) predicted(key FaultAndSet) (string, error) {
	p, ok := t.Predictions[key]
	if !ok {
		return "", fmt.Errorf("the predictions have no row for fault %q and rule set %q: each in the table "+
			"needs one, with an empty verdict if nothing is written", key.Fault, key.Set)
	}
	text := p.Says
	if p.Written {
		when, err := t.when(key.Fault, p)
		if err != nil {
			return "", err
		}
		text += ", " + when
	}
	if p.HadSeen {
		text += " (had seen an early result)"
	}
	return text, nil
}

// when compares the time at which the row of a prediction came to main with the
// start of the first recording of its fault. A row is as new as its newest line.
// The same time is not before.
func (t Table) when(fault string, p Prediction) (string, error) {
	var newest time.Time
	for line := p.FirstLine; line <= p.LastLine; line++ {
		at, ok := t.Written[line]
		if !ok {
			return "", fmt.Errorf("nothing says when line %d of predictions.csv came to main", line)
		}
		if at.After(newest) {
			newest = at
		}
	}
	if newest.Before(t.First[fault]) {
		return writtenBefore, nil
	}
	return writtenAfter, nil
}

// checkFirst refuses a start in first.tsv that a recording of the table proves
// wrong. With a start that is too late, a prediction could count as written
// before it, and was not.
func (t Table) checkFirst() error {
	for _, s := range t.Scores {
		first, ok := t.First[s.Fault]
		if !ok {
			return fmt.Errorf("first.tsv has no line for fault %q, which is in the table", s.Fault)
		}
		_, rest, _ := strings.Cut(s.Recording, "-")
		stamp, _, _ := strings.Cut(rest, "-")
		started, err := time.Parse(idTime, stamp)
		if err != nil {
			return fmt.Errorf("recording %q of fault %q: its id does not hold the time it started: %w",
				s.Recording, s.Fault, err)
		}
		if started.Before(first) {
			return fmt.Errorf("recording %s started before %s, which first.tsv has as the start of the first "+
				"recording of fault %q", s.Recording, first.Format(time.RFC3339), s.Fault)
		}
	}
	return nil
}
