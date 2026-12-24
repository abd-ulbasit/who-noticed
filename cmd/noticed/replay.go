package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	replayer "github.com/abd-ulbasit/who-noticed/internal/replay"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// replay runs a rule set over a recording and writes what it says to
// RUNS/ID/NAME.json. It is run from the root of the repository.
func replay(args []string, stdout, stderr io.Writer) int {
	var job replayer.Job
	var limits, runs string
	flags := flag.NewFlagSet("noticed replay", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&job.ID, "recording", "", "`id` of the recording")
	flags.StringVar(&job.SetName, "set", "", "`name` of the rule set, for the output")
	flags.StringVar(&job.RulesDir, "rules", "", "`folder` with the *.yaml files of the rule set")
	flags.StringVar(&job.Recordings, "recordings", ".recordings", "`folder` of the unpacked recordings")
	flags.StringVar(&limits, "limits", "specs/limits.yaml", "`file` with the numbers of the judge")
	flags.StringVar(&runs, "runs", ".runs", "`folder` for the output")
	flags.BoolVar(&job.Strict, "strict", false, "write nothing if a rule fails in any evaluation, and say which")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	path, err := replayInto(flags.Args(), job, limits, runs)
	if err != nil {
		fmt.Fprintf(stderr, "noticed replay: %v\n", err)
		return exitNotDone
	}
	fmt.Fprintf(stdout, "wrote %s\n", path)
	return 0
}

// replayInto replays and gives the file it wrote.
func replayInto(extra []string, job replayer.Job, limits, runs string) (path string, err error) {
	switch {
	case len(extra) > 0:
		return "", fmt.Errorf("unknown argument %q", extra[0])
	case job.ID == "":
		return "", fmt.Errorf("-recording is missing")
	case job.SetName == "":
		return "", fmt.Errorf("-set is missing")
	case !plainName(job.SetName):
		return "", fmt.Errorf("-set %q cannot name the output file: it has to be a file name, "+
			"without a path, that does not end in .score", job.SetName)
	case job.RulesDir == "":
		return "", fmt.Errorf("-rules is missing")
	}
	if job.Limits, err = spec.ReadLimits(limits); err != nil {
		return "", err
	}
	output, err := replayer.Recording(context.Background(), job)
	if err != nil {
		return "", err
	}
	// Into memory first, so that a value that cannot be written leaves no half file.
	var text bytes.Buffer
	if err := result.WriteJSON(&text, output); err != nil {
		return "", err
	}
	path = filepath.Join(runs, job.ID, job.SetName+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, text.Bytes(), 0o644)
}

// plainName says whether NAME.json is a file of its own in the folder of its
// recording. NAME.score.json beside it is the score of the set NAME.
func plainName(name string) bool {
	return name != "." && name != ".." && !strings.ContainsAny(name, `/\`) && !strings.HasSuffix(name, ".score")
}
