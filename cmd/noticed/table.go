package main

import "io"

func table(args []string, stdout, stderr io.Writer) int {
	return notBuilt("table", stderr)
}
