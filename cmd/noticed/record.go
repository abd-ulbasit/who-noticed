package main

import "io"

func record(args []string, stdout, stderr io.Writer) int {
	return notBuilt("record", stderr)
}
