package replay

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/value"
	"github.com/prometheus/prometheus/rules"
	"github.com/prometheus/prometheus/storage"
	"github.com/prometheus/prometheus/tsdb/chunkenc"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// series is the samples of one series, the markers that end it included.
type series struct {
	labels labels.Labels
	at     []int64 // milliseconds
	values []float64
}

// read gives the series that match, with their samples from from to to.
func read(ctx context.Context, data storage.Queryable, from, to time.Time, matchers ...*labels.Matcher) (all []series, err error) {
	q, err := data.Querier(from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, q.Close()) }()
	found := q.Select(ctx, true, nil, matchers...)
	for found.Next() {
		// Copied, because the labels point into a block that is closed later.
		s := series{labels: found.At().Labels().Copy()}
		samples := found.At().Iterator(nil)
		for kind := samples.Next(); kind != chunkenc.ValNone; kind = samples.Next() {
			at, v := samples.At()
			s.at, s.values = append(s.at, at), append(s.values, v)
		}
		if err := samples.Err(); err != nil {
			return nil, err
		}
		all = append(all, s)
	}
	return all, found.Err()
}

// liveStates are the states that Prometheus writes into ALERTS. Of two states at
// one moment the higher one holds.
var liveStates = map[string]rules.AlertState{
	rules.StatePending.String(): rules.StatePending,
	rules.StateFiring.String():  rules.StateFiring,
}

// moments is one label set and its state at every moment that says one.
type moments struct {
	labels map[string]string
	states map[int64]rules.AlertState
}

// LiveAlerts gives what the running Prometheus wrote into ALERTS from from to to:
// one alert for each set of labels, with every change of its state. Live alerts
// do not say which rule made them.
func LiveAlerts(ctx context.Context, dir string, from, to time.Time) ([]result.Alert, error) {
	d, done, err := openAsRecorded(dir)
	if err != nil {
		return nil, err
	}
	defer done()
	all, err := read(ctx, d.with(), from, to, labels.MustNewMatcher(labels.MatchEqual, labels.MetricName, "ALERTS"))
	if err != nil {
		return nil, fmt.Errorf("read the live alerts in %s: %w", dir, err)
	}
	found := map[string]moments{}
	// There is a series for each state of an alert.
	for _, s := range all {
		state, ok := liveStates[s.labels.Get("alertstate")]
		if !ok {
			return nil, fmt.Errorf("read the live alerts in %s: series %s has no known alertstate", dir, s.labels)
		}
		own := labels.NewBuilder(s.labels).Del(labels.MetricName, "alertstate").Labels()
		alert, ok := found[own.String()]
		if !ok {
			alert = moments{own.Map(), map[int64]rules.AlertState{}}
			found[own.String()] = alert
		}
		for i, at := range s.at {
			now := state
			if value.IsStaleNaN(s.values[i]) {
				now = rules.StateInactive
			}
			// Where pending ends and firing starts, both say so at the same time.
			alert.states[at] = max(alert.states[at], now)
		}
	}
	return liveChanges(found), nil
}

// liveChanges gives the alerts in the order of their labels, each with the
// moments at which its state changed.
func liveChanges(found map[string]moments) []result.Alert {
	alerts := []result.Alert{}
	for _, key := range slices.Sorted(maps.Keys(found)) {
		alert := result.Alert{Labels: found[key].labels}
		for _, at := range slices.Sorted(maps.Keys(found[key].states)) {
			state := found[key].states[at]
			// An end without a start says nothing: the range begins at it.
			if state == rules.StateInactive && len(alert.Changes) == 0 {
				continue
			}
			change(&alert, time.UnixMilli(at).UTC(), state.String())
		}
		if len(alert.Changes) > 0 {
			alerts = append(alerts, alert)
		}
	}
	return alerts
}
