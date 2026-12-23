// Command noticed records outages of a small Kubernetes cluster, replays alert
// rules over the recordings and says which rules noticed. It exists so that a
// rule set can be tried against real outages without a cluster. This file only
// picks the command. If it were wrong, for example if a command that did nothing
// ended with status 0, a script would take it for one that worked.
package main

import (
	"fmt"
	"io"
	"os"
)

// The exit status when nothing was done.
const exitNotDone = 2

const usage = `usage: noticed <command>

  record  break a fresh test bed and save what happens
  replay  run a rule set over a recording
  score   say whether a rule set noticed the outage
  table   put the scores into one table
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// Every command takes its own arguments and both streams, so that building one
// changes only its own file.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitNotDone
	}
	switch args[0] {
	case "record":
		return record(args[1:], stdout, stderr)
	case "replay":
		return replay(args[1:], stdout, stderr)
	case "score":
		return score(args[1:], stdout, stderr)
	case "table":
		return table(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "noticed: unknown command %q\n\n%s", args[0], usage)
	return exitNotDone
}

func notBuilt(command string, stderr io.Writer) int {
	fmt.Fprintf(stderr, "noticed %s: not built yet\n", command)
	return exitNotDone
}
