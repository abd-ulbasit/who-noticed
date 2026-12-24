package replay

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

const down = `groups:
- name: a
  labels:
    team: one
  rules:
  - alert: Down
    expr: up == 0
    for: 10m
    labels:
      severity: critical
`

var goesDown = samples{`up{job="s"}`: between(5*minute, 20*minute, 0, 1)}

func TestRun(t *testing.T) {
	replay := run(t, recorded(t, goesDown), down)

	expect(t, replay, "Down", "pending@5m0s firing@15m0s inactive@20m0s")
	if len(replay.Alerts) != 1 || replay.Alerts[0].Rule != "a.yaml/a/0" {
		t.Fatalf("alerts %+v", replay.Alerts)
	}
	labelsWanted := map[string]string{"alertname": "Down", "job": "s", "severity": "critical", "team": "one"}
	if got := replay.Alerts[0].Labels; !reflect.DeepEqual(got, labelsWanted) {
		t.Errorf("labels %v, want %v", got, labelsWanted)
	}
	// 30 minutes, every 30 seconds, from the first slot after the first sample.
	rule := result.Rule{ID: "a.yaml/a/0", Alert: "Down", Expr: "up == 0", Severity: "critical", ForSeconds: 600,
		Evaluations: 60, CannotBeJudged: []result.Reason{}, Notes: []string{}}
	if !reflect.DeepEqual(replay.Rules, []result.Rule{rule}) {
		t.Errorf("rules %+v\nwant %+v", replay.Rules, rule)
	}
	if replay.Format != 1 || replay.Set.Name != "made-up" || len(replay.Set.SHA256) != 64 || replay.RanLive {
		t.Errorf("format %d, set %+v, ran live %t", replay.Format, replay.Set, replay.RanLive)
	}
	if !replay.From.Equal(start) || !replay.To.Equal(start.Add(30*minute)) {
		t.Errorf("from %v to %v", replay.From, replay.To)
	}
}

// Live Prometheus gives each group its own moments, from the group's name and
// file, and writes them in milliseconds.
func TestEvaluationTimes(t *testing.T) {
	replay := run(t, recorded(t, goesDown), down)

	hash := labels.FromStrings("name", "a", "file", "made-up/a.yaml").Hash()
	offset := time.Duration(hash % uint64(30*time.Second)).Truncate(time.Millisecond)
	for _, change := range replay.Alerts[0].Changes {
		if got := change.At.Sub(change.At.Truncate(30 * time.Second)); got != offset {
			t.Errorf("%s at %v: %v after a whole 30s, want %v", change.State, change.At, got, offset)
		}
	}
}

func TestSeriesThatEnds(t *testing.T) {
	gone := func(at time.Duration) (float64, bool) { return 1, at <= 10*minute }
	replay := run(t, recorded(t, samples{`up{job="s"}`: gone, "other": always(1)}), `groups:
- name: a
  rules:
  - alert: Absent
    expr: absent(up{job="s"})
`)
	// Prometheus still sees a sample for 5 minutes, when nothing marks its end.
	expect(t, replay, "Absent", "firing@15m0s")
}

func TestRecordingRuleOfTheSet(t *testing.T) {
	replay := run(t, recorded(t, goesDown), `groups:
- name: a
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: NoneUp
    expr: job:up:sum == 0
  - alert: Fired
    expr: ALERTS{alertname="NoneUp", alertstate="firing"}
`)
	expect(t, replay, "NoneUp", "firing@5m0s inactive@20m0s")
	// The alerts of the replay itself can be read, by rules further down.
	expect(t, replay, "Fired", "firing@5m0s inactive@20m0s")
}

func TestIntervals(t *testing.T) {
	replay := run(t, recorded(t, goesDown), `groups:
- name: a
  rules:
  - alert: Often
    expr: up == 0
- name: b
  interval: 1m
  rules:
  - alert: Seldom
    expr: up == 0
  - alert: Steps
    expr: count_over_time(vector(1)[10m:]) == 20
`)
	expect(t, replay, "Often", "firing@5m0s inactive@20m0s")
	if got := changes(replay, "Seldom", minute); got != "firing@5m0s inactive@20m0s" {
		t.Errorf("Seldom: %q", got)
	}
	if got := []int{replay.Rules[0].Evaluations, replay.Rules[1].Evaluations}; !reflect.DeepEqual(got, []int{60, 30}) {
		t.Errorf("evaluations %v, want [60 30]", got)
	}
	// A subquery without a step takes the evaluation interval, 30s, not the
	// group's: 20 steps in 10 minutes.
	if got := changes(replay, "Steps", minute); !strings.HasPrefix(got, "firing@0s") {
		t.Errorf("Steps: %q", got)
	}
}

func TestPendingAndKeepFiringFor(t *testing.T) {
	replay := run(t, recorded(t, goesDown), `groups:
- name: a
  rules:
  - alert: TooShort
    expr: up == 0
    for: 20m
  - alert: Kept
    expr: up == 0
    keep_firing_for: 5m
`)
	expect(t, replay, "TooShort", "pending@5m0s inactive@20m0s")
	expect(t, replay, "Kept", "firing@5m0s inactive@25m0s")
}

// A snapshot has more than one block: the older data and the newest.
func TestTwoBlocks(t *testing.T) {
	data := record(t, t.TempDir(), 0, 10*minute, samples{`up{job="s"}`: goesDown[`up{job="s"}`], "early": always(1)})
	record(t, data, 10*minute+30*time.Second, 30*minute, samples{`up{job="s"}`: goesDown[`up{job="s"}`], "late": always(1)})

	replay := run(t, data, down)

	expect(t, replay, "Down", "pending@5m0s firing@15m0s inactive@20m0s")
	if !replay.From.Equal(start) || !replay.To.Equal(start.Add(30*minute)) {
		t.Errorf("from %v to %v", replay.From, replay.To)
	}
	// A metric of any block counts, and each name is given once.
	names, err := MetricNames(context.Background(), data, liveWrote())
	if want := []string{"early", "late", "up"}; err != nil || !reflect.DeepEqual(names, want) {
		t.Errorf("metric names %v, error %v, want %v", names, err, want)
	}
}

// Rules may ask for a fixed moment, or look ahead with a negative offset. Both
// are on in Prometheus, and have to be on here.
func TestAtModifierAndNegativeOffset(t *testing.T) {
	at := start.Add(10 * minute).Unix() // while up is 0
	replay := run(t, recorded(t, goesDown), fmt.Sprintf(`groups:
- name: a
  rules:
  - alert: FixedMoment
    expr: up @ %d == 0
  - alert: LooksAhead
    expr: up offset -1m == 0
`, at))

	expect(t, replay, "FixedMoment", "firing@0s")
	expect(t, replay, "LooksAhead", "firing@4m0s inactive@19m0s")
}

// What the live rules recorded must not be seen: the replay would agree with
// itself, and a set without its own recording rule would be given one.
func TestLiveRecordingsAreHidden(t *testing.T) {
	data := recorded(t, samples{`up{job="s"}`: always(1), `job:up:sum{job="s"}`: always(5), `live:only`: always(1)})
	o := options(t, data, map[string]string{"a.yaml": `groups:
- name: a
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: LiveAnswer
    expr: job:up:sum == 5
  - alert: ReadsLiveRecord
    expr: live:only == 1
  - alert: ReadsLiveRecordByPattern
    expr: '{__name__=~"live:.+"} == 1'
  - alert: OwnAnswer
    expr: job:up:sum == 1
`})
	o.Live = liveWrote("job:up:sum", "live:only")

	replay := mustRun(t, o)

	expect(t, replay, "LiveAnswer", "")
	expect(t, replay, "ReadsLiveRecord", "")
	expect(t, replay, "ReadsLiveRecordByPattern", "")
	expect(t, replay, "OwnAnswer", "firing@0s")

	names, err := MetricNames(context.Background(), data, o.Live)
	if err != nil || !reflect.DeepEqual(names, []string{"up"}) {
		t.Errorf("metric names %v, error %v, want only up", names, err)
	}
}

// The same for the alerts that were live.
func TestLiveAlertsAreHidden(t *testing.T) {
	data := recorded(t, samples{
		`up{job="s"}`: always(1),
		`ALERTS{alertname="Ghost", alertstate="firing"}`: always(1),
		`ALERTS_FOR_STATE{alertname="Ghost"}`:            always(1),
	})

	replay := run(t, data, `groups:
- name: a
  rules:
  - alert: ReadsLiveAlert
    expr: ALERTS{alertname="Ghost"}
  - alert: ReadsLiveAlertState
    expr: ALERTS_FOR_STATE{alertname="Ghost"}
`)

	expect(t, replay, "ReadsLiveAlert", "")
	expect(t, replay, "ReadsLiveAlertState", "")
}

func TestFailingRule(t *testing.T) {
	replay := run(t, recorded(t, samples{`up{job="s", i="1"}`: always(1), `up{job="s", i="2"}`: between(0, 10*minute, 1, 1), `x{job="s"}`: always(1)}), `groups:
- name: a
  rules:
  - alert: Broken
    expr: x + on (job) up
`)
	rule := replay.Rules[0]
	if rule.Failures != 60 || !strings.Contains(rule.LastError, "many-to-") {
		t.Errorf("%d failures, last error %q", rule.Failures, rule.LastError)
	}
	if want := []string{"failed in 60 of 60 evaluations"}; !reflect.DeepEqual(rule.Notes, want) {
		t.Errorf("notes %q, want %q", rule.Notes, want)
	}
}

// With Strict, a rule that fails ends the replay, a recording rule too. Without it, the rule looks
// like one that stayed quiet.
func TestStrict(t *testing.T) {
	// A second series of up makes the rule fail, for as long as it is seen. A series that is there for a
	// while, as in an outage, makes the rule fail in a part of the evaluations only.
	for count, second := range map[string]func(time.Duration) (float64, bool){
		"60 of 60": always(1), "19 of 60": during(0, 5*minute),
	} {
		data := recorded(t, samples{`up{job="s", i="1"}`: always(1), `up{job="s", i="2"}`: second, `x{job="s"}`: always(1)})
		fails := "rule a.yaml/a/1 (x + on (job) up) failed in " + count + " evaluations"
		for rule, want := range map[string]string{
			"alert: Broken\n    expr: x + on (job) up":  fails,
			"record: broken\n    expr: x + on (job) up": fails,
			"alert: Fine\n    expr: up == 0":            "",
		} {
			o := options(t, data, map[string]string{"a.yaml": "groups:\n- name: a\n  rules:\n" +
				"  - alert: Works\n    expr: x == 0\n  - " + rule + "\n"})
			o.Strict = true

			_, err := Run(context.Background(), o)

			if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
				t.Errorf("%q: error %v, want %q", rule, err, want)
			}
		}
	}
}

// What a group may set for its rules, as Prometheus takes it.
func TestGroupSettings(t *testing.T) {
	data := recorded(t, samples{`up{job="s"}`: between(5*minute, 20*minute, 0, 1), `up{job="t"}`: always(1)})

	replay := run(t, data, `groups:
- name: late
  query_offset: 5m
  labels:
    severity: warning
  rules:
  - alert: Late
    expr: up == 0
    labels:
      severity: critical
- name: limited
  limit: 1
  labels:
    severity: info
  rules:
  - alert: TooMany
    expr: up >= 0
`)

	expect(t, replay, "Late", "firing@10m0s inactive@25m0s")
	// The rule's own label wins over the group's.
	if got := replay.Rules[0].Severity; got != "critical" || replay.Alerts[0].Labels["severity"] != "critical" {
		t.Errorf("severity %q, alert %v", got, replay.Alerts[0].Labels)
	}
	if got := replay.Rules[1].Severity; got != "info" {
		t.Errorf("severity from the group %q, want info", got)
	}
	if rule := replay.Rules[1]; rule.Failures != 60 || !strings.Contains(rule.LastError, "limit of 1") {
		t.Errorf("%d failures, last error %q", rule.Failures, rule.LastError)
	}
}

// Often a rule asks for a job under a name this test bed does not use.
func TestNoteWhenNoSeriesMatches(t *testing.T) {
	replay := run(t, recorded(t, goesDown), `groups:
- name: a
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: Fires
    expr: vector(1)
  - alert: Notes
    expr: >-
      up{job="scheduler"} == 0 or rate(up{job=~"sched.*"}[5m] offset 1h) > 0 or up{job="scheduler"} == 1
      or job:up:sum{job="other"} == 0 or up{job="s"} == 7 or not_there{job="s"} == 0 or ALERTS{alertname="Never"}
      or ALERTS_FOR_STATE{alertname="Never"} or {job="nothing"}
`)
	want := []string{
		`no series matches up{job="scheduler"}`,
		`no series matches up{job=~"sched.*"}`,
		`no series matches job:up:sum{job="other"}`,
	}
	if !reflect.DeepEqual(replay.Rules[1].Notes, want) {
		t.Errorf("notes %q, want %q", replay.Rules[1].Notes, want)
	}
}

func TestAnyOrderOfGroups(t *testing.T) {
	files := map[string]string{"a.yaml": `groups:
- name: writes
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
- name: reads
  rules:
  - alert: NoneUp
    expr: job:up:sum == 0
  - alert: Down
    expr: up == 0
`, "b.yaml": `groups:
- name: chain
  interval: 1m
  rules:
  - alert: Fired
    expr: ALERTS{alertname=~"Down|NoneUp", alertstate="firing"}
`}
	series := samples{`up{job="s"}`: goesDown[`up{job="s"}`], `up{job="t"}`: between(9*minute, 12*minute, 0, 1),
		`up{job="u"}`: between(3*minute, 25*minute, 0, 1)}
	o := options(t, recorded(t, series), files)
	set, err := ReadSet(o.RulesDir)
	if err != nil {
		t.Fatal(err)
	}
	want := mustRun(t, o)

	const seed = 1
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	for try := range 20 {
		random.Shuffle(len(set.groups), func(i, j int) { set.groups[i], set.groups[j] = set.groups[j], set.groups[i] })
		got, err := replaySet(context.Background(), o, set)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d, try %d: %+v\nwant %+v", seed, try, got.Alerts, want.Alerts)
		}
	}
}

// Task 14 writes what Run gives, with the load it works out.
func TestCanBeWrittenAndReadAgain(t *testing.T) {
	replay := run(t, recorded(t, samples{`up{job="s"}`: always(1)}), down)
	replay.Load.Missing = []string{}
	var file bytes.Buffer
	if err := result.WriteJSON(&file, replay); err != nil {
		t.Fatal(err)
	}
	if _, err := result.ReadReplay(&file); err != nil {
		t.Error(err)
	}
}

// A recording is checked against its checksums, so nothing may appear in it.
func TestRecordingIsNotWrittenTo(t *testing.T) {
	data := recorded(t, goesDown)
	list := func() (files []string) {
		err := fs.WalkDir(os.DirFS(data), ".", func(path string, _ fs.DirEntry, err error) error {
			files = append(files, path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	before := list()

	run(t, data, down)

	if after := list(); !reflect.DeepEqual(after, before) {
		t.Errorf("files %v, before %v", after, before)
	}
}

func TestRunRefuses(t *testing.T) {
	good := options(t, recorded(t, goesDown), map[string]string{"a.yaml": down})
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for name, c := range map[string]struct {
		ctx    context.Context
		change func(*Options)
		want   string
	}{
		"no live rules":  {nil, func(o *Options) { o.Live.Groups = nil }, "live rules"},
		"no interval":    {nil, func(o *Options) { o.Interval = 0 }, "interval"},
		"no rule files":  {nil, func(o *Options) { o.RulesDir = t.TempDir() }, "no *.yaml file"},
		"no data":        {nil, func(o *Options) { o.TSDB = t.TempDir() }, "no blocks"},
		"no such folder": {nil, func(o *Options) { o.TSDB += "/none" }, "opening the db dir"},
		"told to stop":   {stopped, func(*Options) {}, "stopped while evaluating"},
	} {
		o, ctx := good, c.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		c.change(&o)
		if _, err := Run(ctx, o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one with %q", name, err, c.want)
		}
	}
	if _, err := MetricNames(context.Background(), t.TempDir(), liveWrote()); err == nil {
		t.Error("metric names of no data: no error")
	}
}

// The files say which Prometheus code made them.
func TestPrometheusLibrary(t *testing.T) {
	goMod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(goMod), "github.com/prometheus/prometheus "+library+"\n") {
		t.Errorf("go.mod does not require prometheus %s", library)
	}
	if got := run(t, recorded(t, goesDown), down).PrometheusLibrary; got != library {
		t.Errorf("library %q, want %q", got, library)
	}
}
