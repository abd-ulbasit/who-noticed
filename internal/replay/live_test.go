package replay

// A made-up "live" Prometheus: its rule code, run over the data under a path as
// the operator gives it, writing into the same database. So the tests have live
// ALERTS series with known rules, without a cluster.

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/rulefmt"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/rules"
	"github.com/prometheus/prometheus/tsdb"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// ranSet is a set that runs live: two files, two intervals, a recording rule.
var ranSet = map[string]string{
	"a.yaml": `groups:
- name: writes
  labels:
    team: one
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: NoneUp
    expr: job:up:sum == 0
    for: 1m
- name: each
  rules:
  - alert: Down
    expr: up == 0
    for: 2m
    labels:
      severity: critical
  - alert: Kept
    expr: up == 0
    keep_firing_for: 90s
`,
	"b.yaml": `groups:
- name: slow
  interval: 1m
  rules:
  - alert: SlowDown
    expr: up == 0
`,
}

// livePath is how the operator names the file of a rule file.
func livePath(file string) string {
	return "/etc/prometheus/rules/rulefiles-0/monitoring-" + strings.TrimSuffix(file, ".yaml") + "-1f8a.yaml"
}

func parsed(t *testing.T, text string) []rulefmt.RuleGroup {
	t.Helper()
	groups, errs := rulefmt.Parse([]byte(text), false, model.UTF8Validation, parser.NewParser(parser.Options{}), noLog)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	return groups.Groups
}

// asRan is what /api/v1/rules says of the files when Prometheus runs them.
func asRan(t *testing.T, files map[string]string) recording.Rules {
	t.Helper()
	var live recording.Rules
	for file, text := range files {
		for _, g := range parsed(t, text) {
			group := recording.Group{File: livePath(file), Name: g.Name, Interval: 30, Limit: g.Limit, Rules: []recording.Rule{}}
			if g.Interval != 0 {
				group.Interval = time.Duration(g.Interval).Seconds()
			}
			for _, r := range g.Rules {
				expr, err := parser.NewParser(parser.Options{}).ParseExpr(r.Expr)
				if err != nil {
					t.Fatal(err)
				}
				rule := recording.Rule{Kind: "alerting", Name: r.Alert, Query: expr.String(),
					Duration: time.Duration(r.For).Seconds(), KeepFiringFor: time.Duration(r.KeepFiringFor).Seconds(),
					Labels: rules.FromMaps(g.Labels, r.Labels).Map()}
				if r.Record != "" {
					rule.Kind, rule.Name = "recording", r.Record
				}
				group.Rules = append(group.Rules, rule)
			}
			live.Groups = append(live.Groups, group)
		}
	}
	return live
}

// runLive gives a recording of 30 minutes in which Prometheus ran the files.
func runLive(t *testing.T, series samples, files map[string]string) string {
	t.Helper()
	db, err := tsdb.Open(t.TempDir(), slog.New(slog.DiscardHandler), nil, tsdb.DefaultOptions(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := db.Appender(context.Background())
	for at := time.Duration(0); at <= 30*minute; at += 30 * time.Second {
		for name, value := range series {
			l, err := parser.NewParser(parser.Options{}).ParseMetric(name)
			if err != nil {
				t.Fatal(err)
			}
			if v, there := value(at); there {
				if _, err := app.Append(0, l, start.Add(at).UnixMilli(), v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := app.Commit(); err != nil {
		t.Fatal(err)
	}
	p := parser.NewParser(parser.Options{})
	options := &rules.ManagerOptions{
		QueryFunc:  rules.EngineQueryFunc(newEngine(p, 30*time.Second), db),
		NotifyFunc: func(context.Context, string, ...*rules.Alert) {}, Context: context.Background(),
		AppendableV2: db, Queryable: db, Logger: noLog, ExternalURL: &url.URL{}, Metrics: rules.NewGroupMetrics(nil),
	}
	for file, text := range files {
		for _, g := range parsed(t, text) {
			var list []rules.Rule
			for _, r := range g.Rules {
				expr, err := p.ParseExpr(r.Expr)
				if err != nil {
					t.Fatal(err)
				}
				both := rules.FromMaps(g.Labels, r.Labels)
				if r.Record != "" {
					list = append(list, rules.NewRecordingRule(r.Record, expr, both))
					continue
				}
				list = append(list, rules.NewAlertingRule(r.Alert, expr, time.Duration(r.For), time.Duration(r.KeepFiringFor),
					both, labels.EmptyLabels(), labels.EmptyLabels(), "", true, noLog))
			}
			interval := 30 * time.Second
			if g.Interval != 0 {
				interval = time.Duration(g.Interval)
			}
			group := rules.NewGroup(rules.GroupOptions{Name: g.Name, File: livePath(file), Interval: interval, Rules: list, Opts: options})
			// Live Prometheus evaluates at a time in nanoseconds, and stores milliseconds.
			for at := group.EvalTimestamp(start.UnixNano()).Add(interval); !at.After(start.Add(30 * minute)); at = at.Add(interval) {
				group.Eval(context.Background(), at)
			}
		}
	}
	dir := t.TempDir()
	if err := db.Snapshot(dir, true); err != nil {
		t.Fatal(err)
	}
	return dir
}

// byLabels takes the rule away, which live alerts do not say, and sorts.
func byLabels(alerts []result.Alert) []result.Alert {
	out := slices.Clone(alerts)
	for i := range out {
		out[i].Rule = ""
	}
	slices.SortFunc(out, func(a, b result.Alert) int {
		return strings.Compare(labels.FromMap(a.Labels).String(), labels.FromMap(b.Labels).String())
	})
	return out
}

// noisy is up or down by chance, and another chance each 30 seconds.
func noisy(random *rand.Rand) func(time.Duration) (float64, bool) {
	values := make([]float64, 61)
	v := 1.0
	for i := range values {
		if random.IntN(5) == 0 {
			v = 1 - v
		}
		values[i] = v
	}
	return func(at time.Duration) (float64, bool) { return values[at/(30*time.Second)], true }
}

// The set that ran live, replayed, gives the alerts that were live, each change
// at the same millisecond.
func TestSameMomentsAsLive(t *testing.T) {
	const seed = 1
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	states := map[string]int{}
	for try := range 10 {
		series := samples{`up{job="s", i="1"}`: noisy(random), `up{job="s", i="2"}`: noisy(random), `up{job="t"}`: noisy(random)}
		o := options(t, runLive(t, series, ranSet), ranSet)
		o.Live = asRan(t, ranSet)

		replay := mustRun(t, o)
		live, err := LiveAlerts(context.Background(), o.TSDB, start, start.Add(30*minute))
		if err != nil {
			t.Fatal(err)
		}

		if !replay.RanLive {
			t.Fatal("ran live: false")
		}
		if got, want := byLabels(live), byLabels(replay.Alerts); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d, try %d: live\n%+v\nreplayed\n%+v", seed, try, got, want)
		}
		for _, alert := range live {
			for _, c := range alert.Changes {
				states[c.State]++
			}
		}
	}
	for _, state := range []string{"pending", "firing", "inactive"} {
		if states[state] < 10 {
			t.Errorf("only %d changes to %s, so little was compared", states[state], state)
		}
	}
}

func TestWhichSetRanLive(t *testing.T) {
	data := recorded(t, goesDown)
	edit := func(file, old, new string) map[string]string {
		changed := map[string]string{"a.yaml": ranSet["a.yaml"], "b.yaml": ranSet["b.yaml"]}
		if !strings.Contains(changed[file], old) {
			t.Fatalf("%q is not in %s", old, file)
		}
		changed[file] = strings.Replace(changed[file], old, new, 1)
		return changed
	}
	twice := func(name string) string {
		return "groups:\n- name: " + name + "\n  rules:\n  - alert: A\n    expr: up == 0\n"
	}
	for name, c := range map[string]struct {
		set     map[string]string
		live    map[string]string // nil: ranSet ran
		ranLive bool
		refused string
	}{
		"the set that ran":         {set: ranSet, ranLive: true},
		"a part of what ran":       {set: map[string]string{"b.yaml": ranSet["b.yaml"]}},
		"all but one that ran":     {set: map[string]string{"a.yaml": ranSet["a.yaml"]}},
		"a limit that ran":         {set: edit("b.yaml", "interval: 1m", "interval: 1m\n  limit: 1"), live: edit("b.yaml", "interval: 1m", "interval: 1m\n  limit: 1"), ranLive: true},
		"a limit that did not run": {set: edit("b.yaml", "interval: 1m", "interval: 1m\n  limit: 1"), refused: "limit 1, 0 ran"},
		"without the limit":        {set: ranSet, live: edit("b.yaml", "interval: 1m", "interval: 1m\n  limit: 1"), refused: "limit 0, 1 ran"},
		"a query offset":           {set: edit("b.yaml", "interval: 1m", "interval: 1m\n  query_offset: 1m"), refused: "query_offset"},
		"a query offset of zero":   {set: edit("b.yaml", "interval: 1m", "interval: 1m\n  query_offset: 0s"), ranLive: true},
		"other layout, same query": {set: edit("a.yaml", "expr: sum by (job) (up)", "expr: |-\n      sum(up)   by(job) # all"), ranLive: true},
		"the default interval":     {set: edit("b.yaml", "interval: 1m", "interval: 60s"), ranLive: true},
		"a group that did not run": {set: edit("b.yaml", "name: slow", "name: other")},
		"other expression":         {set: edit("a.yaml", "expr: up == 0", "expr: up < 1"), refused: `rule 0 ("Down"): another expression`},
		"other recording":          {set: edit("a.yaml", "sum by (job)", "max by (job)"), refused: `rule 0 ("job:up:sum"): another expression`},
		"other for":                {set: edit("a.yaml", "for: 2m", "for: 3m"), refused: "another for"},
		"other keep_firing_for":    {set: edit("a.yaml", "keep_firing_for: 90s", "keep_firing_for: 2m"), refused: "another for or keep_firing_for"},
		"other rule label":         {set: edit("a.yaml", "severity: critical", "severity: warning"), refused: "other labels"},
		"other group label":        {set: edit("a.yaml", "team: one", "team: two"), refused: "other labels"},
		"other name":               {set: edit("a.yaml", "alert: Down", "alert: Gone"), refused: `rule 0 is alerting "Gone"`},
		"recording made an alert":  {set: edit("a.yaml", "record: job:up:sum", "alert: Sum"), refused: `rule 0 is alerting "Sum"`},
		"the same name, recording": {set: edit("a.yaml", "record: job:up:sum", "alert: job:up:sum"), refused: `rule 0 is alerting "job:up:sum", recording`},
		"a rule less":              {set: edit("b.yaml", "  - alert: SlowDown\n    expr: up == 0\n", "  - alert: SlowDown\n    expr: up == 0\n  - alert: More\n    expr: up == 0\n"), refused: "2 rules, 1 ran"},
		"other interval":           {set: edit("b.yaml", "interval: 1m", "interval: 2m"), refused: "interval 2m0s"},
		"two of a name in the set": {set: map[string]string{"b.yaml": ranSet["b.yaml"], "c.yaml": ranSet["b.yaml"]}, refused: `two groups are named "slow"`},
		"two of a name that ran":   {set: map[string]string{"a.yaml": twice("g")}, live: map[string]string{"a.yaml": twice("g"), "b.yaml": twice("g")}, refused: `two groups are named "g"`},
		"two of a name, did not":   {set: map[string]string{"a.yaml": twice("g"), "b.yaml": twice("g")}},
	} {
		t.Run(name, func(t *testing.T) {
			o := options(t, data, c.set)
			o.Live = asRan(t, ranSet)
			if c.live != nil {
				o.Live = asRan(t, c.live)
			}
			replay, err := Run(context.Background(), o)
			if c.refused != "" {
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Fatalf("error %v, want one with %q", err, c.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if replay.RanLive != c.ranLive {
				t.Errorf("ran live %t, want %t", replay.RanLive, c.ranLive)
			}
		})
	}
}

// The moments come from the path that Prometheus had the group in, when the set
// ran live, and else from the set's name and the file's. Ids keep the file name.
func TestPathDecidesTheMoments(t *testing.T) {
	offset := func(file, group string) time.Duration {
		hash := labels.FromStrings("name", group, "file", file).Hash()
		return time.Duration(hash % uint64(time.Minute)).Truncate(time.Millisecond)
	}
	data := recorded(t, goesDown)
	for _, c := range []struct {
		live recording.Rules
		file string
	}{
		{asRan(t, ranSet), livePath("b.yaml")},
		{liveWrote(), "made-up/b.yaml"},
	} {
		o := options(t, data, map[string]string{"b.yaml": ranSet["b.yaml"]})
		o.Live = c.live

		replay := mustRun(t, o)

		at := replay.Alerts[0].Changes[0].At
		if got, want := at.Sub(at.Truncate(time.Minute)), offset(c.file, "slow"); got != want {
			t.Errorf("%s: %v after a whole minute, want %v", c.file, got, want)
		}
		if replay.Alerts[0].Rule != "b.yaml/slow/0" {
			t.Errorf("rule %q", replay.Alerts[0].Rule)
		}
	}
	if offset(livePath("b.yaml"), "slow") == offset("made-up/b.yaml", "slow") {
		t.Fatal("both paths give the same moments, so the test shows nothing")
	}
}

// Kept so that the made-up live Prometheus is known to write what a real one does.
func TestMadeUpLiveWritesAlerts(t *testing.T) {
	dir := runLive(t, goesDown, ranSet)
	entries, err := os.ReadDir(filepath.Join(dir))
	if err != nil || len(entries) == 0 {
		t.Fatal(err)
	}
	live, err := LiveAlerts(context.Background(), dir, start, start.Add(30*minute))
	if err != nil || len(live) != 4 {
		t.Errorf("%d live alerts, error %v, want 4", len(live), err)
	}
}
