package table

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

var header = []string{"fault", "rule set", "recording", "verdict", "alert", "severity", "minutes",
	"any critical", "compared", "rules not judged"}

// Markdown is the table, and below it what a row alone does not say.
func (t Table) Markdown() string {
	var out strings.Builder
	row := func(cells []string) {
		for i := range cells {
			// The \ first, or one in a name would undo the \ before a |.
			cells[i] = strings.NewReplacer(`\`, `\\`, `|`, `\|`).Replace(oneLine(cells[i]))
		}
		out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	line := func(format string, args ...any) { out.WriteString(oneLine(fmt.Sprintf(format, args...)) + "\n") }

	scores := t.sorted()
	row(slices.Clone(header))
	line("%s|", strings.Repeat("|---", len(header)))
	for _, s := range scores {
		row(cells(s))
	}
	line("")
	line("Minutes are counted from the injection, whole and rounded down: read them as within about a minute.")
	if t.TrialSeen {
		line("A trial is never listed.")
	}
	for _, s := range scores {
		line("")
		line("### Fault %s, rule set %s, recording %s", s.Fault, s.Set.Name, s.Recording)
		line("")
		notes(line, s)
	}
	return out.String()
}

// TSV is the same cells, and two more for what Markdown says below the table and
// changes how a verdict reads.
func (t Table) TSV() string {
	var out strings.Builder
	row := func(cells []string) {
		for i := range cells {
			cells[i] = oneLine(cells[i]) // also takes out tabs
		}
		out.WriteString(strings.Join(cells, "\t") + "\n")
	}
	row(append(slices.Clone(header), "if pending counted", "match that cannot be judged"))
	for _, s := range t.sorted() {
		pending := "-"
		if pendingDiffers(s) {
			pending = word(s.VerdictIfPendingCounted)
		}
		row(append(cells(s), pending, cmp.Or(unjudgedMatch(s), "-")))
	}
	return out.String()
}

// sorted keeps the rule sets on one recording side by side.
func (t Table) sorted() []result.Score {
	return slices.SortedFunc(slices.Values(t.Scores), func(a, b result.Score) int {
		return cmp.Or(strings.Compare(a.Fault, b.Fault), strings.Compare(a.Recording, b.Recording),
			strings.Compare(a.Set.Name, b.Set.Name))
	})
}

// cells is one row, under header. "-" means that there is nothing to say. The
// verdict columns of a run that is not scored have it, so that nothing there can
// be taken for zero or none. "compared" is always the count, also when it is 0.
func cells(s result.Score) []string {
	verdict, critical, unjudged := "not scored", "-", "-"
	if s.Scored {
		verdict, critical, unjudged = word(s.Verdict), "none", strconv.Itoa(len(s.CannotBeJudged))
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
	return []string{s.Fault, s.Set.Name, s.Recording, verdict, alert, severity, after, critical, compared, unjudged}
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
