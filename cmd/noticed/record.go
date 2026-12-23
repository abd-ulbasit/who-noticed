package main

import "io"

func record(stderr io.Writer) int {
	return notBuilt("record", stderr)
}
