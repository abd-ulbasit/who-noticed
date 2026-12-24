package table

// The small files that say when and where: see Table.

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// A time in UTC that says so. time.Parse takes no other zone for this "Z".
const utcTime = "2006-01-02T15:04:05Z"

// A run by its workflow and the number that GitHub shows, such as "bed 8". It is
// not a link, because the log of an early run may show a result that somebody
// wants to predict first.
var runName = regexp.MustCompile(`^(bed|record) [1-9][0-9]*$`)

// ReadFirst reads recordings/first.tsv: for each fault, when its first
// recording started.
func ReadFirst(r io.Reader) (map[string]time.Time, error) {
	lines, err := readTSV(r, "fault", "start", "run")
	if err != nil {
		return nil, fmt.Errorf("read first recordings: %w", err)
	}
	first := map[string]time.Time{}
	for i, line := range lines {
		fault, start, run := line[0], line[1], line[2]
		if fault == "" {
			return nil, fmt.Errorf("read first recordings: row %d lacks a fault", i+1)
		}
		if !runName.MatchString(run) {
			return nil, fmt.Errorf("read first recordings: row %d: the run is %q, want a workflow and its number, "+
				"such as \"bed 8\"", i+1, run)
		}
		if _, twice := first[fault]; twice {
			return nil, fmt.Errorf("read first recordings: fault %q stands twice", fault)
		}
		at, err := time.Parse(utcTime, start)
		if err != nil {
			return nil, fmt.Errorf("read first recordings: fault %q: the start is not a time like %s: %w",
				fault, utcTime, err)
		}
		first[fault] = at
	}
	return first, nil
}

// ReadWritten reads what recordings/table.sh asks git: when each line of
// predictions.csv came to main, in seconds since 1970, which have no time zone.
func ReadWritten(r io.Reader) (map[int]time.Time, error) {
	lines, err := readTSV(r, "line", "seconds")
	if err != nil {
		return nil, fmt.Errorf("read the times of the predictions: %w", err)
	}
	written := map[int]time.Time{}
	for _, line := range lines {
		number, err := strconv.Atoi(line[0])
		if err != nil {
			return nil, fmt.Errorf("read the times of the predictions: line number: %w", err)
		}
		seconds, err := strconv.ParseInt(line[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read the times of the predictions: line %d: %w", number, err)
		}
		if _, twice := written[number]; twice {
			return nil, fmt.Errorf("read the times of the predictions: line %d stands twice", number)
		}
		written[number] = time.Unix(seconds, 0).UTC()
	}
	return written, nil
}

// ReadBeds reads recordings/milestones.tsv: the milestone of each test bed.
func ReadBeds(r io.Reader) (map[string]string, error) {
	lines, err := readTSV(r, "milestone", "bed_sha256")
	if err != nil {
		return nil, fmt.Errorf("read the test beds: %w", err)
	}
	beds := map[string]string{}
	for i, line := range lines {
		milestone, bed := line[0], line[1]
		if milestone == "" || bed == "" {
			return nil, fmt.Errorf("read the test beds: row %d lacks a milestone or a bed", i+1)
		}
		if _, twice := beds[bed]; twice {
			return nil, fmt.Errorf("read the test beds: bed %s stands twice", bed)
		}
		beds[bed] = milestone
	}
	return beds, nil
}

// readTSV gives the lines of a tab-separated file below its first one, which has
// to name these columns. Every line has as many fields.
func readTSV(r io.Reader, columns ...string) ([][]string, error) {
	reader := csv.NewReader(r)
	reader.Comma = '\t'
	lines, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 || !slices.Equal(lines[0], columns) {
		return nil, fmt.Errorf("the first line is not %q", columns)
	}
	return lines[1:], nil
}
