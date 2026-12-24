package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/abd-ulbasit/who-noticed/internal/spec"
	scoretable "github.com/abd-ulbasit/who-noticed/internal/table"
)

// table prints every score in RUNS as one table. It is run from the root of the
// repository.
func table(args []string, stdout, stderr io.Writer) int {
	var runs, limits, predictions string
	var tsv bool
	flags := flag.NewFlagSet("noticed table", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&runs, "runs", ".runs", "`folder` with the score files, ID/NAME.score.json")
	flags.StringVar(&limits, "limits", "specs/limits.yaml", "`file` with the numbers of the judge")
	flags.StringVar(&predictions, "predictions", "",
		"`file` of the owner's predictions, predictions.csv, for the last column (default: no such column)")
	flags.BoolVar(&tsv, "tsv", false, "print tab-separated lines, not Markdown")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	if err := printTable(stdout, flags.Args(), runs, limits, predictions, tsv); err != nil {
		fmt.Fprintf(stderr, "noticed table: %v\n", err)
		return exitNotDone
	}
	return 0
}

// printTable makes the whole table before it writes, so that an error leaves no
// half table.
func printTable(stdout io.Writer, extra []string, runs, limitsPath, predictions string, tsv bool) error {
	if len(extra) > 0 {
		return fmt.Errorf("unknown argument %q", extra[0])
	}
	scores, err := scoretable.Read(runs)
	if err != nil {
		return err
	}
	limits, err := spec.ReadLimits(limitsPath)
	if err != nil {
		return err
	}
	if predictions != "" {
		if scores.Predictions, err = readPredictions(predictions); err != nil {
			return err
		}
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

func readPredictions(path string) (scoretable.Predictions, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open the predictions: %w", err)
	}
	defer file.Close()
	read, err := scoretable.ReadPredictions(file)
	if err != nil {
		return nil, fmt.Errorf("predictions %s: %w", path, err)
	}
	return read, nil
}
