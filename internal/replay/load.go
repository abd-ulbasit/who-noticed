package replay

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/value"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/storage"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

const (
	loadWindow = 5 * time.Minute // the 5m in the names of two numbers
	loadStep   = 30 * time.Second
)

// Numbers says how busy the machine was from from to to, in the four numbers
// that specs/limits.yaml has limits for. It applies no limit. A number without
// data is 0 and is named in Missing. None of them looks at an alert.
func Numbers(ctx context.Context, dir string, from, to time.Time) (result.Load, error) {
	load := result.Load{Missing: []string{}}
	d, done, err := openAsRecorded(dir)
	if err != nil {
		return load, err
	}
	defer done()
	data := d.with()
	named := func(name string) *labels.Matcher {
		return labels.MustNewMatcher(labels.MatchEqual, labels.MetricName, name)
	}
	missed, err := read(ctx, data, from, to, named("prometheus_rule_group_iterations_missed_total"))
	if err != nil {
		return load, fmt.Errorf("read the missed evaluations in %s: %w", dir, err)
	}
	// Prometheus scraping itself. The job is named by the chart and bed/.
	self, err := read(ctx, data, from, to, named("up"),
		labels.MustNewMatcher(labels.MatchEqual, "job", "kps-kube-prometheus-stack-prometheus"))
	if err != nil {
		return load, fmt.Errorf("read the scrapes in %s: %w", dir, err)
	}
	waiting, waitingFound, err := largest(ctx, data, from, to,
		`max(rate(node_pressure_cpu_waiting_seconds_total[5m]))`)
	if err != nil {
		return load, fmt.Errorf("work out the CPU waiting in %s: %w", dir, err)
	}
	commit, commitFound, err := largest(ctx, data, from, to,
		`max(histogram_quantile(0.99, rate(etcd_disk_backend_commit_duration_seconds_bucket[5m])))`)
	if err != nil {
		return load, fmt.Errorf("work out etcd's commit time in %s: %w", dir, err)
	}
	put := func(name string, into *float64, number float64, found bool) {
		*into = number
		if !found {
			load.Missing = append(load.Missing, name)
		}
	}
	rise, riseFound := increase(missed)
	put("missed_evaluations", &load.MissedEvaluations, rise, riseFound)
	gap, gapFound := longestGap(self, from, to)
	put("self_scrape_gap_seconds", &load.SelfScrapeGapSeconds, gap, gapFound)
	put("cpu_waiting_5m", &load.CPUWaiting5m, waiting, waitingFound)
	put("etcd_commit_5m_seconds", &load.EtcdCommit5mSeconds, commit, commitFound)
	return load, nil
}

// increase is how much the counters rose, all together. A counter that falls
// started again from 0.
func increase(counters []series) (total float64, found bool) {
	for _, s := range counters {
		last := math.NaN()
		for _, v := range s.values {
			if value.IsStaleNaN(v) {
				continue
			}
			switch {
			case v < last:
				total += v
			case v > last: // never true for the first one, which is where it stood
				total += v - last
			}
			last, found = v, true
		}
	}
	return total, found
}

// longestGap is the longest time, in seconds, that one of the series went without
// a sample. The ends of the range count, so that a series which stops shows.
func longestGap(all []series, from, to time.Time) (longest float64, found bool) {
	for _, s := range all {
		last, scraped := from.UnixMilli(), false
		for i, at := range s.at {
			if value.IsStaleNaN(s.values[i]) {
				continue
			}
			longest = max(longest, float64(at-last)/1000)
			last, scraped = at, true
		}
		if scraped {
			longest, found = max(longest, float64(to.UnixMilli()-last)/1000), true
		}
	}
	return longest, found
}

// largest is the largest value that query has over any 5 minutes of the range,
// looked at every 30 seconds back from its end. A range under 5 minutes has one
// window, at its end. A window without a number is skipped.
func largest(ctx context.Context, data storage.Queryable, from, to time.Time, query string) (float64, bool, error) {
	start := to
	for start.Add(-loadStep).Sub(from) >= loadWindow {
		start = start.Add(-loadStep)
	}
	engine := newEngine(parser.NewParser(parser.Options{}), loadStep)
	q, err := engine.NewRangeQuery(ctx, data, nil, query, start, to, loadStep)
	if err != nil {
		return 0, false, err
	}
	defer q.Close()
	matrix, err := q.Exec(ctx).Matrix()
	if err != nil {
		return 0, false, err
	}
	most, found := 0.0, false
	for _, s := range matrix {
		for _, point := range s.Floats {
			if !math.IsNaN(point.F) {
				most, found = max(most, point.F), true
			}
		}
	}
	return most, found, nil
}
