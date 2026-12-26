// Command mutate changes one thing at a time in the packages that decide, and
// fails when their tests still pass. It exists because coverage shows which
// lines ran, not what was checked. If it were wrong, a check that decides a
// verdict could lose its test and nobody would notice.
//
// Usage, from the root of the repository:
//
//	go run ./scripts/mutate [-part n/m] PACKAGE...
//
// With -part it tries only share n of m, so that m runs side by side try each
// mutant once. Without it, all.
// The list below is checked against the packages given, so give every package
// that has a line in it, as `make mutate` does. A line of another package fails
// the run: it could be a misspelt one that allows nothing and stays for ever.
//
// A change that no test can catch is listed in scripts/mutants-allowed.txt as
// "package file:function line becomes line | reason". One line allows one.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	atOnce = 4                // as many as a GitHub runner has cores
	limit  = 60 * time.Second // for the tests of one mutant; a loop may never end
)

func main() {
	if err := run(".", os.Args[1:], limit, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

func run(root string, args []string, limit time.Duration, out io.Writer) error {
	flags := flag.NewFlagSet("mutate", flag.ContinueOnError)
	text := flags.String("part", "1/1", "try only share n of m of the mutants, as n/m")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("read the arguments %q: %w", args, err)
	}
	p, err := readPart(*text)
	if err != nil {
		return err
	}
	packages := flags.Args()
	if len(packages) == 0 {
		return errors.New("no package given")
	}
	root, err = filepath.Abs(root) // the overlay wants absolute paths
	if err != nil {
		return fmt.Errorf("find the root: %w", err)
	}
	allowed, err := readAllowed(filepath.Join(root, "scripts", "mutants-allowed.txt"))
	if err != nil {
		return err
	}
	var mutants []mutant
	for _, pkg := range packages {
		// Tests that fail as they are would seem to catch every mutant.
		if output, err := goTest(root, pkg, limit); err != nil {
			return fmt.Errorf("the tests of %s fail without any change: %w\n%s", pkg, err, output)
		}
		found, err := readMutants(root, pkg)
		if err != nil {
			return err
		}
		mutants = append(mutants, found...)
	}
	if p.m > 1 {
		all := len(mutants)
		mutants = p.share(mutants, allowed)
		fmt.Fprintf(out, "part %d/%d: %d of %d mutants\n", p.n, p.m, len(mutants), all)
	}
	outcomes, err := tryAll(root, mutants, limit)
	if err != nil {
		return err
	}
	return report(out, mutants, outcomes, allowed)
}

func tryAll(root string, mutants []mutant, limit time.Duration) ([]outcome, error) {
	outcomes, errs := make([]outcome, len(mutants)), make([]error, len(mutants))
	slots := make(chan struct{}, atOnce)
	var all sync.WaitGroup
	for i, m := range mutants {
		slots <- struct{}{}
		all.Go(func() {
			outcomes[i], errs[i] = try(root, m, limit)
			<-slots
		})
	}
	all.Wait()
	return outcomes, errors.Join(errs...)
}

// report prints every survivor that is not allowed, every allowance without a
// survivor, and the counts. Either of the first two fails the run.
func report(out io.Writer, mutants []mutant, outcomes []outcome, allowed map[string]int) error {
	count := map[outcome]int{}
	unwanted, unused := 0, 0
	for i, m := range mutants {
		count[outcomes[i]]++
		switch key := m.String(); {
		case outcomes[i] != survived:
		case allowed[key] > 0:
			allowed[key]--
		default:
			fmt.Fprintln(out, "survived:", key)
			unwanted++
		}
	}
	for _, key := range slices.Sorted(maps.Keys(allowed)) {
		for range allowed[key] {
			fmt.Fprintln(out, "no such survivor:", key)
			unused++
		}
	}
	fmt.Fprintf(out, "%d mutants: %d killed, %d survived (%d allowed), %d did not compile\n",
		len(mutants), count[killed], count[survived], count[survived]-unwanted, count[notCompiled])
	if none := len(mutants) - count[killed] - count[survived] - count[notCompiled]; none != 0 {
		return fmt.Errorf("%d mutants without an outcome: they were not tried", none)
	}
	if unwanted+unused > 0 {
		return fmt.Errorf("%d not allowed survivors, %d lines of the list without one", unwanted, unused)
	}
	return nil
}

// readAllowed counts the allowances of each mutant.
func readAllowed(path string) (map[string]int, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the allowed survivors: %w", err)
	}
	allowed := map[string]int{}
	for line := range strings.Lines(string(text)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// The last one: the code of a mutant may hold a bar, a reason may not.
		end := strings.LastIndex(line, " | ")
		if end < 0 {
			return nil, fmt.Errorf("%s: want \"mutant | reason\", got %q", path, line)
		}
		allowed[line[:end]]++
	}
	return allowed, nil
}
