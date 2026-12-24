package blindspot

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Read reads BlindSpot's files below dir, those that list names for a fault, and
// gives one Case for each fault, in the order of their ids. A file is read only
// if its sha256 is the one in the list. The format is theirs, so a field that is
// not used is passed over, and one that is used must be as expected. No error
// holds a value from their files: it could show a result.
func Read(dir, list string) ([]Case, error) {
	rows, err := readList(list)
	if err != nil {
		return nil, err
	}
	cases, theirID := map[string]Case{}, map[string]string{}
	// The fault files go first: their ids are what the result files are of.
	for _, r := range rows {
		if r.set != "-" {
			continue
		}
		c := Case{Fault: r.fault, Trials: map[string][]Trial{}}
		text, err := checked(dir, r, list)
		if err == nil {
			theirID[r.fault], c.Relevant, err = parseFault(text)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.path, err)
		}
		cases[r.fault] = c
	}
	for _, r := range rows {
		if r.set == "-" {
			continue
		}
		c, ok := cases[r.fault]
		if !ok {
			return nil, fmt.Errorf("%s: %s has no fault file for fault %s", r.path, list, r.fault)
		}
		var trial Trial
		text, err := checked(dir, r, list)
		if err == nil {
			trial, err = parseResult(text, theirID[r.fault])
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.path, err)
		}
		c.Trials[r.set] = append(c.Trials[r.set], trial)
	}
	var sorted []Case
	for _, fault := range slices.Sorted(maps.Keys(cases)) {
		if len(cases[fault].Trials) == 0 {
			return nil, fmt.Errorf("%s has no result file for fault %s", list, fault)
		}
		sorted = append(sorted, cases[fault])
	}
	if sorted == nil {
		return nil, fmt.Errorf("%s names no fault", list)
	}
	return sorted, nil
}

// row is one line of the list: a file of a fault.
type row struct{ fault, set, path, sha256 string }

// readList reads specs/blindspot.tsv. The line of the rule file, which has no
// fault, is left out: replay reads that file, and this program does not.
func readList(path string) ([]row, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the list of their files: %w", err)
	}
	var rows []row
	for line := range strings.Lines(string(text)) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "#") || line == "fault\tset\tpath\tsha256" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return nil, fmt.Errorf("%s: not four columns: %q", path, line)
		}
		if f[0] != "-" {
			rows = append(rows, row{f[0], f[1], f[2], f[3]})
		}
	}
	return rows, nil
}

// checked gives the text of a file of theirs, if it is the one of the list.
func checked(dir string, r row, list string) ([]byte, error) {
	text, err := os.ReadFile(filepath.Join(dir, r.path))
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(text)) != r.sha256 {
		return nil, fmt.Errorf("its sha256 is not the one in %s", list)
	}
	return text, nil
}

// Relevant is BlindSpot's list of the alerts that count for a fault.
type Relevant []clause

// clause is one entry of the list. All of its patterns must fit.
type clause struct {
	name   *regexp.Regexp // of alertname
	labels map[string]*regexp.Regexp
}

// has says whether an alert with these labels is relevant.
func (r Relevant) has(labels map[string]string) bool {
	name := labels["alertname"]
	return name != "Watchdog" && name != "InfoInhibitor" &&
		slices.ContainsFunc(r, func(c clause) bool { return c.fits(labels) })
}

func (c clause) fits(labels map[string]string) bool {
	all := c.name.MatchString(labels["alertname"])
	for label, pattern := range c.labels {
		all = all && pattern.MatchString(labels[label]) // a missing one is ""
	}
	return all
}

// parseFault reads their fault file: its id, and the list "relevant" as their
// program reads it.
func parseFault(text []byte) (string, Relevant, error) {
	var file struct {
		ID       string `yaml:"id"`
		Relevant []struct {
			Alertname *string           `yaml:"alertname"`
			Labels    map[string]string `yaml:"labels"`
			Other     map[string]any    `yaml:",inline"`
		} `yaml:"relevant"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		return "", nil, errors.New("it is not the YAML of a fault file") // the library quotes values
	}
	if file.ID == "" || len(file.Relevant) == 0 {
		return "", nil, errors.New("id or relevant is missing")
	}
	var relevant Relevant
	for _, entry := range file.Relevant {
		// A misspelled "labels" would make the entry take far more alerts.
		if len(entry.Other) > 0 {
			return "", nil, errors.New("an entry of relevant has another key than alertname and labels")
		}
		c := clause{labels: map[string]*regexp.Regexp{}}
		name := ".*" // an entry without a name takes any
		if entry.Alertname != nil {
			name = *entry.Alertname
		}
		var err error
		if c.name, err = whole(name); err != nil {
			return "", nil, err
		}
		for label, pattern := range entry.Labels {
			if c.labels[label], err = whole(pattern); err != nil {
				return "", nil, err
			}
		}
		relevant = append(relevant, c)
	}
	return file.ID, relevant, nil
}

// whole makes a pattern that must fit all of a value. The library quotes the
// pattern in its errors, so they are not passed on.
func whole(pattern string) (*regexp.Regexp, error) {
	// Compiled alone first: "a)|(b" is no pattern, but would be one in brackets.
	_, alone := regexp.Compile(pattern)
	all, inBrackets := regexp.Compile("^(?:" + pattern + ")$")
	if alone != nil || inBrackets != nil {
		return nil, errors.New("a pattern of relevant cannot be read")
	}
	return all, nil
}

// The words that their program writes. Another one is a form that we do not know.
var (
	// Only the trials with the status "valid" count.
	validStatus = map[string]bool{"valid": true, "invalid: setup": false, "invalid: harm": false,
		"invalid: receiver": false, "invalid: baseline": false, "invalid: inject": false, "invalid: no harm": false}
	firedOutcome = map[string]bool{"caught": true, "fired, not delivered": true, "pending only": false, "missed": false}
)

// No trial of theirs lasts this long, and far more would not fit in a Duration.
const oneDay = 24 * time.Hour

// parseResult reads one of their result files, which must be of the fault id.
func parseResult(text []byte, id string) (Trial, error) {
	var file struct {
		Fault   string   `json:"fault"`
		Status  string   `json:"status"`
		Outcome string   `json:"outcome"`
		Alert   string   `json:"first_relevant_alert"`
		Harm    *float64 `json:"harm_after_t0_s"`
		After   *float64 `json:"seconds_after_harm"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) {
			return Trial{}, fmt.Errorf("field %s has another type", wrong.Field)
		}
		return Trial{}, errors.New("it is not JSON")
	}
	if file.Fault != id {
		return Trial{}, errors.New("its fault is not the one of the line")
	}
	valid, known := validStatus[file.Status]
	switch {
	case !known:
		return Trial{}, errors.New("unknown status")
	case !valid:
		return Trial{}, nil
	}
	fired, known := firedOutcome[file.Outcome]
	if !known {
		return Trial{}, errors.New("unknown outcome")
	}
	if !fired {
		return Trial{Valid: true}, nil
	}
	if file.Alert == "" {
		return Trial{}, errors.New("fired, but first_relevant_alert is missing")
	}
	// Their time from the injection is that of the harm, and then that after it.
	harm, err := seconds("harm_after_t0_s", file.Harm)
	if err != nil {
		return Trial{}, err
	}
	after, err := seconds("seconds_after_harm", file.After)
	if err != nil {
		return Trial{}, err
	}
	return Trial{Valid: true, Fired: true, Alert: file.Alert, After: harm + after}, nil
}

func seconds(field string, value *float64) (time.Duration, error) {
	if value == nil || math.Abs(*value) > oneDay.Seconds() {
		return 0, fmt.Errorf("%s is missing or out of range", field)
	}
	return duration(*value), nil
}
