package main

import "io"

func score(args []string, stdout, stderr io.Writer) int {
	return notBuilt("score", stderr)
}
