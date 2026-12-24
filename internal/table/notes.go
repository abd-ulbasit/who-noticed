package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// printLine writes one line.
type printLine = func(format string, args ...any)

// below writes what the rows do not say, each thing once: first what is about one
// recording, then the quiet runs of each test bed, then for each rule set the
// rules that cannot be judged.
func below(line printLine, scores []result.Score) {
	ordered := sorted(scores)
	ids, ofRecording := grouped(ordered, recordingOf)
	for _, id := range ids {
		aboutRecording(line, ofRecording[id])
	}
	beds, ofBed := grouped(ordered, func(s result.Score) string { return s.BedSHA256 })
	for _, bed := range beds {
		quietRuns(line, bed, ofBed[bed])
	}
	sets, ofSet := grouped(ordered, func(s result.Score) string { return s.Set.Name })
	for _, set := range sets {
		unjudgedRules(line, set, ofSet[set])
	}
}

// grouped splits scores by key. The keys are sorted, and within one key the
// scores keep their order.
func grouped(scores []result.Score, key func(result.Score) string) ([]string, map[string][]result.Score) {
	of := map[string][]result.Score{}
	for _, s := range scores {
		of[key(s)] = append(of[key(s)], s)
	}
	return slices.Sorted(maps.Keys(of)), of
}

func recordingOf(s result.Score) string { return s.Recording }

// aboutRecording writes what the scores of one recording say about it alone. A
// line that two rule sets have is written once, with both.
func aboutRecording(line printLine, scores []result.Score) {
	// Two new alerts of one score can read the same, and both count.
	type said struct {
		text string
		nth  int
	}
	var order []said
	sets := map[said][]string{}
	for _, s := range scores {
		times := map[string]int{}
		for _, text := range verdictNotes(s) {
			one := said{text, times[text]}
			times[text]++
			if sets[one] == nil {
				order = append(order, one)
			}
			sets[one] = append(sets[one], s.Set.Name)
		}
	}
	if len(order) == 0 {
		return
	}
	line("")
	line("### Fault %s, recording %s", scores[0].Fault, scores[0].Recording)
	line("")
	for _, one := range order {
		line("- %s: %s", strings.Join(sets[one], ", "), one.text)
	}
}

// verdictNotes is why one score is not scored, or what changes how its verdict reads.
func verdictNotes(s result.Score) []string {
	var notes []string
	add := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, args...)) }
	if pendingDiffers(s) {
		add(`\* would be "%s" if alerts that were only pending in a quiet run counted as known`,
			word(s.VerdictIfPendingCounted))
	}
	if s.TargetChanged {
		add("the target was changed after the recording")
	}
	for _, p := range s.Problems {
		add("not scored, %s: %s", p.Kind, p.Text)
	}
	if s.Verdict == "unjudged" {
		add("nothing new fired, but a rule that cannot be judged matched the target or a consequence")
	}
	if alert := unjudgedMatch(s); alert != "" {
		add("a rule that cannot be judged matched the target or a consequence: %s", alert)
	}
	// None of them is on the target or a consequence, so one name says too little.
	if s.Verdict == "misleading" {
		for _, a := range s.New {
			add("new alert: %s, severity %s, minutes %s", a.Labels["alertname"], a.Severity, minutes(a.Seconds))
		}
	}
	return notes
}

// quietRuns writes which quiet runs the recordings of one test bed used and
// refused. A quiet run can be refused for one fault or one rule set alone.
func quietRuns(line printLine, bed string, scores []result.Score) {
	ids, _ := grouped(scores, recordingOf)
	line("")
	line("### Quiet runs on test bed %s", bed)
	line("")
	line("Recordings on this test bed: %s", strings.Join(ids, ", "))
	line("")
	all := fmt.Sprintf(" (all %d)", len(ids))
	once(line, scores, scores, all, used)
	once(line, scores, scores, all, refused)
}

func used(s result.Score) []string {
	if len(s.QuietUsed) == 0 {
		return []string{"no quiet run used"}
	}
	var lines []string
	for _, id := range s.QuietUsed {
		lines = append(lines, "used: "+id)
	}
	return lines
}

func refused(s result.Score) []string {
	var lines []string
	for _, q := range s.QuietRefused {
		for _, r := range q.Reasons {
			lines = append(lines, fmt.Sprintf("refused: %s, %s: %s", q.ID, r.Kind, r.Text))
		}
	}
	return lines
}

// unjudgedRules writes the rules of one set that cannot be judged. A recording
// that is not scored has no list, so it does not count for "every recording".
func unjudgedRules(line printLine, set string, scores []result.Score) {
	if !slices.ContainsFunc(scores, func(s result.Score) bool { return s.Scored || len(s.CannotBeJudged) > 0 }) {
		return
	}
	scored := slices.DeleteFunc(slices.Clone(scores), func(s result.Score) bool { return !s.Scored })
	ids, _ := grouped(scored, recordingOf)
	line("")
	line("### Rules of %s that cannot be judged", set)
	line("")
	line("A rule with nothing under it holds for every scored recording of this set: %s", strings.Join(ids, ", "))
	line("")
	once(line, scores, scored, "", rules)
}

func rules(s result.Score) []string {
	// Said, so that a list without a rule does not read as one that was left out.
	if s.Scored && len(s.CannotBeJudged) == 0 {
		return []string{"none"}
	}
	var lines []string
	for _, u := range s.CannotBeJudged {
		var why []string
		for _, r := range u.Why {
			why = append(why, r.Text)
		}
		lines = append(lines, fmt.Sprintf("%s (rule %s): %s", u.Alert, u.Rule, strings.Join(why, "; ")))
	}
	return lines
}

// once writes each line that linesOf gives for the scores one time, in the order
// of the text. A line that holds for all of everything gets the mark. Any other
// has the recordings that it holds for under it.
func once(line printLine, scores, everything []result.Score, mark string, linesOf func(result.Score) []string) {
	holds := map[string][]result.Score{}
	for _, s := range scores {
		for _, text := range linesOf(s) {
			holds[text] = append(holds[text], s)
		}
	}
	same := func(a, b result.Score) bool { return a.Recording == b.Recording && a.Set == b.Set }
	for _, text := range slices.Sorted(maps.Keys(holds)) {
		if slices.EqualFunc(holds[text], everything, same) {
			line("- %s%s", text, mark)
			continue
		}
		line("- %s", text)
		line("  - only for: %s", strings.Join(named(holds[text], scores), ", "))
	}
}

// named is the recordings of the scores in with. Behind a recording are those
// rule sets, if with does not have every score that all has of it.
func named(with, all []result.Score) []string {
	ids, inWith := grouped(with, recordingOf)
	_, inAll := grouped(all, recordingOf)
	var names []string
	for _, id := range ids {
		name := id
		if len(inWith[id]) < len(inAll[id]) {
			var sets []string
			for _, s := range inWith[id] {
				sets = append(sets, s.Set.Name)
			}
			name += " (" + strings.Join(sets, ", ") + ")"
		}
		names = append(names, name)
	}
	return names
}
