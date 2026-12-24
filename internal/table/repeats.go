package table

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/repeat"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// The columns that have one value for each recording of a row, also when they are
// the same: a reader has to see how often the outage was recorded and every time.
var eachListed = []string{"recordings", "minutes", "any critical"}

// row is one line of the table.
type row struct {
	scores []result.Score // oldest first. More than one only if they agree
	note   string
	// The cell "predicted", when there are predictions.
	predicted string
	// Of the fault and rule set of the row, on its test bed.
	scored       int
	thirdMissing bool
}

// group makes the rows. The scored recordings of one fault, rule set and test bed
// share a row if no two of them disagree. If two do, each has its own row: none
// is picked. A recording that is not scored always has its own. A row is where
// its oldest recording is in sorted.
func group(scores []result.Score, within time.Duration) ([]row, error) {
	ordered := sorted(scores)
	// The test bed of the newest recording of each fault. Others are marked.
	newestBed := map[string]string{}
	for _, s := range ordered {
		newestBed[s.Fault] = s.BedSHA256
	}
	var rows []row
	for _, s := range ordered {
		var same, onBed []result.Score // of the fault and set of s, and of those the scored ones on its bed
		for _, other := range ordered {
			if other.Fault != s.Fault || other.Set.Name != s.Set.Name {
				continue
			}
			same = append(same, other)
			if other.Scored && other.BedSHA256 == s.BedSHA256 {
				onBed = append(onBed, other)
			}
		}
		differ, thirdMissing, err := repeat.Compare(s.BedSHA256, same, within)
		if err != nil {
			return nil, err
		}
		r := row{scores: []result.Score{s}, scored: len(onBed), thirdMissing: thirdMissing}
		if s.Scored && len(differ) == 0 {
			if s.Recording != onBed[0].Recording {
				continue // it is in the row of the oldest one
			}
			r.scores = onBed
		}
		var notes []string
		if s.BedSHA256 != newestBed[s.Fault] {
			notes = append(notes, "another bed")
		}
		if s.Scored && len(differ) > 0 {
			notes = append(notes, "the recordings disagree: "+strings.Join(differ, ", "))
		}
		r.note = strings.Join(notes, "; ")
		rows = append(rows, r)
	}
	return rows, nil
}

// rows is what both forms of the table print: its columns, and its rows. A fault
// and rule set of a row without a prediction is an error, and not an empty cell.
func (t Table) rows(within time.Duration) ([]string, []row, error) {
	rows, err := group(t.Scores, within)
	if err != nil || t.Predictions == nil {
		return header, rows, err
	}
	for i, r := range rows {
		key := FaultAndSet{r.scores[0].Fault, r.scores[0].Set.Name}
		text, ok := t.Predictions[key]
		if !ok {
			return nil, nil, fmt.Errorf("the predictions have no row for fault %q and rule set %q: each in the table "+
				"needs one, with an empty verdict if nothing is written", key.Fault, key.Set)
		}
		rows[i].predicted = text
	}
	return append(slices.Clone(header), "predicted"), rows, nil
}

// merge makes the cells of a row from those of its recordings, which cellsOf
// gives under columns. A column of eachListed lists them all. Any other has one
// value if all are the same, and lists them all if not. "note" and "predicted"
// come from the row.
func merge(columns []string, r row, cellsOf func(result.Score) []string) []string {
	var of [][]string
	for _, s := range r.scores {
		of = append(of, cellsOf(s))
	}
	merged := make([]string, len(columns))
	for i, column := range columns {
		switch column {
		case "note":
			merged[i] = cmp.Or(r.note, "-")
			continue
		case "predicted":
			merged[i] = r.predicted
			continue
		}
		var values []string
		for _, cells := range of {
			values = append(values, cells[i])
		}
		if !slices.Contains(eachListed, column) && len(slices.Compact(slices.Clone(values))) == 1 {
			values = values[:1]
		}
		merged[i] = strings.Join(values, ", ")
	}
	return merged
}
