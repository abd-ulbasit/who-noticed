package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	scorer "github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// score says whether a rule set noticed the outage of one recording, and writes
// that to RUNS/ID/NAME.score.json. It is run from the root of the repository.
// Status 0 means that the file is written, also when the run is not scored.
func score(args []string, stdout, stderr io.Writer) int {
	var job scorer.Job
	var limits, out string
	flags := flag.NewFlagSet("noticed score", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&job.ID, "recording", "", "`id` of the recording")
	flags.StringVar(&job.Set, "set", "", "`name` of the rule set to score")
	flags.StringVar(&job.Live, "live", "stack-defaults", "`name` of the rule set that ran live")
	flags.StringVar(&job.Fault, "fault", "", "fault `file` (default: the one in specs/faults for the run's fault)")
	flags.StringVar(&job.Index, "index", "recordings/index.tsv", "`file` that lists the released recordings")
	flags.StringVar(&job.Recordings, "recordings", ".recordings", "`folder` of the unpacked recordings")
	flags.StringVar(&limits, "limits", "specs/limits.yaml", "`file` with the numbers of the judge")
	flags.StringVar(&job.Runs, "runs", ".runs", "`folder` of the replay outputs")
	flags.StringVar(&out, "out", "", "`file` for the score (default RUNS/ID/NAME.score.json)")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	if out == "" {
		out = filepath.Join(job.Runs, job.ID, job.Set+".score.json")
	}
	note, err := scoreInto(flags.Args(), job, limits, out)
	if err != nil {
		fmt.Fprintf(stderr, "noticed score: %v\n", err)
		warnOld(stderr, "score", out, "score")
		return exitNotDone
	}
	if note != "" {
		fmt.Fprintf(stderr, "noticed score: %s\n", note)
	}
	fmt.Fprintf(stdout, "wrote %s\n", out)
	return 0
}

// scoreInto scores and writes the file. The note is that of scorer.Load.
func scoreInto(extra []string, job scorer.Job, limits, out string) (note string, err error) {
	switch {
	case len(extra) > 0:
		return "", fmt.Errorf("unknown argument %q", extra[0])
	case job.ID == "":
		return "", fmt.Errorf("-recording is missing")
	case job.Set == "":
		return "", fmt.Errorf("-set is missing")
	case !plainName(job.Set):
		return "", fmt.Errorf("-set %q cannot name the output file: it has to be a file name, "+
			"without a path, that does not end in .score", job.Set)
	}
	if job.Limits, err = spec.ReadLimits(limits); err != nil {
		return "", err
	}
	input, note, err := scorer.Load(job)
	if err != nil {
		return "", err
	}
	var text bytes.Buffer
	if err := result.WriteJSON(&text, scorer.Score(input)); err != nil {
		return "", err
	}
	return note, writeWhole(out, text.Bytes())
}

// warnOld says, after a command failed, that a file from an earlier run is not
// what was asked for now. A reader could take it for that.
func warnOld(stderr io.Writer, command, path, asked string) {
	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(stderr, "noticed %s: %s is still there, unchanged, from before. It is not the %s asked for now\n",
			command, path, asked)
	}
}

// writeWhole puts text in the place of path, or leaves path as it was: it writes
// a file beside it first, which then takes its name.
func writeWhole(path string, text []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	unfinished := path + ".unfinished"
	// After the rename there is nothing left to remove.
	defer os.Remove(unfinished)
	if err := os.WriteFile(unfinished, text, 0o644); err != nil {
		return err
	}
	return os.Rename(unfinished, path)
}
