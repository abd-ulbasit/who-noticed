package scorecase

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// A want with every answer of a scored run, and one of a run that is not scored.
const (
	scored    = `{verdict: silent, earned_by: none, after: none, any_critical_after: none, verdict_if_pending_counted: silent, new: {}, unjudged_match: none, target_changed: false, left_out: {}, cannot_be_judged: [], quiet_refused: {}}`
	notScored = `{not_scored: [overload], quiet_refused: {}}`
)

// written makes a folder of expected scores like the real one, with one case and
// the given base, or the real base if it is empty.
func written(t testing.TB, base, text string) string {
	t.Helper()
	// Not t.TempDir: its path holds the name of the test, which an error would
	// then seem to mention.
	root, err := os.MkdirTemp("", "scores")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	if base == "" {
		base = contents(t, scores+"/base.yaml")
	}
	for path, content := range map[string]string{
		"limits.yaml":                contents(t, "../../specs/limits.yaml"),
		"scores/base.yaml":           base,
		"scores/faults/example.yaml": contents(t, scores+"/faults/example.yaml"),
		"scores/cases/a.yaml":        text,
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "scores")
}

func contents(t testing.TB, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// A case that the reader accepts. The tests of refusals change one thing in it.
const good = `format: 1
asks: A question?
run: {alerts: [{labels: {alertname: A}, states: "1m pending, 6m firing"}]}
want: {not_scored: [overload], quiet_refused: {}}
`

// A want may leave no answer out, or that answer would not be checked. So each
// one is taken away in turn, and each one is added to a run that is not scored.
func TestEveryAnswerMustBeWritten(t *testing.T) {
	fields := strings.Split(scored[1:len(scored)-1], ", ")
	if len(fields) != 11 {
		t.Fatalf("%d answers, want 11: %q", len(fields), fields)
	}
	refused := func(want, message string) {
		_, err := ReadAll(written(t, "", strings.Replace(good, notScored, want, 1)))
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("error %v, want one with %q", err, message)
		}
	}
	for i, field := range fields {
		name, _, _ := strings.Cut(field, ":")
		without := slices.Delete(slices.Clone(fields), i, i+1)
		refused("{"+strings.Join(without, ", ")+"}", "want."+name+" must be there")
		if name != "quiet_refused" { // a run that is not scored has it too
			refused(strings.Replace(notScored, "{}}", "{}, "+field+"}", 1), "want."+name+" must be left out")
		}
	}
}

func TestReadRefuses(t *testing.T) {
	for name, test := range map[string]struct{ old, new, want string }{
		"unknown field":   {"asks:", "why: x\nasks:", "why not found"},
		"format 2":        {"format: 1", "format: 2", "format is 2"},
		"format 1.9":      {"format: 1", "format: 1.9", "format must be there, as a whole number"},
		"part of a count": {"run: {", "run: {compared: 2.9, ", `"2.9" is not a count`},
		"negative count":  {"run: {", "run: {differences: -1, ", `"-1" is not a count`},
		"count too large": {"run: {", "run: {compared: 1001, ", `"1001" is not a count`},
		"count that would not fit": {"run: {", "run: {differences: 99999999999999999, ",
			`"99999999999999999" is not a count`},
		"missed evaluations is NaN": {"run: {", "run: {load: {missed_evaluations: .nan}, ",
			"run: load.missed_evaluations is not a number"},
		"scrape gap without end": {"run: {", "run: {load: {self_scrape_gap_seconds: .inf}, ",
			"run: load.self_scrape_gap_seconds is not a number"},
		"CPU waiting is NaN": {"run: {", "run: {load: {cpu_waiting_5m: .nan}, ",
			"run: load.cpu_waiting_5m is not a number"},
		"etcd commit without end, in a quiet run": {"run: {",
			"quiet2: {load: {etcd_commit_5m_seconds: -.inf}}\nrun: {",
			"quiet2: load.etcd_commit_5m_seconds is not a number"},
		"earned by no alert": {notScored, strings.Replace(scored, "earned_by: none", "earned_by: B", 1),
			`want.earned_by: the run has no alert "B"`},
		"empty item":    {"run: {", "use_quiet: [quiet1, ~, quiet3]\nrun: {", "use_quiet[1] is empty"},
		"empty value":   {"run: {", "run: {compared: , ", "line 3: a field with no value"},
		"no question":   {"asks: A question?\n", "", "asks must be there"},
		"unknown quiet": {"run: {", "use_quiet: [quiet9]\nrun: {", `no quiet run "quiet9"`},
		"a quiet run that is not used": {"run: {", "quiet4: {bed: bed-b}\nrun: {",
			"quiet4 is written but not in use_quiet"},
		"no alertname":            {"alertname: A", "job: a", "needs an alertname"},
		"no alertname with an id": {"labels: {alertname: A}", "id: A, labels: {job: a}", "needs an alertname"},
		"same alertname":          {"}]}", "}, {labels: {alertname: A}, states: 1m firing}]}", `id of its own, not "A"`},
		"an id that is another's name": {"}]}", "}, {id: A, labels: {alertname: B}, states: 1m firing}]}",
			`id of its own, not "A"`},
		"no states": {`, states: "1m pending, 6m firing"`, "", "states must be written"},
		"unknown kind of rule": {"{labels:", "{rule: judged, labels:",
			`"judged" is not why a rule cannot be judged`},
		"new names no rule": {notScored, strings.Replace(scored, "new: {}", "new: {B: other}", 1),
			`want.new: the run has no rule "B"`},
		"left_out names no rule": {notScored, strings.Replace(scored, "left_out: {}", "left_out: {B: x}", 1),
			`want.left_out: the run has no rule "B"`},
		"cannot_be_judged names no rule": {notScored, strings.Replace(scored, "cannot_be_judged: []",
			"cannot_be_judged: [B]", 1), `want.cannot_be_judged: the run has no rule "B"`},
		"unjudged_match names no rule": {notScored, strings.Replace(scored, "unjudged_match: none",
			"unjudged_match: B", 1), `want.unjudged_match: the run has no rule "B"`},
		"no state":         {`"1m pending, 6m firing"`, "1m", `"1m" is not a time and a state`},
		"unknown state":    {"6m firing", "6m shouting", `"6m shouting" is not a time and a state`},
		"not a time":       {"6m firing", "soon firing", `invalid duration "soon"`},
		"time going back":  {"6m firing", "1m firing", `"1m firing" is not later`},
		"bad target":       {"run: {", "target: ['{}']\nrun: {", "selector"},
		"no fault file":    {"run: {", "fault: faults/gone.yaml\nrun: {", "gone.yaml"},
		"nothing run":      {"run: {", "run: {recorded: [faults/lost.yaml], ", "lost.yaml"},
		"no quiet_refused": {", quiet_refused: {}", "", "want.quiet_refused must be there"},
		"no quiet_refused after a verdict": {notScored, strings.Replace(scored, ", quiet_refused: {}", "", 1),
			"want.quiet_refused must be there"},
		"no verdict": {notScored, strings.Replace(scored, "verdict: silent, ", "", 1), "want.verdict must be there"},
		"no target_changed": {notScored, strings.Replace(scored, "target_changed: false, ", "", 1),
			"want.target_changed must be there"},
		"verdict of a run not scored": {"quiet_refused", "verdict: silent, quiet_refused",
			"want.verdict must be left out"},
		"after is no time": {notScored, strings.Replace(scored, "after: none", "after: later", 1), `invalid duration "later"`},
		"critical is no time": {notScored, strings.Replace(scored, "any_critical_after: none",
			"any_critical_after: soon", 1), `invalid duration "soon"`},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(good, test.old, test.new, 1)
			if text == good {
				t.Fatalf("%q is not in the good case", test.old)
			}
			_, err := ReadAll(written(t, "", text))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %v, want one with %q", err, test.want)
			}
		})
	}
}

func TestBaseIsReadAsStrictly(t *testing.T) {
	base := contents(t, scores+"/base.yaml")
	for name, test := range map[string]struct{ base, want string }{
		"a want for all":  {base + "want: {quiet_refused: {}}\n", "want not found"},
		"format 2":        {strings.Replace(base, "format: 1", "format: 2", 1), "format is 2"},
		"an empty value":  {strings.Replace(base, "trial: false", "trial:", 1), "a field with no value"},
		"a part of a run": {strings.Replace(base, "compared: 2", "compared: 2.5", 1), "not a count"},
		"an empty base":   {"", "reading base.yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := written(t, "", good)
			if err := os.WriteFile(filepath.Join(dir, "base.yaml"), []byte(test.base), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := ReadAll(dir)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %v, want one with %q", err, test.want)
			}
		})
	}
}

// Whatever a case says, the reader reads it or refuses it. It does not panic.
func FuzzReadCase(f *testing.F) {
	for _, name := range allCases {
		f.Add(contents(f, scores+"/cases/"+name+".yaml"))
	}
	f.Add(good)
	f.Add(strings.Replace(good, "run: {", "run: {differences: 99999999999999999, ", 1))
	f.Add(strings.Replace(good, "run: {", "run: {load: {cpu_waiting_5m: .nan}, ", 1))
	limits, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		f.Fatal(err)
	}
	dir := written(f, "", good)
	f.Fuzz(func(t *testing.T, text string) {
		if err := os.WriteFile(filepath.Join(dir, "cases", "a.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := readCase(dir, "a.yaml", limits)
		if err != nil {
			return
		}
		c.Differences(result.Score{})
		// A load that is read can be written in a result, which refuses NaN.
		for _, side := range append([]score.Side{c.Input.Run}, c.Input.Quiet...) {
			if _, err := result.Marshal(side.Replay.Load); err != nil {
				t.Errorf("the load of %s: %v", side.Recording.Manifest.ID, err)
			}
		}
	})
}

// With no case, a test that runs all of them would pass without asking anything.
func TestNoCaseIsAnError(t *testing.T) {
	dir := written(t, "", good)
	if err := os.Remove(filepath.Join(dir, "cases", "a.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(dir); err == nil || !strings.Contains(err.Error(), "no case") {
		t.Errorf("error %v, want one that says there is no case", err)
	}
}
