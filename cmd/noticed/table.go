package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/who-noticed/internal/spec"
	scoretable "github.com/abd-ulbasit/who-noticed/internal/table"
)

// tableFiles are the files that noticed table reads.
type tableFiles struct {
	runs, limits                string
	predictions, first, written string // all three, or none
	beds                        string
}

// table prints every score in RUNS as one table. It is run from the root of the
// repository.
func table(args []string, stdout, stderr io.Writer) int {
	var files tableFiles
	var tsv bool
	flags := flag.NewFlagSet("noticed table", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&files.runs, "runs", ".runs", "`folder` with the score files, ID/NAME.score.json")
	flags.StringVar(&files.limits, "limits", "specs/limits.yaml", "`file` with the numbers of the judge")
	flags.StringVar(&files.predictions, "predictions", "",
		"`file` of the owner's predictions, predictions.csv, for the column \"predicted\" (default: no such column)")
	flags.StringVar(&files.first, "first", "",
		"`file` with the start of the first recording of each fault, recordings/first.tsv (with -predictions)")
	flags.StringVar(&files.written, "written", "",
		"`file` with the time each line of the predictions came to main, from recordings/table.sh (with -predictions)")
	flags.StringVar(&files.beds, "beds", "",
		"`file` of test beds, recordings/milestones.tsv, for the column \"test bed\" (default: no such column)")
	flags.BoolVar(&tsv, "tsv", false, "print tab-separated lines, not Markdown")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	if err := printTable(stdout, flags.Args(), files, tsv); err != nil {
		fmt.Fprintf(stderr, "noticed table: %v\n", err)
		return exitNotDone
	}
	return 0
}

// printTable makes the whole table before it writes, so that an error leaves no
// half table.
func printTable(stdout io.Writer, extra []string, files tableFiles, tsv bool) error {
	if len(extra) > 0 {
		return fmt.Errorf("unknown argument %q", extra[0])
	}
	scores, err := scoretable.Read(files.runs)
	if err != nil {
		return err
	}
	limits, err := spec.ReadLimits(files.limits)
	if err != nil {
		return err
	}
	if err := addColumns(&scores, files); err != nil {
		return err
	}
	render := scores.Markdown
	if tsv {
		render = scores.TSV
	}
	text, err := render(limits.RepeatWithin)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return fmt.Errorf("write the table: %w", err)
	}
	return nil
}

// addColumns reads what the columns "predicted" and "test bed" need.
func addColumns(t *scoretable.Table, files tableFiles) (err error) {
	given := files.predictions != ""
	if given != (files.first != "") || given != (files.written != "") {
		return errors.New("-predictions, -first and -written only work together: " +
			"each prediction says when it was written")
	}
	if given {
		if t.Predictions, err = readFile(files.predictions, scoretable.ReadPredictions); err != nil {
			return err
		}
		if t.First, err = readFile(files.first, scoretable.ReadFirst); err != nil {
			return err
		}
		if t.Written, err = readFile(files.written, scoretable.ReadWritten); err != nil {
			return err
		}
	}
	if files.beds != "" {
		t.Beds, err = readFile(files.beds, scoretable.ReadBeds)
	}
	return err
}

// readFile reads one file with read, and names the file if that fails.
func readFile[T any](path string, read func(io.Reader) (T, error)) (T, error) {
	var none T
	file, err := os.Open(path)
	if err != nil {
		return none, fmt.Errorf("open a file for the table: %w", err)
	}
	defer file.Close()
	got, err := read(file)
	if err != nil {
		return none, fmt.Errorf("%s: %w", path, err)
	}
	return got, nil
}
