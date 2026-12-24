package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/abd-ulbasit/who-noticed/internal/blindspot"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
	scoretable "github.com/abd-ulbasit/who-noticed/internal/table"
)

// compareFiles are the files that noticed compare reads and writes.
type compareFiles struct {
	theirs, runs, list, limits, out string
}

// compare says whether we agree with BlindSpot, and writes that to a file. It is
// run from the root of the repository. Status 0 means that the file is written,
// whatever the answer is. The screen shows only that it is there: a log may be
// public before the owner has predicted what the file says.
func compare(args []string, stdout, stderr io.Writer) int {
	var files compareFiles
	flags := flag.NewFlagSet("noticed compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&files.theirs, "files", "",
		"`folder` with BlindSpot's files, from scripts/blindspot.sh --keep")
	flags.StringVar(&files.runs, "runs", ".runs", "`folder` with the score files, ID/NAME.score.json")
	flags.StringVar(&files.list, "list", "specs/blindspot.tsv", "`file` that lists their files and checksums")
	flags.StringVar(&files.limits, "limits", "specs/limits.yaml", "`file` with the numbers of the judge")
	flags.StringVar(&files.out, "out", "", "`file` for the answer")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	if err := compareInto(flags.Args(), files); err != nil {
		fmt.Fprintf(stderr, "noticed compare: %v\n", err)
		warnOld(stderr, "compare", files.out, "answer")
		return exitNotDone
	}
	fmt.Fprintf(stdout, "wrote %s\n", files.out)
	return 0
}

// compareInto answers for every fault of the list and writes the answers.
func compareInto(extra []string, files compareFiles) error {
	switch {
	case len(extra) > 0:
		return fmt.Errorf("unknown argument %q", extra[0])
	case files.theirs == "":
		return errors.New("-files is missing")
	case files.out == "":
		return errors.New("-out is missing")
	}
	limits, err := spec.ReadLimits(files.limits)
	if err != nil {
		return err
	}
	cases, err := blindspot.Read(files.theirs, files.list)
	if err != nil {
		return err
	}
	ours, err := scoretable.Read(files.runs)
	if err != nil {
		return err
	}
	var answers []blindspot.Answer
	for _, c := range cases {
		answer, err := blindspot.Fault(c, ours.Scores, limits)
		if err != nil {
			return err
		}
		answers = append(answers, answer)
	}
	var text bytes.Buffer
	if err := result.WriteJSON(&text, answers); err != nil {
		return err
	}
	return writeWhole(files.out, text.Bytes())
}
