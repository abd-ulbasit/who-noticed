package scorecase

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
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

// The list of task 15, and three more: same-second, severity-none and
// look-back-target-after-consequence. A case that is deleted has to show.
var allCases = strings.Fields(`
	named symptom misleading silent silent-with-unjudged-rules wrong-target
	target-after-consequence same-moment same-second critical-elsewhere
	injection-still-active injection-cleared-pending injection-cleared-firing
	injection-cleared-before injection-fires-at-it window-fires-at-end window-fires-after-end
	two-rules-one-active two-rules-look-back-active earliest-misleading exact-time
	quiet-other-pod quiet-other-job quiet-pending quiet-from-unjudged-rule
	quiet-in-warmup quiet-started-before-healthy quiet-ended-before-healthy quiet-after-window
	quiet-fourth-run quiet-fourth-run-other-bed
	missing-metric-fired look-back-on-target look-back-on-consequence look-back-on-neither
	look-back-target-after-consequence look-back-and-symptom look-back-and-misleading
	look-back-and-named look-back-in-quiet look-back-active
	severity-info severity-none severity-unset made-by-check
	overloaded not-scored-trial not-scored-load-missing not-scored-differs
	not-scored-old-check not-scored-old-inject
	few-quiet-two few-quiet-twice few-quiet-trial few-quiet-overloaded few-quiet-differs
	few-quiet-other-bed few-quiet-other-fault few-quiet-old-check few-quiet-other-set
	scored-quiet-old-inject scored-compared-zero
`)

func TestEveryCaseLoads(t *testing.T) {
	var names []string
	for _, c := range readScores(t) {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	want := slices.Sorted(slices.Values(allCases))
	if !slices.Equal(names, want) {
		t.Errorf("cases %v, want %v", names, want)
	}
}

// A case that asks about one thing must not be refused for another. A made-up
// run fails the rules for accepting a run, is overloaded or differs from its
// replay only where its case expects that. Its changes are within its data.
func TestMadeUpRunsAreWrongOnlyWhereTheCaseSays(t *testing.T) {
	// The cases that do not have three quiet runs.
	quietRuns := map[string]int{"few-quiet-two": 2, "quiet-fourth-run": 4, "quiet-fourth-run-other-bed": 4}
	for _, c := range readScores(t) {
		if want := cmp.Or(quietRuns[c.Name], 3); len(c.Input.Quiet) != want {
			t.Errorf("%s: %d quiet runs, want %d", c.Name, len(c.Input.Quiet), want)
		}
		check := func(side score.Side, expected []string) {
			id := side.Recording.Manifest.ID
			found := map[string]bool{
				"proof":     len(proof.Problems(side.Recording, c.Input.Limits)) > 0,
				"overload":  len(agree.Overloaded(side.Replay.Load, c.Input.Limits)) > 0,
				"agreement": !side.Agreement.Same,
			}
			for kind, is := range found {
				if is != slices.Contains(expected, kind) {
					t.Errorf("%s, %s: has a problem of kind %s: %t", c.Name, id, kind, is)
				}
			}
			for _, alert := range side.Replay.Alerts {
				for _, change := range alert.Changes {
					if change.At.Before(side.Replay.From) || change.At.After(side.Replay.To) {
						t.Errorf("%s, %s: %s changes at %v, outside its data", c.Name, id, alert.Rule, change.At)
					}
				}
			}
		}
		check(c.Input.Run, c.Want.NotScored)
		for _, side := range c.Input.Quiet {
			check(side, c.Want.QuietRefused[side.Recording.Manifest.ID])
		}
	}
}

// The cases about older and other fault files ask their question only if those
// files differ from the made-up fault where their names say, and nowhere else.
func TestOtherFaultFilesDifferAsNamed(t *testing.T) {
	read := func(name string) spec.Fault {
		f, err := spec.ReadFault(scores + "/faults/" + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	now := read("example")
	for _, other := range []struct {
		file                          string
		sameID, sameCheck, sameAction bool
	}{
		{"old-check/example", true, false, false},
		{"old-inject/example", true, true, false},
		{"other/other", false, true, true},
	} {
		f := read(other.file)
		got := []bool{f.ID == now.ID, f.CheckSHA256() == now.CheckSHA256(), f.ActionSHA256() == now.ActionSHA256(),
			f.TargetSHA256() == now.TargetSHA256()}
		if want := []bool{other.sameID, other.sameCheck, other.sameAction, true}; !slices.Equal(got, want) {
			t.Errorf("%s: same id, check, action, target %v, want %v", other.file, got, want)
		}
	}
}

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

// Two alerts of one name need ids, and so two rules. A rule may be one that
// cannot be judged, or one that never became active.
func TestRulesOfACaseAreBuilt(t *testing.T) {
	const two = `run: {alerts: [{id: now, rule: missing_metric, labels: {alertname: A}, states: 1m firing},
  {id: daily, rule: look_back, labels: {alertname: A}, states: ""}]}
`
	text := strings.Replace(good, `run: {alerts: [{labels: {alertname: A}, states: "1m pending, 6m firing"}]}`+"\n", two, 1)
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	replay := cases[0].Input.Run.Replay
	var rules []string
	for _, rule := range replay.Rules {
		for _, reason := range rule.CannotBeJudged {
			rules = append(rules, rule.ID+" "+rule.Alert+" "+reason.Kind)
		}
	}
	if want := []string{"now A missing_metric", "daily A look_back"}; !slices.Equal(rules, want) {
		t.Errorf("rules %v, want %v", rules, want)
	}
	if len(replay.Alerts) != 1 || replay.Alerts[0].Rule != "now" {
		t.Errorf("alerts %v: want only that of rule now, the other never became active", replay.Alerts)
	}
}

// Everything a case writes about a run has to reach the scorer. The values differ
// from the base, and those of quiet1 and quiet3 from each other.
func TestEveryFieldOfARunIsBuilt(t *testing.T) {
	const text = `format: 1
asks: A question?
use_quiet: [quiet1, quiet2, quiet3, quiet4]
run:
  recorded: []
  bed: bed-r
  set_version: v-r
  trial: true
  load: {missed_evaluations: 1, self_scrape_gap_seconds: 2, cpu_waiting_5m: 3, etcd_commit_5m_seconds: 4, missing: [cpu_waiting_5m]}
  compared: 1000
  differences: 3
  alerts: [{labels: {alertname: A, namespace: shop, job: j, severity: critical}, states: 1m pending}]
quiet1: {bed: bed-1, set_version: v-1, compared: 11, alerts: [{labels: {alertname: One}, states: 1m pending}]}
quiet3: {bed: bed-3, set_version: v-3, compared: 13, alerts: [{labels: {alertname: Three}, states: 1m pending}]}
quiet4: {bed: bed-4, set_version: v-4, compared: 14, alerts: [{labels: {alertname: Four}, states: 1m pending}]}
want: {not_scored: [overload], quiet_refused: {}}
`
	cases, err := ReadAll(written(t, "", text))
	if err != nil {
		t.Fatal(err)
	}
	in := cases[0].Input
	run := in.Run
	// In the order: id, bed, set, trial, compared, same, number of differences.
	of := func(s score.Side) []any {
		m, a := s.Recording.Manifest, s.Agreement
		return []any{m.ID, m.BedSHA256, s.Replay.Set.SHA256, m.Trial, a.Compared, a.Same, len(a.Differences)}
	}
	for _, field := range []struct {
		name string
		got  any
		want string
	}{
		{"run", of(run), "[run bed-r v-r true 1000 false 3]"},
		{"fault files of run", len(run.Recording.Faults), "0"},
		{"load of run", run.Replay.Load, "{1 2 3 4 [cpu_waiting_5m]}"},
		{"labels", run.Replay.Alerts[0].Labels, "map[alertname:A job:j namespace:shop severity:critical]"},
		{"severity of the rule", run.Replay.Rules[0].Severity, "critical"},
		{"quiet1", of(in.Quiet[0]), "[quiet1 bed-1 v-1 false 11 true 0]"},
		{"alert of quiet1", in.Quiet[0].Replay.Alerts[0].Rule, "One"},
		{"quiet3", of(in.Quiet[2]), "[quiet3 bed-3 v-3 false 13 true 0]"},
		{"alert of quiet3", in.Quiet[2].Replay.Alerts[0].Rule, "Three"},
		{"quiet4", of(in.Quiet[3]), "[quiet4 bed-4 v-4 false 14 true 0]"},
		{"alert of quiet4", in.Quiet[3].Replay.Alerts[0].Rule, "Four"},
	} {
		if got := fmt.Sprint(field.got); got != field.want {
			t.Errorf("%s: %s, want %s", field.name, got, field.want)
		}
	}
}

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
		"empty item":              {"run: {", "use_quiet: [quiet1, ~, quiet3]\nrun: {", "use_quiet[1] is empty"},
		"empty value":             {"run: {", "run: {compared: , ", "line 3: a field with no value"},
		"no question":             {"asks: A question?\n", "", "asks must be there"},
		"unknown quiet":           {"run: {", "use_quiet: [quiet9]\nrun: {", `no quiet run "quiet9"`},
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
