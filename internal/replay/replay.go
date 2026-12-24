// Package replay runs a rule set over the data of a recording, with Prometheus's
// own rule code, and says which alerts it would have given. It exists so that any
// rule set can be tried on an outage with no cluster. If it were wrong, for
// example if it saw what the rules that ran live had written, a rule set would be
// scored for alerts it did not give, or for a silence that was not its own.
//
// It also reads from a recording what the run itself said: the alerts that were
// live, and how busy the machine was. If those were wrong, a run would be scored
// that should not be, or thrown away without reason.
//
// Recording puts both together for one recording, with what judgeable and agree
// say. If it gave them the wrong names or times, a rule would be excused, or a run
// believed, without reason.
package replay

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/rules"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// library is the version of the Prometheus module in go.mod.
const library = "v0.317.0"

// noLog: nothing is logged. That a rule failed is said in the output, beside the
// alert rules it silences.
var noLog = slog.New(slog.DiscardHandler)

// Options say what to replay.
type Options struct {
	TSDB     string // folder with the blocks of the snapshot
	RulesDir string
	SetName  string
	Live     recording.Rules // the rules that ran live: what they wrote is hidden, see also livePaths
	Interval time.Duration   // of a group that names none, and of a subquery without a step
	Strict   bool            // a rule that fails in any evaluation is an error, not a note
}

// Run replays a rule set over a recording. It fills all of the output but what
// only the caller knows: the recording's id and manifest, what cannot be judged,
// the load and the agreement with the live alerts.
func Run(ctx context.Context, o Options) (result.Replay, error) {
	set, err := ReadSet(o.RulesDir)
	if err != nil {
		return result.Replay{}, err
	}
	replay, err := replaySet(ctx, o, set)
	if err != nil {
		return result.Replay{}, fmt.Errorf("replay set %s over %s: %w", o.SetName, o.TSDB, err)
	}
	return replay, nil
}

func replaySet(ctx context.Context, o Options, set Set) (result.Replay, error) {
	var none result.Replay
	if o.Interval <= 0 {
		return none, fmt.Errorf("evaluation interval %v", o.Interval)
	}
	scratch, err := os.MkdirTemp("", "noticed-replay-*")
	if err != nil {
		return none, err
	}
	defer os.RemoveAll(scratch)
	data, err := openData(o.TSDB, scratch, o.Live)
	if err != nil {
		return none, err
	}
	defer data.close()
	own, err := openOwn(filepath.Join(scratch, "own"))
	if err != nil {
		return none, err
	}
	defer own.Close()

	queryable := data.with(own)
	p := parser.NewParser(parser.Options{})
	options := &rules.ManagerOptions{
		QueryFunc:    rules.EngineQueryFunc(newEngine(p, o.Interval), queryable),
		NotifyFunc:   func(context.Context, string, ...*rules.Alert) {},
		Context:      ctx,
		AppendableV2: own,
		Queryable:    queryable,
		Logger:       noLog,
		ExternalURL:  &url.URL{},
		Metrics:      rules.NewGroupMetrics(nil),
	}
	paths, err := livePaths(set, o.Live, p, o.Interval)
	if err != nil {
		return none, err
	}
	groups, err := newGroups(set, o, paths, p, options)
	if err != nil {
		return none, err
	}
	replay := result.Replay{
		Format: 1, Set: result.Set{Name: o.SetName, SHA256: set.SHA256}, RanLive: ranLive(paths, o.Live),
		PrometheusLibrary: library, From: data.from, To: data.to, Rules: slices.Clone(set.alerts),
	}
	seen, ran, err := evaluate(ctx, groups, data.from, data.to)
	if err == nil && o.Strict {
		err = firstFailed(set.Rules, ran)
	}
	if err != nil {
		return none, err
	}
	for i := range replay.Rules {
		row := &replay.Rules[i]
		t := ran[row.ID]
		row.Evaluations, row.Failures, row.LastError = t.evaluations, t.failures, t.lastError
	}
	replay.Alerts = seen.alerts(replay.Rules)
	if err := addNotes(ctx, replay.Rules, set.Rules, ran, p, queryable, data.from, data.to); err != nil {
		return none, err
	}
	return replay, nil
}

// firstFailed names the first rule of the set that failed, a recording rule too. It would look like a
// rule that stayed quiet.
func firstFailed(set []result.SetRule, ran map[string]tally) error {
	for _, rule := range set {
		if t := ran[rule.ID]; t.failures > 0 {
			return fmt.Errorf("rule %s (%s) failed in %d of %d evaluations, the last time: %s",
				rule.ID, rule.Expr, t.failures, t.evaluations, t.lastError)
		}
	}
	return nil
}

// newEngine is a query engine set as Prometheus sets its own.
func newEngine(p parser.Parser, interval time.Duration) *promql.Engine {
	return promql.NewEngine(promql.EngineOpts{
		MaxSamples: 50_000_000, Timeout: 2 * time.Minute, LookbackDelta: 5 * time.Minute,
		NoStepSubqueryIntervalFn: func(int64) int64 { return interval.Milliseconds() },
		Parser:                   p, EnableAtModifier: true, EnableNegativeOffset: true,
	})
}

// group is one rule group as Prometheus runs it, and the file it is from.
type group struct {
	*rules.Group
	file string
}

// interval is how often the group is evaluated.
func (g setGroup) interval(unnamed time.Duration) time.Duration {
	if g.Interval != 0 {
		return time.Duration(g.Interval)
	}
	return unnamed
}

// newGroups makes the groups of the set as Prometheus would. paths has, by group
// name, the live file of each group, if the set ran live.
func newGroups(set Set, o Options, paths map[string]string, p parser.Parser, options *rules.ManagerOptions) ([]group, error) {
	var groups []group
	for _, g := range set.groups {
		var list []rules.Rule
		for _, r := range g.Rules {
			expr, err := p.ParseExpr(r.Expr)
			if err != nil {
				return nil, fmt.Errorf("parse %q of group %s: %w", r.Expr, g.Name, err)
			}
			both := rules.FromMaps(g.Labels, r.Labels)
			if r.Record != "" {
				list = append(list, rules.NewRecordingRule(r.Record, expr, both))
				continue
			}
			// true: there is no state to restore. Until Prometheus takes a rule
			// as restored, it writes no ALERTS series for it.
			list = append(list, rules.NewAlertingRule(r.Alert, expr, time.Duration(r.For), time.Duration(r.KeepFiringFor),
				both, labels.EmptyLabels(), labels.EmptyLabels(), "", true, noLog))
		}
		// This path, the group's name and its interval decide the moments of the
		// evaluations. Rule ids keep the set's own file name.
		path, ran := paths[g.Name]
		if !ran {
			path = o.SetName + "/" + g.file
		}
		groups = append(groups, group{file: g.file, Group: rules.NewGroup(rules.GroupOptions{
			Name: g.Name, File: path, Interval: g.interval(o.Interval), Limit: g.Limit,
			QueryOffset: (*time.Duration)(g.QueryOffset), Rules: list, Opts: options,
		})})
	}
	return groups, nil
}

// evaluation is one turn of one group.
type evaluation struct {
	at time.Time
	group
}

// schedule gives every evaluation of every group over the data, in time order.
func schedule(groups []group, from, to time.Time) []evaluation {
	var all []evaluation
	for _, g := range groups {
		// Cut to milliseconds, as the times that live Prometheus writes are.
		at := g.EvalTimestamp(from.UnixNano()).Add(g.Interval()).Truncate(time.Millisecond)
		for ; !at.After(to); at = at.Add(g.Interval()) {
			all = append(all, evaluation{at, g})
		}
	}
	slices.SortStableFunc(all, func(a, b evaluation) int { return a.at.Compare(b.at) })
	return all
}

// tally is how one rule of the set did, alert or recording.
type tally struct {
	evaluations, failures int
	lastError             string
}

// evaluate runs the groups over the data. It gives the changes of every alert,
// and how each rule did, by its id.
func evaluate(ctx context.Context, groups []group, from, to time.Time) (history, map[string]tally, error) {
	seen, ran := history{}, map[string]tally{}
	for _, e := range schedule(groups, from, to) {
		e.Eval(ctx, e.at)
		if err := ctx.Err(); err != nil {
			return nil, nil, fmt.Errorf("stopped while evaluating: %w", err)
		}
		for i, r := range e.Rules() {
			id := ruleID(e.file, e.Name(), i)
			t := ran[id]
			t.evaluations++
			if err := r.LastError(); err != nil {
				t.failures++
				t.lastError = err.Error()
			}
			ran[id] = t
			if alerting, ok := r.(*rules.AlertingRule); ok {
				seen.look(id, e.at, alerting)
			}
		}
	}
	return seen, ran, nil
}
