package table_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// reading takes the text apart. It knows the recordings, their rule sets and
// their numbers of rules that are not judged from the rows of the table alone.
type reading struct {
	t      *testing.T
	sets   map[string][]string // of each recording
	counts map[string]string   // "rules not judged", by recording and set
	got    map[string]*said    // by recording and set
	faults map[string]string   // of each recording that has a part of its own
	beds   map[string]string   // under which test bed each recording is named
	scored map[string][]string // of each rule set, the recordings named as scored
}

func (r *reading) of(recording, set string) *said {
	key := recording + " / " + set
	if r.got[key] == nil {
		r.got[key] = &said{}
	}
	return r.got[key]
}

func (r *reading) rows(lines []string) {
	header := strings.Split(strings.Trim(lines[0], "| "), " | ")
	for _, line := range lines[2:] {
		cells := strings.Split(strings.Trim(line, "| "), " | ")
		cell := func(column string) string { return cells[slices.Index(header, column)] }
		counts := strings.Split(cell("rules not judged"), ", ")
		for i, id := range strings.Split(cell("recordings"), ", ") {
			set := cell("rule set")
			r.sets[id] = append(r.sets[id], set)
			r.counts[id+" / "+set] = counts[min(i, len(counts)-1)]
		}
	}
}

// about reads the part of one recording: "- set-a, set-b: text".
func (r *reading) about(id string, lines []string) {
	printed, most := map[string]int{}, map[string]int{}
	ofSet := map[string]int{}
	for _, line := range lines {
		names, text, _ := strings.Cut(strings.TrimPrefix(line, "- "), ": ")
		printed[text]++
		for _, set := range strings.Split(names, ", ") {
			r.of(id, set).notes = append(r.of(id, set).notes, text)
			ofSet[set+"\n"+text]++
			most[text] = max(most[text], ofSet[set+"\n"+text])
		}
	}
	for text, times := range printed {
		if times != most[text] {
			r.t.Errorf("recording %s: %q is said %d times, but no rule set has it more than %d times", id, text, times,
				most[text])
		}
	}
}

// part reads the part of a test bed or a rule set: a head that names its
// recordings, then each thing once, with the recordings it holds for.
func (r *reading) part(heading string, lines []string) {
	set, ofRules := strings.CutPrefix(heading, "### Rules of ")
	set = strings.TrimSuffix(set, " that cannot be judged")
	bed := strings.TrimPrefix(heading, "### Quiet runs on test bed ")
	_, head, _ := strings.Cut(lines[0], ": ")
	if ofRules {
		r.scored[set] = strings.Split(head, ", ")
	}
	everything := []string{}
	for _, id := range strings.Split(head, ", ") {
		if ofRules {
			everything = append(everything, id+" / "+set)
			continue
		}
		if r.beds[id] != "" {
			r.t.Errorf("recording %s is under two test beds", id)
		}
		r.beds[id] = bed
		for _, set := range r.sets[id] {
			everything = append(everything, id+" / "+set)
		}
	}
	once := map[string]bool{}
	for i := 1; i < len(lines); i++ {
		fact := strings.TrimPrefix(lines[i], "- ")
		var holders []string
		if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  - only for: ") {
			i++
			holders = r.holders(strings.TrimPrefix(lines[i], "  - only for: "), set, ofRules)
			if slices.Equal(slices.Sorted(slices.Values(holders)), slices.Sorted(slices.Values(everything))) {
				r.t.Errorf("%s: %q holds for all, but names them: %q", heading, fact, lines[i])
			}
		} else {
			holders = everything
			if !ofRules {
				suffix := " (all " + strconv.Itoa(len(strings.Split(head, ", "))) + ")"
				var found bool
				if fact, found = strings.CutSuffix(fact, suffix); !found {
					r.t.Errorf("%s: %q holds for all, but does not end with %q", heading, fact, suffix)
				}
			}
		}
		if once[fact] {
			r.t.Errorf("%s: %q is said twice", heading, fact)
		}
		once[fact] = true
		for _, key := range holders {
			id, set, _ := strings.Cut(key, " / ")
			if ofRules {
				r.of(id, set).rules = append(r.of(id, set).rules, fact)
			} else {
				r.of(id, set).quiet = append(r.of(id, set).quiet, fact)
			}
		}
	}
}

// holders reads "a, b (set-a), c (set-a, set-b)".
func (r *reading) holders(text, ofSet string, ofRules bool) []string {
	var keys []string
	for text != "" {
		end := strings.Index(text+", ", ", ")
		var sets []string
		if open := strings.Index(text, " ("); open >= 0 && open < end {
			closing := strings.Index(text, ")")
			sets, end = strings.Split(text[open+2:closing], ", "), closing+1
			if len(sets) >= len(r.sets[text[:open]]) {
				r.t.Errorf("%q names every rule set of the recording", text[:end])
			}
		}
		id, _, _ := strings.Cut(text[:end], " (")
		switch {
		case ofRules:
			sets = []string{ofSet}
		case sets == nil:
			sets = r.sets[id]
		}
		for _, set := range sets {
			keys = append(keys, id+" / "+set)
		}
		text = strings.TrimPrefix(text[end:], ", ")
	}
	return keys
}

func takeApart(t *testing.T, markdown string) *reading {
	r := &reading{t: t, sets: map[string][]string{}, counts: map[string]string{}, got: map[string]*said{},
		faults: map[string]string{}, beds: map[string]string{}, scored: map[string][]string{}}
	table, _, _ := strings.Cut(markdown, "\n\n")
	r.rows(strings.Split(table, "\n"))
	parts := strings.Split(markdown, "\n### ")
	for _, text := range parts[1:] {
		lines := slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return line == "" })
		heading := "### " + lines[0]
		if fault, id, ok := strings.Cut(strings.TrimPrefix(heading, "### Fault "), ", recording "); ok {
			r.faults[id] = fault
			r.about(id, lines[1:])
		} else {
			r.part(heading, lines[1:])
		}
	}
	return r
}
