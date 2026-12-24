package table

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Predictions is what predictions.csv has for the column "predicted": the text of
// the cell, for each fault and rule set with a row.
type Predictions map[FaultAndSet]string

// FaultAndSet names a row of predictions.csv.
type FaultAndSet struct{ Fault, Set string }

// The first line of predictions.csv.
var predictionColumns = []string{"fault", "name", "rule_set", "verdict", "severity", "minutes_to_firing",
	"why", "counts"}

// ReadPredictions reads predictions.csv. A file that is not as its first line
// says is an error: a row that was passed over would read as a prediction that
// was never written. So is a row with something written and no verdict, because
// the verdict may have been forgotten. What the owner wrote is shown as it is.
func ReadPredictions(r io.Reader) (Predictions, error) {
	// The reader refuses a line with more or fewer fields than the first.
	lines, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read predictions: %w", err)
	}
	if len(lines) == 0 || !slices.Equal(lines[0], predictionColumns) {
		return nil, fmt.Errorf("read predictions: the first line is not %q", predictionColumns)
	}
	read := Predictions{}
	for i, line := range lines[1:] {
		fault, set, verdict, severity, minutes := line[0], line[2], line[3], line[4], line[5]
		why, counts := line[6], line[7]
		key := FaultAndSet{fault, set}
		written := verdict != "" || strings.TrimSpace(severity+minutes+why) != ""
		switch _, twice := read[key]; {
		case fault == "" || set == "":
			return nil, fmt.Errorf("read predictions: row %d lacks a fault or a rule_set", i+1)
		case counts != "yes" && counts != "no":
			return nil, fmt.Errorf("read predictions: fault %q, rule set %q: counts is %q, want yes or no", fault, set, counts)
		case strings.TrimSpace(verdict) == "" && written:
			return nil, fmt.Errorf("read predictions: fault %q, rule set %q: the verdict is empty or only spaces, "+
				"but the row is not: write a verdict, or nothing in verdict, severity, minutes_to_firing and why", fault, set)
		case twice:
			return nil, fmt.Errorf("read predictions: two rows for fault %q and rule set %q", fault, set)
		}
		read[key] = predicted(verdict, severity, minutes, counts == "yes")
	}
	return read, nil
}

// predicted is the cell of one row. Without a verdict there is no prediction.
// Spaces alone are nothing written, here as in ReadPredictions. A prediction that
// does not count is shown too, and marked.
func predicted(verdict, severity, minutes string, counts bool) string {
	text := "not written"
	if verdict != "" {
		text = verdict
		if strings.TrimSpace(severity) != "" {
			text += ", severity " + severity
		}
		if strings.TrimSpace(minutes) != "" {
			text += ", minutes " + minutes
		}
	}
	if !counts {
		text += " (had seen an early result)"
	}
	return text
}
