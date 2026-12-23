package replay

// A made-up recording: minutes of data, written by the tests, with known answers.

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/tsdb"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// A time that is a whole number of every interval used here, so that the
// evaluation of a group at or just after minute x truncates to minute x.
var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

const minute = time.Minute

// samples has for each series its value at a time after start, if it has one.
type samples map[string]func(at time.Duration) (float64, bool)

func always(v float64) func(time.Duration) (float64, bool) {
	return func(time.Duration) (float64, bool) { return v, true }
}

// between is v from one time until just before another, and else otherwise.
func between(from, to time.Duration, v, otherwise float64) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) {
		if at >= from && at < to {
			return v, true
		}
		return otherwise, true
	}
}

// during is 1 from one time until just before another, and else has no sample.
func during(from, to time.Duration) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) { return 1, at >= from && at < to }
}

// record adds to dir a block with a sample every 30s from one time to another.
func record(t *testing.T, dir string, from, to time.Duration, series samples) string {
	t.Helper()
	db, err := tsdb.Open(t.TempDir(), slog.New(slog.DiscardHandler), nil, tsdb.DefaultOptions(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := db.Appender(context.Background())
	for at := from; at <= to; at += 30 * time.Second {
		for name, value := range series {
			labels, err := parser.NewParser(parser.Options{}).ParseMetric(name)
			if err != nil {
				t.Fatal(err)
			}
			if v, there := value(at); there {
				if _, err := app.Append(0, labels, start.Add(at).UnixMilli(), v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, err := range []error{app.Commit(), db.Snapshot(dir, true), db.Close()} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// recorded makes a recording of 30 minutes.
func recorded(t *testing.T, series samples) string {
	t.Helper()
	return record(t, t.TempDir(), 0, 30*minute, series)
}

// liveWrote is the rules of a live Prometheus that recorded these names.
func liveWrote(names ...string) recording.Rules {
	group := recording.Group{File: "/rules/live.yaml", Name: "live", Interval: 30}
	for _, name := range names {
		group.Rules = append(group.Rules, recording.Rule{Kind: "recording", Name: name, Query: "vector(1)"})
	}
	return recording.Rules{Groups: []recording.Group{group}}
}

func options(t *testing.T, data string, files map[string]string) Options {
	t.Helper()
	return Options{TSDB: data, RulesDir: writeSet(t, files), SetName: "made-up", Live: liveWrote(), Interval: 30 * time.Second}
}

func mustRun(t *testing.T, o Options) result.Replay {
	t.Helper()
	replay, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return replay
}

// run replays one rule file over data.
func run(t *testing.T, data, rules string) result.Replay {
	t.Helper()
	return mustRun(t, options(t, data, map[string]string{"a.yaml": rules}))
}

// changes gives the changes of every alert with this name, as "state@time", the
// time after start cut to the interval of its group.
func changes(replay result.Replay, name string, interval time.Duration) string {
	var alerts []string
	for _, alert := range replay.Alerts {
		if alert.Labels["alertname"] != name {
			continue
		}
		var states []string
		for _, change := range alert.Changes {
			states = append(states, change.State+"@"+change.At.Sub(start).Truncate(interval).String())
		}
		alerts = append(alerts, strings.Join(states, " "))
	}
	return strings.Join(alerts, "; ")
}

func expect(t *testing.T, replay result.Replay, name, want string) {
	t.Helper()
	if got := changes(replay, name, 30*time.Second); got != want {
		t.Errorf("%s: %q, want %q", name, got, want)
	}
}
