// Package spec reads the files in specs/ that say what is judged: the fault
// files and the limits. It exists so that every command reads them in one way
// and refuses a file it could misread. If it were wrong, a mistyped field or a
// pattern that fits anything could pass, and a run would be scored against a
// target, a check or a limit that nobody wrote.
package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The id of the run in which nothing is broken.
const quietID = "quiet"

// The longest a fault file may let its injection and its check take.
const (
	maxInject = 5 * time.Minute
	maxCheck  = 10 * time.Minute
)

// Fault is one fault file.
type Fault struct {
	Format           int
	ID, Name, Breaks string
	Inject           *Script // nil for the quiet run, like Check
	Check            *Check
	Target           []Selector
	Consequences     []Consequence
}

// Script is a shell script and the longest it may take.
type Script struct {
	Within time.Duration `yaml:"within"`
	Run    string        `yaml:"run"`
}

// Check asks whether a user would notice harm. Within is how long after the
// injection it may still not say "broken".
type Check struct {
	Asks          string
	Within        time.Duration
	Run           string
	Works, Broken *regexp.Regexp
}

// Consequence is something else that is expected to break, and why.
type Consequence struct {
	Because string
	Match   []Selector
}

// Quiet says that this is the run in which nothing is broken.
func (f Fault) Quiet() bool { return f.ID == quietID }

// A fault file as written, before its patterns and selectors are read.
type faultFile struct {
	Format       int               `yaml:"format"`
	ID           string            `yaml:"id"`
	Name         string            `yaml:"name"`
	Breaks       string            `yaml:"breaks"`
	Inject       *Script           `yaml:"inject"`
	Check        *checkFile        `yaml:"check"`
	Target       []string          `yaml:"target"`
	Consequences []consequenceFile `yaml:"consequences"`
}

type checkFile struct {
	Asks   string        `yaml:"asks"`
	Within time.Duration `yaml:"within"`
	Run    string        `yaml:"run"`
	Works  string        `yaml:"works"`
	Broken string        `yaml:"broken"`
}

type consequenceFile struct {
	Because string   `yaml:"because"`
	Match   []string `yaml:"match"`
}

// ReadFaults reads every file in dir, sorted by id. None is skipped: a file
// that is not a fault file is an error.
func ReadFaults(dir string) ([]Fault, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the fault files in %s: %w", dir, err)
	}
	var faults []Fault
	for _, entry := range entries {
		f, err := ReadFault(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		faults = append(faults, f)
	}
	slices.SortFunc(faults, func(a, b Fault) int { return strings.Compare(a.ID, b.ID) })
	return faults, nil
}

// ReadFault reads one fault file.
func ReadFault(path string) (Fault, error) {
	f, err := readFault(path)
	if err != nil {
		return Fault{}, fmt.Errorf("reading fault file %s: %w", path, err)
	}
	return f, nil
}

func readFault(path string) (Fault, error) {
	var file faultFile
	if err := ReadStrict(path, &file, "format"); err != nil {
		return Fault{}, err
	}
	if filepath.Base(path) != file.ID+".yaml" {
		return Fault{}, fmt.Errorf("id %q does not match the file name", file.ID)
	}
	return file.fault()
}

func (file faultFile) fault() (Fault, error) {
	f := Fault{Format: file.Format, ID: file.ID, Name: file.Name, Breaks: file.Breaks, Inject: file.Inject}
	switch {
	case f.Format != 1:
		return f, fmt.Errorf("format is %d, want 1", f.Format)
	case f.Name == "" || f.Breaks == "":
		return f, errors.New("name and breaks must not be empty")
	case f.Quiet():
		if file.Inject != nil || file.Check != nil || len(file.Target) > 0 || len(file.Consequences) > 0 {
			return f, errors.New("the quiet run has no inject, check, target or consequences")
		}
		return f, nil
	case file.Inject == nil || file.Check == nil || len(file.Target) == 0:
		return f, errors.New("a fault needs inject, check and at least one target")
	}
	err := checkScript("inject", file.Inject.Run, file.Inject.Within, maxInject)
	if err != nil {
		return f, err
	}
	if f.Check, err = file.Check.check(); err != nil {
		return f, err
	}
	if f.Target, err = selectors("target", file.Target); err != nil {
		return f, err
	}
	for i, c := range file.Consequences {
		field := fmt.Sprintf("consequences[%d]", i)
		if c.Because == "" || len(c.Match) == 0 {
			return f, fmt.Errorf("%s needs because and at least one match", field)
		}
		match, err := selectors(field+".match", c.Match)
		if err != nil {
			return f, err
		}
		f.Consequences = append(f.Consequences, Consequence{Because: c.Because, Match: match})
	}
	return f, nil
}

func (c checkFile) check() (*Check, error) {
	if c.Asks == "" {
		return nil, errors.New("check.asks must not be empty")
	}
	if err := checkScript("check", c.Run, c.Within, maxCheck); err != nil {
		return nil, err
	}
	works, err := pattern("check.works", c.Works)
	if err != nil {
		return nil, err
	}
	broken, err := pattern("check.broken", c.Broken)
	if err != nil {
		return nil, err
	}
	return &Check{Asks: c.Asks, Within: c.Within, Run: c.Run, Works: works, Broken: broken}, nil
}

// An empty script would do nothing and end well, like an injection that was skipped.
func checkScript(field, run string, within, most time.Duration) error {
	if strings.TrimSpace(run) == "" {
		return fmt.Errorf("%s.run must not be empty", field)
	}
	if within <= 0 || within > most {
		return fmt.Errorf("%s.within is %v, want above 0 and at most %v", field, within, most)
	}
	return nil
}

// pattern compiles a pattern for the whole output of a check: (?s) lets a dot
// cross lines. One that fits the empty string, as a missing one does, would
// fit a check that printed nothing.
func pattern(field, text string) (*regexp.Regexp, error) {
	re, err := regexp.Compile("(?s)" + text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if re.MatchString("") {
		return nil, fmt.Errorf("%s: %q matches the empty string", field, text)
	}
	return re, nil
}
