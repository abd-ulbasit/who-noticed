package main

import (
	"fmt"
	"strconv"
	"strings"
)

// part is the share of the mutants that one run tries: number n of m. CI runs
// the parts side by side, because one run takes too long.
type part struct{ n, m int }

func readPart(text string) (part, error) {
	first, second, _ := strings.Cut(text, "/")
	n, errN := strconv.Atoi(first)
	m, errM := strconv.Atoi(second)
	if errN != nil || errM != nil || n < 1 || n > m {
		return part{}, fmt.Errorf("-part %q: want n/m with n from 1 to m", text)
	}
	return part{n, m}, nil
}

// share gives the mutants of this part, and takes out of allowed the lines that
// another part judges. Names are dealt out in the order in which they are found:
// mutants of one name share their allowances, so they stay in one part. A line
// that fits no mutant stays, so every part says it.
func (p part) share(mutants []mutant, allowed map[string]int) []mutant {
	var mine []mutant
	number := map[string]int{}
	for _, m := range mutants {
		name := m.String()
		if _, seen := number[name]; !seen {
			number[name] = len(number)
		}
		if number[name]%p.m == p.n-1 {
			mine = append(mine, m)
		} else {
			delete(allowed, name)
		}
	}
	return mine
}
