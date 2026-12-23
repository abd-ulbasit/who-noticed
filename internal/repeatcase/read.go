// Package repeatcase reads the cases in specs/repeats: a few recordings of one
// fault, written by hand, and what comparing them must say. It exists so that
// this answer is written down, from specs/README.md, before there is a program
// that compares. It is part of the judge, and only tests may import it. If it
// were wrong, a case could be read as asking less than it says, and two
// recordings that disagree could pass for the same.
package repeatcase

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Case is some recordings and the answer about them.
type Case struct {
	Name         string      // the file name, without .yaml
	Recordings   []Recording // oldest first
	Differ       []string    // the reasons, in the order of the table in specs/README.md
	ThirdMissing bool
}

// Recording is the score of one recording, and the test bed it was made on.
type Recording struct {
	Bed   string
	Score result.Score // only what is compared, and names that must not be
}

// The reasons why two recordings disagree, in the order of specs/README.md.
var reasons = []string{"verdict", "alert", "severity", "alert_time", "critical", "critical_time"}

// caseFile is a file as it is written.
type caseFile struct {
	Format     int    `yaml:"format"`
	Asks       string `yaml:"asks"` // the question, for people
	Recordings []row  `yaml:"recordings"`
	Want       struct {
		Differ       []string `yaml:"differ"`
		ThirdMissing *bool    `yaml:"third_missing"`
	} `yaml:"want"`
}

// ReadAll reads every file in dir. Nothing is skipped.
func ReadAll(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the cases of repeated recordings: %w", err)
	}
	if len(entries) == 0 {
		// A test that runs all cases would pass without asking anything.
		return nil, fmt.Errorf("reading the cases of repeated recordings: there is no case in %s", dir)
	}
	var cases []Case
	for _, entry := range entries {
		c, err := readCase(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("reading case %s of repeated recordings: %w", entry.Name(), err)
		}
		cases = append(cases, c)
	}
	return cases, nil
}

func readCase(path string) (Case, error) {
	var file caseFile
	if err := spec.ReadStrict(path, &file, "format"); err != nil {
		return Case{}, err
	}
	switch {
	case file.Format != 1:
		return Case{}, fmt.Errorf("format is %d, want 1", file.Format)
	case file.Asks == "":
		return Case{}, errors.New("asks must be there")
	case len(file.Recordings) < 2:
		return Case{}, errors.New("there must be at least two recordings")
	case file.Want.Differ == nil:
		return Case{}, errors.New("want.differ must be there. Write [] for none")
	case file.Want.ThirdMissing == nil:
		return Case{}, errors.New("want.third_missing must be there")
	}
	if err := checkReasons(file.Want.Differ); err != nil {
		return Case{}, err
	}
	c := Case{
		Name:         strings.TrimSuffix(filepath.Base(path), ".yaml"),
		Differ:       file.Want.Differ,
		ThirdMissing: *file.Want.ThirdMissing,
	}
	for i, r := range file.Recordings {
		score, err := r.score(i)
		if err != nil {
			return Case{}, fmt.Errorf("recordings[%d]: %w", i, err)
		}
		c.Recordings = append(c.Recordings, Recording{Bed: r.Bed, Score: score})
	}
	return c, nil
}

// checkReasons wants each reason at most once and in the order of the table, so
// that the answer of a program can be compared as it is.
func checkReasons(differ []string) error {
	left := reasons
	for _, name := range differ {
		i := slices.Index(left, name)
		if i < 0 {
			return fmt.Errorf("want.differ: %q is unknown, written twice or out of order", name)
		}
		left = left[i+1:]
	}
	return nil
}

// row is one recording as a case writes it. Every field has to be there, with
// "none" where there is nothing.
type row struct {
	Bed              string `yaml:"bed"`
	Verdict          string `yaml:"verdict"`   // as in a score, or "none": not scored
	EarnedBy         string `yaml:"earned_by"` // the alertname
	Severity         string `yaml:"severity"`  // of EarnedBy
	After            string `yaml:"after"`     // of EarnedBy, from the injection
	AnyCriticalAfter string `yaml:"any_critical_after"`
}

// restsOnNew says whether this verdict comes from a new alert. Only then can
// there be a new critical one.
func (r row) restsOnNew() bool {
	return r.Verdict == "named" || r.Verdict == "symptom" || r.Verdict == "misleading"
}

// problem says which rule for a row is broken, or nil. It does not catch every
// row that no scorer could give: times are not held against the window.
func (r row) problem() error {
	hasAlert := r.EarnedBy != "none"
	switch {
	case r.Bed == "":
		return errors.New("bed must be there")
	case !r.restsOnNew() && !slices.Contains([]string{"unjudged", "silent", "none"}, r.Verdict):
		return fmt.Errorf("%q is not a verdict", r.Verdict)
	case r.EarnedBy == "" || r.Severity == "" || r.After == "" || r.AnyCriticalAfter == "":
		return errors.New("earned_by, severity, after and any_critical_after must all be there")
	case hasAlert != (r.restsOnNew() || r.Verdict == "unjudged"):
		return fmt.Errorf("earned_by does not go with the verdict %s", r.Verdict)
	case hasAlert != (r.Severity != "none") || hasAlert != (r.After != "none"):
		return errors.New("severity and after go with earned_by")
	case r.Severity == "info":
		return errors.New("an alert with the severity info never counts as new")
	case !r.restsOnNew() && r.AnyCriticalAfter != "none":
		return fmt.Errorf("with the verdict %s there is no new alert, so no critical one", r.Verdict)
	}
	return nil
}

// score writes the row as a score. The rule and the Pod get the number n, so
// that they differ between recordings, as they can between two clusters.
func (r row) score(n int) (result.Score, error) {
	if err := r.problem(); err != nil {
		return result.Score{}, err
	}
	after, err := seconds(r.After)
	if err != nil {
		return result.Score{}, err
	}
	critical, err := seconds(r.AnyCriticalAfter)
	if err != nil {
		return result.Score{}, err
	}
	// The earning alert is new and critical, so it is the first one or later.
	if r.restsOnNew() && r.Severity == "critical" && (critical == nil || *critical > *after) {
		return result.Score{}, errors.New("the first critical alert is later than the critical one that earned it")
	}
	// Misleading rests on the earliest new alert, and at the same moment a
	// critical one goes before the others.
	if r.Verdict == "misleading" && critical != nil &&
		(*critical < *after || *critical == *after && r.Severity != "critical") {
		return result.Score{}, errors.New("a critical alert would have earned the verdict misleading")
	}
	s := result.Score{AnyCriticalSeconds: critical}
	if r.Verdict != "none" {
		s.Scored, s.Verdict = true, r.Verdict
	}
	if after != nil {
		s.EarnedBy = &result.Earned{
			Alert: r.EarnedBy, Severity: r.Severity, Seconds: *after, Rule: fmt.Sprintf("rule-%d", n),
			Labels: map[string]string{"alertname": r.EarnedBy, "severity": r.Severity, "pod": fmt.Sprintf("pod-%d", n)},
		}
	}
	return s, nil
}

// seconds reads a time after the injection, such as 12m0.001s. "none" gives nil.
func seconds(text string) (*float64, error) {
	if text == "none" {
		return nil, nil
	}
	after, err := time.ParseDuration(text)
	if err != nil {
		return nil, err
	}
	if after <= 0 {
		return nil, fmt.Errorf("%q is not after the injection", text)
	}
	s := after.Seconds()
	return &s, nil
}
