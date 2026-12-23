package main

import "io"

func replay(args []string, stdout, stderr io.Writer) int {
	return notBuilt("replay", stderr)
}
