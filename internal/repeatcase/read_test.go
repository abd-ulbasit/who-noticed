package repeatcase

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The cases of this repository.
const repeats = "../../specs/repeats"

func readRepeats(t *testing.T) map[string]Case {
	t.Helper()
	cases, err := ReadAll(repeats)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Case{}
	for _, c := range cases {
		byName[c.Name] = c
	}
	return byName
}

func TestEveryCaseLoads(t *testing.T) {
	cases := readRepeats(t)
	want := []string{"both-silent", "critical-later", "critical-once", "equal", "five-minutes-apart",
		"misleading-other-alert", "much-differs", "one-millisecond-more", "other-alert", "other-bed-differs",
		"other-bed-no-third", "other-severity", "other-verdict", "silent-once", "third-not-scored",
		"three-first-and-last", "three-reasons-together", "three-second-and-third", "unjudged-later"}
	var names []string
	for name := range cases {
		names = append(names, name)
	}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Errorf("cases %v, want %v", names, want)
	}
}

// Without a case that differs in one point alone, a program could leave that
// point out and still give the right answer to every case.
func TestEveryReasonHasACaseOfItsOwn(t *testing.T) {
	cases := readRepeats(t)
	for _, reason := range reasons {
		alone := false
		for _, c := range cases {
			alone = alone || slices.Equal(c.Differ, []string{reason})
		}
		if !alone {
			t.Errorf("no case differs in %s and nothing else", reason)
		}
	}
}

// Without both orders, a program could forget that a difference can be below
// zero, and pass two recordings of which the older one has the later time.
func TestEachTimeDiffersInBothDirections(t *testing.T) {
	cases := readRepeats(t)
	for reason, at := range map[string]func(Recording) float64{
		"alert_time":    func(r Recording) float64 { return r.Score.EarnedBy.Seconds },
		"critical_time": func(r Recording) float64 { return *r.Score.AnyCriticalSeconds },
	} {
		var newerLater, olderLater bool
		for _, c := range cases {
			if len(c.Recordings) == 2 && slices.Contains(c.Differ, reason) {
				apart := at(c.Recordings[1]) - at(c.Recordings[0])
				newerLater, olderLater = newerLater || apart > 300, olderLater || apart < -300
			}
		}
		if !newerLater || !olderLater {
			t.Errorf("%s: a case with the newer later: %v, with the older later: %v, want both",
				reason, newerLater, olderLater)
		}
	}
}

// Every verdict but "silent" rests on an alert. A program that takes one of
// them to have none would compare no name, severity or time for it.
func TestEveryVerdictWithAnAlertHasACaseThatComparesIt(t *testing.T) {
	cases := readRepeats(t)
	for _, verdict := range []string{"named", "symptom", "misleading", "unjudged"} {
		compared := false
		for _, c := range cases {
			alert := slices.Contains(c.Differ, "alert") || slices.Contains(c.Differ, "severity") ||
				slices.Contains(c.Differ, "alert_time")
			for _, r := range c.Recordings {
				compared = compared || alert && r.Score.Verdict == verdict
			}
		}
		if !compared {
			t.Errorf("no case with the verdict %s expects its alert to differ", verdict)
		}
	}
}

// Two clusters give Pods other names. The cases are only a check of what is
// left out of the comparison if their recordings differ there.
func TestRecordingsGetNamesOfTheirOwn(t *testing.T) {
	r := readRepeats(t)["equal"].Recordings
	first, second := r[0].Score.EarnedBy, r[1].Score.EarnedBy
	if first.Rule == second.Rule || first.Labels["pod"] == second.Labels["pod"] {
		t.Errorf("rules %q and %q, Pods %q and %q, want them to differ",
			first.Rule, second.Rule, first.Labels["pod"], second.Labels["pod"])
	}
}

// The case is there for a program that subtracts seconds as they are.
func TestFiveMinutesApartIsHardInFloatingPoint(t *testing.T) {
	r := readRepeats(t)["five-minutes-apart"].Recordings
	first, second := r[0].Score, r[1].Score
	if apart := second.EarnedBy.Seconds - first.EarnedBy.Seconds; apart <= 300 {
		t.Errorf("earning alerts %v s apart, want a little over 300", apart)
	}
	if apart := *second.AnyCriticalSeconds - *first.AnyCriticalSeconds; apart <= 300 {
		t.Errorf("critical alerts %v s apart, want a little over 300", apart)
	}
}

// written makes a folder with one case in it.
func written(t testing.TB, text string) string {
	t.Helper()
	// Not t.TempDir: its path holds the name of the test, which an error would
	// then seem to mention.
	dir, err := os.MkdirTemp("", "repeats")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A case that the reader accepts. The tests of refusals change one thing in it.
const good = `format: 1
asks: A question?
recordings:
  - {bed: a, verdict: named, earned_by: A, severity: critical, after: 12m0.001s, any_critical_after: 9m}
  - {bed: b, verdict: none, earned_by: none, severity: none, after: none, any_critical_after: none}
want: {differ: [alert, critical], third_missing: true}
`

func TestCaseBecomesScores(t *testing.T) {
	cases, err := ReadAll(written(t, good))
	if err != nil {
		t.Fatal(err)
	}
	c := cases[0]
	first, second := c.Recordings[0], c.Recordings[1]
	earned := first.Score.EarnedBy
	for _, field := range []struct {
		name string
		got  any
		want string
	}{
		{"name", c.Name, "a"},
		{"answer", []any{c.Differ, c.ThirdMissing}, "[[alert critical] true]"},
		{"beds", first.Bed + second.Bed, "ab"},
		{"first", []any{first.Score.Scored, first.Score.Verdict, *first.Score.AnyCriticalSeconds}, "[true named 540]"},
		{"alert", []any{earned.Alert, earned.Severity, earned.Seconds, earned.Rule}, "[A critical 720.001 rule-0]"},
		{"labels", earned.Labels, "map[alertname:A pod:pod-0 severity:critical]"},
		{"not scored", []any{second.Score.Scored, second.Score.Verdict, second.Score.EarnedBy,
			second.Score.AnyCriticalSeconds}, "[false  <nil> <nil>]"},
	} {
		if got := fmt.Sprint(field.got); got != field.want {
			t.Errorf("%s: %s, want %s", field.name, got, field.want)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	for name, test := range map[string]struct{ old, new, want string }{
		"unknown field":      {"asks:", "why: x\nasks:", "why not found"},
		"unknown in a row":   {"bed: a,", "bed: a, rule: x,", "rule not found"},
		"unknown in want":    {"differ:", "same: true, differ:", "same not found"},
		"format 2":           {"format: 1", "format: 2", "format is 2"},
		"format 1.9":         {"format: 1", "format: 1.9", "format must be there, as a whole number"},
		"no question":        {"asks: A question?\n", "", "asks must be there"},
		"one recording":      {"  - {bed: b", "#", "at least two recordings"},
		"empty row":          {"  - {bed: b", "  - ~\n#", "recordings[1] is empty"},
		"no bed":             {"bed: a, ", "", "recordings[0]: bed must be there"},
		"no verdict":         {"verdict: named, ", "", `"" is not a verdict`},
		"unknown verdict":    {"named", "named it", `"named it" is not a verdict`},
		"no earned_by":       {"earned_by: A, ", "", "must all be there"},
		"no severity":        {"severity: critical, ", "", "must all be there"},
		"no after":           {"after: 12m0.001s, ", "", "must all be there"},
		"no critical":        {", any_critical_after: 9m", "", "must all be there"},
		"silent with alert":  {"named", "silent", "earned_by does not go with the verdict silent"},
		"named, no alert":    {"earned_by: A", "earned_by: none", "earned_by does not go with the verdict named"},
		"alert, no severity": {"severity: critical", "severity: none", "severity and after go with earned_by"},
		"alert, no time":     {"after: 12m0.001s", "after: none", "severity and after go with earned_by"},
		"critical, unjudged": {"named", "unjudged", "no new alert, so no critical one"},
		"critical too late":  {"any_critical_after: 9m", "any_critical_after: 13m", "the first critical alert is later"},
		"critical unlisted":  {"any_critical_after: 9m", "any_critical_after: none", "the first critical alert is later"},
		"not a time":         {"12m0.001s", "soon", `invalid duration "soon"`},
		"before injection":   {"any_critical_after: 9m", "any_critical_after: -9m", "not after the injection"},
		"at the injection":   {"any_critical_after: 9m", "any_critical_after: 0s", "not after the injection"},
		"no differ":          {"differ: [alert, critical], ", "", "want.differ must be there"},
		"no third_missing":   {", third_missing: true", "", "want.third_missing must be there"},
		"unknown reason":     {"[alert, critical]", "[minutes]", `"minutes" is unknown, written twice or out of order`},
		"reason twice":       {"[alert, critical]", "[alert, alert]", `"alert" is unknown, written twice or out of order`},
		"out of order":       {"[alert, critical]", "[critical, alert]", `"alert" is unknown, written twice or out of order`},
		"silent, critical": {"named, earned_by: A, severity: critical, after: 12m0.001s",
			"silent, earned_by: none, severity: none, after: none", "no new alert, so no critical one"},
		"info":                {"severity: critical", "severity: info", "info never counts"},
		"misleading, earlier": {"named", "misleading", "a critical alert would have earned"},
		"misleading, same time": {"named, earned_by: A, severity: critical, after: 12m0.001s, any_critical_after: 9m",
			"misleading, earned_by: A, severity: warning, after: 9m, any_critical_after: 9m",
			"a critical alert would have earned"},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(good, test.old, test.new, 1)
			if text == good {
				t.Fatalf("%q is not in the good case", test.old)
			}
			_, err := ReadAll(written(t, text))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %v, want one with %q", err, test.want)
			}
		})
	}
}

// Misleading rests on the earliest new alert. A critical one can be that alert,
// or come after it.
func TestReadAcceptsMisleading(t *testing.T) {
	for _, alert := range []string{
		"severity: critical, after: 9m, any_critical_after: 9m",
		"severity: warning, after: 9m, any_critical_after: 10m",
	} {
		text := strings.Replace(good, "named", "misleading", 1)
		text = strings.Replace(text, "severity: critical, after: 12m0.001s, any_critical_after: 9m", alert, 1)
		if _, err := ReadAll(written(t, text)); err != nil {
			t.Errorf("%s: %v", alert, err)
		}
	}
}

// TestCaseBecomesScores reads a true. A reader that always said so would pass it.
func TestThirdMissingFalseIsReadAsFalse(t *testing.T) {
	text := strings.Replace(good, "third_missing: true", "third_missing: false", 1)
	cases, err := ReadAll(written(t, text))
	if err != nil {
		t.Fatal(err)
	}
	if cases[0].ThirdMissing {
		t.Error("third_missing: false was read as true")
	}
}

// With no case, a test that runs all of them would pass without asking anything.
func TestNoCaseIsAnError(t *testing.T) {
	dir := written(t, good)
	if err := os.Remove(filepath.Join(dir, "a.yaml")); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{dir, filepath.Join(dir, "gone")} {
		if cases, err := ReadAll(folder); err == nil {
			t.Errorf("%s: read %v, want an error", folder, cases)
		}
	}
}

// Whatever a case says, the reader reads it or refuses it. It does not panic.
func FuzzReadCase(f *testing.F) {
	for _, name := range []string{"equal", "silent-once", "third-not-scored"} {
		text, err := os.ReadFile(filepath.Join(repeats, name+".yaml"))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(text))
	}
	f.Add(good)
	dir := written(f, good)
	f.Fuzz(func(t *testing.T, text string) {
		path := filepath.Join(dir, "a.yaml")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := readCase(path)
		if err == nil && len(c.Recordings) < 2 {
			t.Errorf("accepted %d recordings", len(c.Recordings))
		}
	})
}
