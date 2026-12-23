package main

import (
	"flag"
	"fmt"
	"io"

	scoretable "github.com/abd-ulbasit/who-noticed/internal/table"
)

// table prints every score in RUNS as one table. It is run from the root of the
// repository.
func table(args []string, stdout, stderr io.Writer) int {
	var runs string
	var tsv bool
	flags := flag.NewFlagSet("noticed table", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&runs, "runs", ".runs", "`folder` with the score files, ID/NAME.score.json")
	flags.BoolVar(&tsv, "tsv", false, "print tab-separated lines, not Markdown")
	if err := flags.Parse(args); err != nil {
		return exitNotDone // flags has said what is wrong
	}
	if err := printTable(stdout, flags.Args(), runs, tsv); err != nil {
		fmt.Fprintf(stderr, "noticed table: %v\n", err)
		return exitNotDone
	}
	return 0
}

// printTable reads every score before it writes, so that an error leaves no half
// table.
func printTable(stdout io.Writer, extra []string, runs string, tsv bool) error {
	if len(extra) > 0 {
		return fmt.Errorf("unknown argument %q", extra[0])
	}
	scores, err := scoretable.Read(runs)
	if err != nil {
		return err
	}
	text := scores.Markdown()
	if tsv {
		text = scores.TSV()
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return fmt.Errorf("write the table: %w", err)
	}
	return nil
}
