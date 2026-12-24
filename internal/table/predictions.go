package table

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Predictions is what predictions.csv has for the column "predicted", for each
// fault and rule set with a row.
type Predictions map[FaultAndSet]Prediction

// Prediction is one row of predictions.csv.
type Prediction struct {
	Says                string // what it says, or "not written"
	Written             bool   // there is a verdict
	HadSeen             bool   // the owner had seen an early result, so it does not count
	FirstLine, LastLine int    // of the row in the file, from 1
}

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
	reader := csv.NewReader(r)
	first, err := reader.Read()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read predictions: %w", err)
	}
	if !slices.Equal(first, predictionColumns) {
		return nil, fmt.Errorf("read predictions: the first line is not %q", predictionColumns)
	}
	read := Predictions{}
	for row := 1; ; row++ {
		line, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return read, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read predictions: %w", err)
		}
		fault, set, verdict, severity, minutes := line[0], line[2], line[3], line[4], line[5]
		why, counts := line[6], line[7]
		key := FaultAndSet{fault, set}
		written := verdict != "" || strings.TrimSpace(severity+minutes+why) != ""
		switch _, twice := read[key]; {
		case fault == "" || set == "":
			return nil, fmt.Errorf("read predictions: row %d lacks a fault or a rule_set", row)
		case counts != "yes" && counts != "no":
			return nil, fmt.Errorf("read predictions: fault %q, rule set %q: counts is %q, want yes or no", fault, set, counts)
		case strings.TrimSpace(verdict) == "" && written:
			return nil, fmt.Errorf("read predictions: fault %q, rule set %q: the verdict is empty or only spaces, "+
				"but the row is not: write a verdict, or nothing in verdict, severity, minutes_to_firing and why", fault, set)
		case twice:
			return nil, fmt.Errorf("read predictions: two rows for fault %q and rule set %q", fault, set)
		}
		p := Prediction{Says: says(verdict, severity, minutes), Written: verdict != "", HadSeen: counts == "no"}
		p.FirstLine, _ = reader.FieldPos(0)
		// The row ends where its last field starts: that one is yes or no.
		p.LastLine, _ = reader.FieldPos(len(line) - 1)
		read[key] = p
	}
}

// says is what one row predicts. Without a verdict there is no prediction.
// Spaces alone are nothing written, here as in ReadPredictions.
func says(verdict, severity, minutes string) string {
	if verdict == "" {
		return "not written"
	}
	text := verdict
	if strings.TrimSpace(severity) != "" {
		text += ", severity " + severity
	}
	if strings.TrimSpace(minutes) != "" {
		text += ", minutes " + minutes
	}
	return text
}
