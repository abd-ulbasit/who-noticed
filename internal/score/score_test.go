package score_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// What the expected scores do not compare. Each test starts from one of them.

func input(t *testing.T, name string) score.Input {
	t.Helper()
	for _, c := range readCases(t) {
		if c.Name == name {
			return c.Input
		}
	}
	t.Fatalf("there is no case %q", name)
	return score.Input{}
}

// add gives a run one more alert with a rule of its own. Each change is a time
// after the injection, or after the mark of a quiet run, and a state.
func add(side *score.Side, rule string, labels map[string]string, changes ...string) {
	side.Replay.Rules = append(side.Replay.Rules, result.Rule{ID: rule, Alert: labels["alertname"]})
	alert := result.Alert{Rule: rule, Labels: labels}
	for _, change := range changes {
		after, state, _ := strings.Cut(change, " ")
		d, err := time.ParseDuration(after)
		if err != nil {
			panic(err)
		}
		at := side.Recording.Manifest.Times.InjectStart.Add(d)
		alert.Changes = append(alert.Changes, result.Change{At: at, State: state})
	}
	side.Replay.Alerts = append(side.Replay.Alerts, alert)
}

// lookBack marks the last rule that add made.
func lookBack(side *score.Side) {
	side.Replay.Rules[len(side.Replay.Rules)-1].CannotBeJudged = []result.Reason{{Kind: "look_back", Text: "looks back 24h5m"}}
}

// labels reads "alertname=A job=scheduler".
func labels(text string) map[string]string {
	all := map[string]string{}
	for _, pair := range strings.Fields(text) {
		name, value, _ := strings.Cut(pair, "=")
		all[name] = value
	}
	return all
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		t.Errorf("%s: got %s, want %s", what, g, w)
	}
}

func TestEarnedAlertCarriesItsLabelsAndSelector(t *testing.T) {
	for name, want := range map[string]string{
		"named":      `map[alertname:SchedulerGone job:scheduler severity:warning] {job="scheduler"}`,
		"symptom":    `map[alertname:PodStuck namespace:shop severity:warning] {namespace="shop"}`,
		"misleading": `map[alertname:NodeBusy job:node-exporter severity:warning] `,
	} {
		e := score.Score(input(t, name)).EarnedBy
		equal(t, name, fmt.Sprint(e.Labels, " ", e.Matched), want)
		equal(t, name+", alert", e.Alert, e.Labels["alertname"])
	}
	got := score.Score(input(t, "look-back-and-symptom")).UnjudgedMatch
	equal(t, "unjudged_match", *got, result.Earned{Alert: "SchedulerBudget", Rule: "SchedulerBudget", Severity: "warning",
		Seconds: 360, Labels: labels("alertname=SchedulerBudget job=scheduler severity=warning"), Matched: `{job="scheduler"}`})
}

func TestListedAlertsCarryTheirTimeAndSeverity(t *testing.T) {
	in := input(t, "silent")
	add(&in.Run, "new", labels("alertname=A job=scheduler"), "6m0.25s firing")
	add(&in.Run, "out", labels("alertname=B severity=info"), "8m firing")
	got := score.Score(in)
	equal(t, "new", got.New, []result.NewAlert{{Rule: "new", Labels: labels("alertname=A job=scheduler"),
		Seconds: 360.25, Severity: "unset", Is: "target"}})
	equal(t, "left_out", got.LeftOut, []result.LeftOut{{Rule: "out", Labels: labels("alertname=B severity=info"),
		Seconds: 480, Why: "severity info"}})
	equal(t, "earned_by", got.EarnedBy.Severity, "unset")
}

// Each alert fails two points, and the first one is the reason.
func TestFirstFailedPointIsShown(t *testing.T) {
	for _, test := range []struct {
		why, labels string
		changes     []string
		lookBack    bool
		quiet       bool // a quiet run had it firing too
	}{
		{"severity none", "alertname=A severity=none pod=proof-1", []string{"6m firing"}, false, false},
		{"made by the check", "alertname=A pod=proof-1", []string{"-1m pending", "6m firing"}, false, false},
		{"active since before the injection", "alertname=A", []string{"-1m pending", "6m firing"}, false, true},
		{"fired in quiet run quiet1", "alertname=A", []string{"6m firing"}, true, true},
	} {
		in := input(t, "silent")
		add(&in.Run, "a", labels(test.labels), test.changes...)
		if test.lookBack {
			lookBack(&in.Run)
		}
		if test.quiet {
			add(&in.Quiet[0], "quiet", labels(test.labels), "1m firing")
		}
		got := score.Score(in)
		equal(t, test.why, got.LeftOut[0].Why, test.why)
	}
}

// Which quiet run is named, and when "from a rule that cannot be judged" follows.
func TestReasonNamesTheQuietRun(t *testing.T) {
	in := input(t, "silent")
	add(&in.Run, "a", labels("alertname=A"), "6m firing")
	for _, i := range []int{2, 1} {
		add(&in.Quiet[i], "daily", labels("alertname=A"), "1m firing")
		lookBack(&in.Quiet[i])
	}
	equal(t, "one rule", score.Score(in).LeftOut[0].Why, "fired in quiet run quiet2, from a rule that cannot be judged")
	add(&in.Quiet[1], "now", labels("alertname=A pod=other"), "2m firing")
	// The judged rule is not the last one that is looked at.
	add(&in.Quiet[1], "weekly", labels("alertname=A pod=third"), "3m firing")
	lookBack(&in.Quiet[1])
	equal(t, "a judged rule too", score.Score(in).LeftOut[0].Why, "fired in quiet run quiet2")
}

// The part of a quiet run that counts starts when the bed was healthy, at -11m,
// and ends with the window.
func TestEdgesOfTheQuietPart(t *testing.T) {
	for _, test := range []struct {
		changes []string
		verdict string
		marked  bool // pending there
	}{
		{[]string{"-20m firing", "-11m inactive"}, "named", false},
		{[]string{"-20m firing", "-10m59.999s inactive"}, "silent", false},
		{[]string{"-11m firing", "-10m inactive"}, "silent", false},
		{[]string{"75m firing"}, "silent", false},
		{[]string{"75m0.001s firing"}, "named", false},
		{[]string{"-20m pending", "-11m inactive"}, "named", false},
		{[]string{"75m pending"}, "named", true},
	} {
		in := input(t, "named")
		add(&in.Quiet[1], "q", labels("alertname=SchedulerGone job=scheduler"), test.changes...)
		got := score.Score(in)
		equal(t, fmt.Sprint(test.changes), got.Verdict, test.verdict)
		marked := len(got.New) == 1 && got.New[0].PendingInQuietRun
		equal(t, fmt.Sprint(test.changes, " marked"), marked, test.marked)
	}
}

// An alert of a rule that looks back can be kept out by a quiet run as well.
func TestPendingCountedForRulesThatLookBack(t *testing.T) {
	in := input(t, "look-back-on-target")
	add(&in.Quiet[0], "q", labels("alertname=SchedulerBudget job=scheduler"), "1m pending")
	got := score.Score(in)
	equal(t, "verdicts", got.Verdict+" "+got.VerdictIfPendingCounted, "unjudged silent")
}

func TestSameMomentIsDecidedByNameAndThenByLabels(t *testing.T) {
	// Each pair: the one that earns it first. The times are one millisecond.
	for _, pair := range [][2]string{
		{"alertname=Z severity=critical", "alertname=A severity=warning"},
		{"alertname=Z severity=warning", "alertname=A severity=page"},
		{"alertname=A severity=page", "alertname=B"},
		// "addr" sorts before "alertname": by labels alone, B would come first.
		{"alertname=A", "alertname=B addr=a"},
		{"alertname=A pod=a", "alertname=A pod=b"},
		// The names are compared before the values,
		{"alertname=A job=z", "alertname=A pod=a"},
		// pair by pair, however many there are.
		{"alertname=A job=a pod=a", "alertname=A job=b"},
		// Only if all pairs are the same do fewer go first.
		{"alertname=A job=a", "alertname=A job=a pod=a"},
	} {
		in := input(t, "silent")
		add(&in.Run, "r1", labels(pair[1]), "6m firing")
		add(&in.Run, "r2", labels(pair[0]), "6m0.0004s firing")
		equal(t, pair[0]+" before "+pair[1], score.Score(in).EarnedBy.Rule, "r2")
	}
	// Two rules make the same alert at the same moment.
	in := input(t, "silent")
	add(&in.Run, "r2", labels("alertname=A"), "6m firing")
	add(&in.Run, "r1", labels("alertname=A"), "6m firing")
	equal(t, "same alert", score.Score(in).EarnedBy.Rule, "r1")
}

func TestRefusedQuietRunGivesEveryReason(t *testing.T) {
	in := input(t, "named")
	bad := &in.Quiet[0]
	bad.Recording.Manifest.Fault.ID = "example"
	bad.Recording.Manifest.Trial = true
	bad.Recording.Manifest.BedSHA256 = "another"
	bad.Recording.Faults = nil
	bad.Replay.Load.Missing = []string{"cpu_waiting_5m"}
	bad.Replay.Set.SHA256 = "another"
	bad.Agreement = result.Agreement{Differences: []result.Difference{{}, {}}}
	in.Quiet = append(in.Quiet, *bad)
	got := score.Score(in)
	equal(t, "refused", len(got.QuietRefused), 2)
	equal(t, "reasons", got.QuietRefused[1].Reasons, []result.Reason{
		{Kind: "not_quiet", Text: `it is a run of fault "example"`},
		{Kind: "twice", Text: "the same run was given before"},
		{Kind: "proof", Text: "trial run: never scored"},
		{Kind: "proof", Text: "the recording has no fault file"},
		{Kind: "proof", Text: `a check of fault "example" ran, of which faults/ has no check`},
		{Kind: "proof", Text: `a check of fault "example" ran, of which faults/ has no check`},
		{Kind: "proof", Text: `a check of fault "example" ran, of which faults/ has no check`},
		{Kind: "proof", Text: "no check after the injection says broken"},
		{Kind: "overload", Text: "cpu_waiting_5m has no data"},
		{Kind: "agreement", Text: "live and replay differ, 2 differences"},
		{Kind: "bed", Text: "another test bed"},
		{Kind: "check", Text: `it did not run the check that fault "example" has now`},
		{Kind: "set", Text: "replayed with another version of the rule set"},
	})
}

func TestEveryProblemIsListed(t *testing.T) {
	in := input(t, "named")
	in.Run.Recording.Manifest.Trial = true
	in.Run.Recording.Manifest.Fault.ActionSHA256 = "another"
	in.Run.Replay.Load.CPUWaiting5m = 0.9
	in.Run.Agreement.Same = false
	in.Quiet = in.Quiet[:2]
	got := score.Score(in)
	equal(t, "problems", got.Problems, []result.Reason{
		{Kind: "proof", Text: "trial run: never scored"},
		{Kind: "proof", Text: `the manifest ran another action than faults/example.yaml has`},
		{Kind: "overload", Text: "cpu_waiting_5m is 0.9, over the limit of 0.5"},
		{Kind: "agreement", Text: "live and replay differ, 0 differences"},
		{Kind: "action", Text: `the run did not run the injection and check that fault "example" has now`},
		{Kind: "quiet_count", Text: "2 quiet runs fit, want at least 3"},
	})
	equal(t, "verdicts", got.Verdict+got.VerdictIfPendingCounted, "")
	equal(t, "lists", fmt.Sprint(got.New, got.LeftOut, got.CannotBeJudged, got.Notes), "[] [] [] []")
	equal(t, "earned", got.EarnedBy == nil && got.UnjudgedMatch == nil && got.AnyCriticalSeconds == nil, true)
	equal(t, "quiet_used", got.QuietUsed, []string{"quiet1", "quiet2"})
}

// A target or consequences changed after the recording: scored, and marked.
func TestChangedTargetAndConsequences(t *testing.T) {
	other, err := spec.ParseSelector(`{job="other"}`)
	if err != nil {
		t.Fatal(err)
	}
	in := input(t, "symptom")
	in.Fault.Consequences = []spec.Consequence{{Match: []spec.Selector{other}}}
	got := score.Score(in)
	equal(t, "consequences", fmt.Sprintln(got.Scored, got.TargetChanged, got.Verdict), "true true misleading\n")
	shop, err := spec.ParseSelector(`{namespace="shop"}`)
	if err != nil {
		t.Fatal(err)
	}
	in.Fault.Target = []spec.Selector{shop}
	got = score.Score(in)
	equal(t, "both", fmt.Sprintln(got.Scored, got.TargetChanged, got.Verdict), "true true named\n")
}

func TestScoreSaysWhatItWasMadeFrom(t *testing.T) {
	got := score.Score(input(t, "named"))
	equal(t, "made from", fmt.Sprint(got.Format, got.Recording, got.Fault, got.Set, got.BedSHA256),
		fmt.Sprint(1, "run", "example", result.Set{Name: "made-up", SHA256: "v1"}, "bed-a"))
	// What the live comparison counted is carried along, for the table.
	in := input(t, "named")
	in.Run.Agreement.Compared, in.Run.Agreement.PendingDifferences = 4, 2
	got = score.Score(in)
	equal(t, "compared", fmt.Sprint(got.Compared, got.PendingDifferences), "4 2")
}

// Minutes are the replay's, also for the set that ran live: how far its live
// firings were from the replayed ones moves none of them.
func TestMinutesAreTheReplays(t *testing.T) {
	for _, apart := range []float64{0, 30} {
		in := input(t, "silent")
		add(&in.Run, "a", labels("alertname=A job=scheduler severity=critical"), "6m firing")
		in.Run.Agreement.LargestSeconds = apart
		got := score.Score(in)
		equal(t, fmt.Sprint("live ", apart, " s apart"),
			fmt.Sprint(got.EarnedBy.Seconds, got.New[0].Seconds, *got.AnyCriticalSeconds), "360 360 360")
	}
}

func TestRulesThatCannotBeJudged(t *testing.T) {
	missing := []result.Reason{{Kind: "missing_metric", Text: "no metric m"}}
	in := input(t, "silent")
	add(&in.Run, "c", labels("alertname=Daily"), "-5m firing")
	lookBack(&in.Run)
	add(&in.Run, "b", labels("alertname=NeverFired"), "6m pending")
	in.Run.Replay.Rules[1].CannotBeJudged = missing
	// It fired before the injection: still anywhere in the recording.
	add(&in.Run, "a", labels("alertname=Fired"), "-5m firing", "-4m inactive")
	in.Run.Replay.Rules[2].CannotBeJudged = missing
	// It fired too, but looks back: the missing metric does not get it judged.
	both := []result.Reason{missing[0], {Kind: "look_back", Text: "looks back 24h5m"}}
	add(&in.Run, "d", labels("alertname=Both"), "-5m firing")
	in.Run.Replay.Rules[3].CannotBeJudged = both
	got := score.Score(in)
	equal(t, "cannot_be_judged", got.CannotBeJudged, []result.Unjudged{
		{Rule: "b", Alert: "NeverFired", Why: missing},
		{Rule: "c", Alert: "Daily", Fired: true, Why: []result.Reason{{Kind: "look_back", Text: "looks back 24h5m"}}},
		{Rule: "d", Alert: "Both", Fired: true, Why: both},
	})
	equal(t, "notes", got.Notes, []string{"rule a (Fired) needs a missing metric but fired, so it is judged"})
	equal(t, "quiet_used", slices.IsSorted(got.QuietUsed), true)
}
