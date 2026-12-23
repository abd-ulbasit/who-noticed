package scorecase

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/score"
)

// The expected scores of this repository.
const scores = "../../specs/scores"

func readScores(t *testing.T) []Case {
	t.Helper()
	cases, err := ReadAll(scores)
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestEveryCaseLoads(t *testing.T) {
	var names []string
	for _, c := range readScores(t) {
		names = append(names, c.Name)
	}
	want := []string{"overloaded", "target-after-consequence", "wrong-target"}
	if !slices.Equal(names, want) {
		t.Errorf("cases %v, want %v", names, want)
	}
}

// A case that asks about one thing must not be refused for another: the made-up
// runs have to pass the rules for accepting a run.
func TestMadeUpRunsMayBeScored(t *testing.T) {
	for _, c := range readScores(t) {
		if len(c.Input.Quiet) != 3 {
			t.Errorf("%s: %d quiet runs, want 3", c.Name, len(c.Input.Quiet))
		}
		for _, side := range append([]score.Side{c.Input.Run}, c.Input.Quiet...) {
			if problems := proof.Problems(side.Recording, c.Input.Limits); len(problems) > 0 {
				t.Errorf("%s, %s: %v", c.Name, side.Recording.Manifest.ID, problems)
			}
		}
	}
}

// written makes a folder of expected scores like the real one, with one case and
// the given base, or the real base if it is empty.
func written(t *testing.T, base, text string) string {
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

func contents(t *testing.T, path string) string {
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

func TestCaseIsReadOnTopOfTheBase(t *testing.T) {
	text := strings.Replace(good, "run: {", "quiet2: {bed: bed-b}\nrun: {load: {cpu_waiting_5m: 0.9}, compared: 0, ", 1)
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	in := cases[0].Input
	load := in.Run.Replay.Load
	if load.CPUWaiting5m != 0.9 || load.SelfScrapeGapSeconds != 30 {
		t.Errorf("load %+v: want the case's CPU waiting and the base's scrape gap", load)
	}
	if in.Run.Agreement.Compared != 0 || in.Quiet[0].Agreement.Compared != 2 {
		t.Errorf("compared %d and %d, want 0 from the case and 2 from the base",
			in.Run.Agreement.Compared, in.Quiet[0].Agreement.Compared)
	}
	if got := in.Quiet[1].Recording.Manifest.BedSHA256; got != "bed-b" {
		t.Errorf("bed of quiet2 is %q, want bed-b", got)
	}
	if got := in.Quiet[0].Recording.Manifest.BedSHA256; got != "bed-a" {
		t.Errorf("bed of quiet1 is %q: it has the same anchor as quiet2, but not its change", got)
	}
}

func TestAlertsOfACaseAreReadAsChanges(t *testing.T) {
	cases, err := ReadAll(written(t, "", good))
	if err != nil {
		t.Fatal(err)
	}
	replay := cases[0].Input.Run.Replay
	if len(replay.Alerts) != 1 || len(replay.Rules) != 1 || replay.Alerts[0].Rule != replay.Rules[0].ID {
		t.Fatalf("alerts %v and rules %v: want one alert with a rule of its own", replay.Alerts, replay.Rules)
	}
	changes := replay.Alerts[0].Changes
	start := cases[0].Input.Run.Recording.Manifest.Times.InjectStart
	if len(changes) != 2 || changes[1].State != "firing" || changes[1].At.Sub(start) != 6*time.Minute {
		t.Errorf("changes %v: want firing 6m after the injection at %v", changes, start)
	}
}

func TestTargetOfACaseReplacesThatOfTheFaultFile(t *testing.T) {
	cases, err := ReadAll(written(t, "", good+"target: ['{job=\"etcd\"}']\n"))
	if err != nil {
		t.Fatal(err)
	}
	fault, recorded := cases[0].Input.Fault, cases[0].Input.Run.Recording.Faults[0]
	if fault.Target[0].Text != `{job="etcd"}` || recorded.Target[0].Text != `{job="scheduler"}` {
		t.Errorf("target %q, recorded %q: want only the fault file for the score changed",
			fault.Target[0].Text, recorded.Target[0].Text)
	}
}

func TestReadRefuses(t *testing.T) {
	const scored = `{verdict: silent, earned_by: none, after: none, any_critical_after: none, verdict_if_pending_counted: silent, new: {}, unjudged_match: none, target_changed: false, left_out: {}, cannot_be_judged: [], quiet_refused: {}}`
	const notScored = `{not_scored: [overload], quiet_refused: {}}`
	for name, test := range map[string]struct{ old, new, want string }{
		"unknown field":    {"asks:", "why: x\nasks:", "why not found"},
		"format 2":         {"format: 1", "format: 2", "format is 2"},
		"format 1.9":       {"format: 1", "format: 1.9", "format must be there, as a whole number"},
		"part of a count":  {"run: {", "run: {compared: 2.9, ", `"2.9" is not a count`},
		"negative count":   {"run: {", "run: {differences: -1, ", `"-1" is not a count`},
		"empty item":       {"run: {", "use_quiet: [quiet1, ~, quiet3]\nrun: {", "use_quiet[1] is empty"},
		"empty value":      {"run: {", "run: {compared: , ", "line 3: a field with no value"},
		"no question":      {"asks: A question?\n", "", "asks must be there"},
		"unknown quiet":    {"run: {", "use_quiet: [quiet9]\nrun: {", `no quiet run "quiet9"`},
		"no alertname":     {"alertname: A", "job: a", "alertname of its own"},
		"same alertname":   {"}]}", "}, {labels: {alertname: A}, states: 1m firing}]}", "alertname of its own"},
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
