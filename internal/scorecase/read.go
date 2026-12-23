// Package scorecase reads the expected scores in specs/scores and says where a
// score differs from one. It exists so that verdicts are written down by hand,
// from specs/README.md, before there is a scorer. It is part of the judge, and
// only tests may import it. If it were wrong, a case could be read as asking
// less than it says, or a wrong score could pass as the expected one.
package scorecase

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Case is one question and its answer.
type Case struct {
	Name  string // the file name, without .yaml
	Input score.Input
	Want  Want
}

// world is what a case is about: the base, with what the case changes.
type world struct {
	Format   int      `yaml:"format"`
	Fault    string   `yaml:"fault"`
	Target   []string `yaml:"target"`
	UseQuiet []string `yaml:"use_quiet"`
	Run      side     `yaml:"run"`
	Quiet1   side     `yaml:"quiet1"`
	Quiet2   side     `yaml:"quiet2"`
	Quiet3   side     `yaml:"quiet3"`
	Quiet4   side     `yaml:"quiet4"`
}

// caseFile is a file in cases/. The base may not have the two fields of its own,
// or every case would inherit an answer.
type caseFile struct {
	World world  `yaml:",inline"`
	Asks  string `yaml:"asks"` // the question, for people
	Want  Want   `yaml:"want"`
}

// ReadAll reads every file in dir/cases, each on top of dir/base.yaml. The
// limits are the real ones, next to dir. Nothing is skipped.
func ReadAll(dir string) ([]Case, error) {
	limits, err := spec.ReadLimits(filepath.Join(dir, "..", "limits.yaml"))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "cases"))
	if err != nil {
		return nil, fmt.Errorf("reading the expected scores: %w", err)
	}
	if len(entries) == 0 {
		// A test that runs all cases would pass without asking anything.
		return nil, fmt.Errorf("reading the expected scores: there is no case in %s", dir)
	}
	var cases []Case
	for _, entry := range entries {
		c, err := readCase(dir, entry.Name(), limits)
		if err != nil {
			return nil, fmt.Errorf("reading expected score %s: %w", entry.Name(), err)
		}
		cases = append(cases, c)
	}
	return cases, nil
}

func readCase(dir, name string, limits spec.Limits) (Case, error) {
	// A fresh base for each case, so that no case sees another's changes.
	var file caseFile
	if err := read(filepath.Join(dir, "base.yaml"), &file.World, &file.World.Format); err != nil {
		return Case{}, fmt.Errorf("reading base.yaml: %w", err)
	}
	if err := read(filepath.Join(dir, "cases", name), &file, &file.World.Format); err != nil {
		return Case{}, err
	}
	if file.Asks == "" {
		return Case{}, errors.New("asks must be there")
	}
	if err := usesQuiet(filepath.Join(dir, "cases", name), file.World.UseQuiet); err != nil {
		return Case{}, err
	}
	input, err := build(dir, file.World, limits)
	if err != nil {
		return Case{}, err
	}
	if err := file.Want.complete(input); err != nil {
		return Case{}, err
	}
	return Case{Name: strings.TrimSuffix(name, ".yaml"), Input: input, Want: file.Want}, nil
}

// usesQuiet refuses a case that writes a quiet run which use_quiet leaves out.
// The run would be dropped without a word, and the case would not ask what it
// says. Only the case is looked at: the base has quiet4 for those that add it.
func usesQuiet(path string, use []string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var written map[string]yaml.Node
	if err := yaml.Unmarshal(text, &written); err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(written)) {
		// use_quiet starts with "use". Any other key like this is a quiet run.
		if strings.HasPrefix(key, "quiet") && !slices.Contains(use, key) {
			return fmt.Errorf("%s is written but not in use_quiet", key)
		}
	}
	return nil
}

// read reads one file on top of what into already holds. format is where into
// keeps the format of the file.
func read(path string, into any, format *int) error {
	if err := spec.ReadStrict(path, into, "format"); err != nil {
		return err
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(text, &document); err != nil {
		return err
	}
	// The library would keep the base's value, or empty a list, without a word.
	if line := emptyValue(&document); line > 0 {
		return fmt.Errorf("line %d: a field with no value", line)
	}
	if *format != 1 {
		return fmt.Errorf("format is %d, want 1", *format)
	}
	return nil
}

// emptyValue gives the line of the first field or item with no value, or 0.
func emptyValue(node *yaml.Node) int {
	if node.ShortTag() == "!!null" {
		return node.Line
	}
	for _, child := range node.Content {
		if line := emptyValue(child); line > 0 {
			return line
		}
	}
	return 0
}
