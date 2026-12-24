// Package table puts score files into one table, as Markdown or as
// tab-separated lines. It exists so that rule sets and outages can be read side
// by side. It prints the verdict of the score file, in the words of the PRD, and
// internal/repeat says which recordings agree. It decides one thing itself:
// whether a prediction was written before the first recording of its outage. If
// it were wrong, a reader would take a verdict or a number for something it is
// not, would not see that the recordings of an outage disagree, or would take a
// prediction for one that was made without knowing a result.
package table

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// What proof says of a trial. A score file says it in no other way.
const trialProblem = "trial run: never scored"

// Table is the scores to print.
type Table struct {
	Scores    []result.Score // without the trials, which are never listed
	TrialSeen bool
	// Predictions adds the column "predicted". Without it, nil, there is none.
	Predictions Predictions
	// Predictions need both: when each line of predictions.csv came to main, and
	// when the first recording of each fault started.
	Written map[int]time.Time
	First   map[string]time.Time
	// Beds is the milestone of each test bed, and adds the column "test bed".
	// Without it, nil, there is none.
	Beds map[string]string
}

// Read reads every RUNS/ID/NAME.score.json. One file that cannot be read, or
// that is not the score of recording ID and rule set NAME, is an error: a table
// that left it out would look complete. So no two scores are of the same
// recording and set.
func Read(runs string) (Table, error) {
	paths, err := scoreFiles(runs)
	if err != nil {
		return Table{}, err
	}
	if len(paths) == 0 {
		return Table{}, fmt.Errorf("no score file %s: make one with noticed replay -recording ID -set NAME "+
			"-rules DIR, then noticed score -recording ID -set NAME", filepath.Join(runs, "ID", "NAME.score.json"))
	}
	var t Table
	for _, path := range paths {
		s, err := readScore(path)
		if err != nil {
			return Table{}, err
		}
		if slices.ContainsFunc(s.Problems, func(p result.Reason) bool { return p.Text == trialProblem }) {
			t.TrialSeen = true
			continue
		}
		t.Scores = append(t.Scores, s)
	}
	return t, nil
}

// scoreFiles gives the paths of the score files. It is not filepath.Glob, which
// passes over a folder that it cannot read.
func scoreFiles(runs string) ([]string, error) {
	folders, err := os.ReadDir(runs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look for score files: %w", err)
	}
	var paths []string
	for _, folder := range folders {
		dir := filepath.Join(runs, folder.Name())
		// Stat follows a link to a folder.
		info, err := os.Stat(dir)
		if err != nil {
			return nil, fmt.Errorf("look for score files: %w", err)
		}
		if !info.IsDir() {
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("look for score files: %w", err)
		}
		for _, file := range files {
			if strings.HasSuffix(file.Name(), ".score.json") {
				paths = append(paths, filepath.Join(dir, file.Name()))
			}
		}
	}
	return paths, nil
}

func readScore(path string) (result.Score, error) {
	file, err := os.Open(path)
	if err != nil {
		return result.Score{}, fmt.Errorf("open a score file: %w", err)
	}
	defer file.Close()
	s, err := result.ReadScore(file)
	if err != nil {
		return result.Score{}, fmt.Errorf("%s: %w", path, err)
	}
	recording, set := filepath.Base(filepath.Dir(path)), strings.TrimSuffix(filepath.Base(path), ".score.json")
	if s.Recording != recording || s.Set.Name != set {
		return result.Score{}, fmt.Errorf("%s: the file is the score of recording %q and set %q, not of what its name says",
			path, s.Recording, s.Set.Name)
	}
	return s, nil
}
