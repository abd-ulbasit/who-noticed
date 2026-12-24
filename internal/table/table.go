package table

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

var header = []string{"fault", "rule set", "recordings", "verdict", "alert", "severity", "minutes",
	"any critical", "compared", "rules not judged", "left out because of a quiet run", "note"}

// What the two columns count that a reader cannot tell from their names.
const columnMeanings = `- any critical: minutes until the first new critical alert, whatever it is about.
- compared: firings in the window matched between live and replay, for the rule set that ran live, without
  Watchdog. It checks the recording, so every rule set has it.`

// Markdown is the table, and below it what a row alone does not say.
// within is repeat_within of the limits: see package repeat.
func (t Table) Markdown(within time.Duration) (string, error) {
	columns, rows, err := t.rows(within)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	row := func(cells []string) {
		for i := range cells {
			// The \ first, or one in a name would undo the \ before a |.
			cells[i] = strings.NewReplacer(`\`, `\\`, `|`, `\|`).Replace(oneLine(cells[i]))
		}
		out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	line := func(format string, args ...any) { out.WriteString(oneLine(fmt.Sprintf(format, args...)) + "\n") }

	row(slices.Clone(columns))
	line("%s|", strings.Repeat("|---", len(columns)))
	for _, r := range rows {
		row(merge(columns, r, cells))
	}
	line("")
	line("Minutes are the replay's, also for the rule set that ran live. " +
		"They are counted from the injection, whole and rounded down: read them as within about a minute.")
	if t.TrialSeen {
		line("A trial is never listed.")
	}
	line("A cell with several values has them in the order of the recordings.")
	line("")
	for _, meaning := range strings.Split(columnMeanings, "\n") {
		out.WriteString(meaning + "\n")
	}
	for _, s := range sorted(t.Scores) {
		line("")
		line("### Fault %s, rule set %s, recording %s", s.Fault, s.Set.Name, s.Recording)
		line("")
		notes(line, s)
	}
	return out.String(), nil
}

// TSV is the same cells, two more for what Markdown says below the table and
// changes how a verdict reads, and three for a script: the test bed of the row,
// and of its fault and rule set on that bed, how many recordings are scored and
// whether a third one is missing.
func (t Table) TSV(within time.Duration) (string, error) {
	columns, rows, err := t.rows(within)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	row := func(cells []string) {
		for i := range cells {
			cells[i] = oneLine(cells[i]) // also takes out tabs
		}
		out.WriteString(strings.Join(cells, "\t") + "\n")
	}
	marks := []string{"if pending counted", "match that cannot be judged"}
	row(slices.Concat(columns, marks, []string{"bed_sha256", "scored recordings", "third missing"}))
	for _, r := range rows {
		third := "no"
		if r.thirdMissing {
			third = "yes"
		}
		row(append(append(merge(columns, r, cells), merge(marks, r, markCells)...),
			r.scores[0].BedSHA256, strconv.Itoa(r.scored), third))
	}
	return out.String(), nil
}

// sorted keeps the rule sets on one recording side by side. The id of a recording
// has its fault and then its time, so within a fault the oldest comes first.
func sorted(scores []result.Score) []result.Score {
	return slices.SortedFunc(slices.Values(scores), func(a, b result.Score) int {
		return cmp.Or(strings.Compare(a.Fault, b.Fault), strings.Compare(a.Recording, b.Recording),
			strings.Compare(a.Set.Name, b.Set.Name))
	})
}

// cells is one recording, under header without the note. "-" means that there is
// nothing to say. The verdict columns of a run that is not scored have it, so that
// nothing there can be taken for zero or none. "compared" is always the count,
// also when it is 0.
func cells(s result.Score) []string {
	verdict, critical, unjudged, quiet := "not scored", "-", "-", "-"
	if s.Scored {
		verdict, critical, unjudged = word(s.Verdict), "none", strconv.Itoa(len(s.CannotBeJudged))
		quiet = strconv.Itoa(leftOutByQuietRuns(s))
		if pendingDiffers(s) {
			verdict += "*"
		}
		if s.Verdict == "silent" {
			verdict += " (" + unjudged + " rules not judged)"
		}
		if s.TargetChanged {
			verdict += " (target changed)"
		}
		if s.AnyCriticalSeconds != nil {
			critical = minutes(*s.AnyCriticalSeconds)
		}
	}
	alert, severity, after := "-", "-", "-"
	if e := s.EarnedBy; e != nil {
		alert, severity, after = e.Alert, e.Severity, minutes(e.Seconds)
	}
	compared := strconv.Itoa(s.Compared)
	if s.PendingDifferences != 0 {
		compared += fmt.Sprintf(" (pending differences: %d)", s.PendingDifferences)
	}
	return []string{s.Fault, s.Set.Name, s.Recording, verdict, alert, severity, after, critical, compared, unjudged,
		quiet}
}

// markCells is one recording, under the two marks of the TSV.
func markCells(s result.Score) []string {
	pending := "-"
	if pendingDiffers(s) {
		pending = word(s.VerdictIfPendingCounted)
	}
	return []string{pending, cmp.Or(unjudgedMatch(s), "-")}
}

func leftOutByQuietRuns(s result.Score) int {
	count := 0
	for _, a := range s.LeftOut {
		if strings.HasPrefix(a.Why, result.FiredInQuietRun) {
			count++
		}
	}
	return count
}

// word is a verdict in the words of the PRD. A score file has a shorter form of
// two of them.
func word(verdict string) string {
	switch verdict {
	case "named":
		return "named it"
	case "unjudged":
		return "cannot be judged"
	}
	return verdict
}

// minutes are whole and rounded down.
func minutes(seconds float64) string { return strconv.Itoa(int(math.Floor(seconds / 60))) }

func pendingDiffers(s result.Score) bool { return s.VerdictIfPendingCounted != s.Verdict }

// unjudgedMatch names the alert of a rule that cannot be judged, if the verdict
// is one that it does not show.
func unjudgedMatch(s result.Score) string {
	if s.UnjudgedMatch == nil || (s.Verdict != "symptom" && s.Verdict != "misleading") {
		return ""
	}
	return s.UnjudgedMatch.Alert
}

// oneLine makes a space of every character that could end a line or a cell of a
// tab-separated line.
func oneLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, text)
}
