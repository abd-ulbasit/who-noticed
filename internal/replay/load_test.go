package replay

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/value"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

const prometheusUp = `up{job="kps-kube-prometheus-stack-prometheus"}`

// counter starts high, so that nothing of rate's guess about its start shows,
// and grows by perSecond at each time.
func counter(perSecond func(time.Duration) float64) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) {
		v := 1000.0
		for t := 30 * time.Second; t <= at; t += 30 * time.Second {
			v += 30 * perSecond(t)
		}
		return v, true
	}
}

// rateBetween is fast for samples after from, up to and at to, and else slow.
func rateBetween(from, to time.Duration, fast, slow float64) func(time.Duration) float64 {
	return func(at time.Duration) float64 {
		if at > from && at <= to {
			return fast
		}
		return slow
	}
}

// steps has the value of the last step that is not after the time.
func steps(values map[time.Duration]float64) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) {
		last, v := time.Duration(-1), 0.0
		for from, value := range values {
			if from <= at && from > last {
				last, v = from, value
			}
		}
		return v, true
	}
}

// etcd gives the buckets of a commit histogram: commits of at most 0.25s all the
// time, and slow ones, of 0.25s to 0.5s, between two times.
func etcd(fastPerSecond float64, from, to time.Duration, slowPerSecond float64) samples {
	fast := func(time.Duration) float64 { return fastPerSecond }
	slow := rateBetween(from, to, slowPerSecond, 0)
	both := func(at time.Duration) float64 { return fast(at) + slow(at) }
	const name = "etcd_disk_backend_commit_duration_seconds_bucket"
	return samples{
		name + `{le="0.25"}`: counter(fast),
		name + `{le="0.5"}`:  counter(both),
		name + `{le="+Inf"}`: counter(both),
	}
}

func merged(all ...samples) samples {
	out := samples{}
	for _, series := range all {
		for name, value := range series {
			out[name] = value
		}
	}
	return out
}

func numbers(t *testing.T, data string, from, to time.Duration) result.Load {
	t.Helper()
	load, err := Numbers(context.Background(), data, start.Add(from), start.Add(to))
	if err != nil {
		t.Fatal(err)
	}
	return load
}

func close6(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestNumbers(t *testing.T) {
	up := func(at time.Duration) (float64, bool) { // two scrapes missing after minute 20
		return 1, at != 20*minute+30*time.Second && at != 21*minute
	}
	const missed = "prometheus_rule_group_iterations_missed_total"
	const waiting = "node_pressure_cpu_waiting_seconds_total"
	// A second etcd, always fast. The slower one counts.
	const fastEtcd = `etcd_disk_backend_commit_duration_seconds_bucket{instance="2",le=`
	fast := counter(rateBetween(0, 30*minute, 10, 10))
	data := recorded(t, merged(samples{
		fastEtcd + `"0.25"}`: fast,
		fastEtcd + `"0.5"}`:  fast,
		fastEtcd + `"+Inf"}`: fast,
		prometheusUp:         up,
		// Another job's, long gone at the end of the range: it must not count.
		`up{job="another"}`: during(10*minute, 12*minute),
		// One group misses 1 before the range, and 2 in it. One starts again from 0.
		missed + `{rule_group="a"}`: steps(map[time.Duration]float64{0: 0, 5 * minute: 1, 15 * minute: 3}),
		missed + `{rule_group="b"}`: steps(map[time.Duration]float64{0: 4, 12 * minute: 1}),
		// The second node waits much for five minutes.
		waiting + `{instance="1"}`: counter(rateBetween(0, 30*minute, 0.1, 0.1)),
		waiting + `{instance="2"}`: counter(rateBetween(15*minute, 20*minute, 0.6, 0.2)),
	}, etcd(10, 20*minute, 25*minute, 10)))

	load := numbers(t, data, 10*minute, 30*minute)

	if load.MissedEvaluations != 3 || load.SelfScrapeGapSeconds != 90 || len(load.Missing) != 0 {
		t.Errorf("missed %v, gap %v, missing %v; want 3, 90, none", load.MissedEvaluations, load.SelfScrapeGapSeconds, load.Missing)
	}
	if !close6(load.CPUWaiting5m, 0.6) {
		t.Errorf("waiting %v, want 0.6", load.CPUWaiting5m)
	}
	// Half of the commits are slow for five minutes: 99% are under 0.25+0.25*0.98.
	if !close6(load.EtcdCommit5mSeconds, 0.495) {
		t.Errorf("commit %v, want 0.495", load.EtcdCommit5mSeconds)
	}
}

// What happened before the range does not count, also in the windows.
func TestNumbersOfTheRangeOnly(t *testing.T) {
	data := recorded(t, merged(samples{
		prometheusUp: func(at time.Duration) (float64, bool) { return 1, at < minute || at > 5*minute },
		"node_pressure_cpu_waiting_seconds_total": counter(rateBetween(0, 10*minute, 0.9, 0.1)),
	}, etcd(10, 0, 10*minute, 10)))

	load := numbers(t, data, 10*minute, 30*minute)

	if load.SelfScrapeGapSeconds != 30 || !close6(load.CPUWaiting5m, 0.1) || !close6(load.EtcdCommit5mSeconds, 0.2475) {
		t.Errorf("gap %v, waiting %v, commit %v; want 30, 0.1, 0.2475",
			load.SelfScrapeGapSeconds, load.CPUWaiting5m, load.EtcdCommit5mSeconds)
	}
}

// Real scrapes do not fall on the start of the range, as the made-up ones of the
// other tests do. There, a reach of one step back takes in no earlier sample.
func TestNumbersOfARangeThatStartsBetweenScrapes(t *testing.T) {
	const from = 10*minute + 15*time.Second
	const first = from + 15*time.Second // the first scrape in the range
	data := recorded(t, merged(samples{
		// No scrape for a while after minute 10.
		prometheusUp: func(at time.Duration) (float64, bool) { return 1, at <= 10*minute || at >= from+75*time.Second },
		// All three rise between the scrape before the range and the first one in it.
		"prometheus_rule_group_iterations_missed_total": steps(map[time.Duration]float64{0: 0, first: 1}),
		"node_pressure_cpu_waiting_seconds_total":       counter(rateBetween(0, first, 0.9, 0.1)),
	}, etcd(10, 0, first, 10)))

	// Not a whole number of steps long, so that a reach of a part of one shows too.
	load := numbers(t, data, from, from+19*minute+40*time.Second)

	if load.MissedEvaluations != 0 || load.SelfScrapeGapSeconds != 75 ||
		!close6(load.CPUWaiting5m, 0.1) || !close6(load.EtcdCommit5mSeconds, 0.2475) {
		t.Errorf("missed %v, gap %v, waiting %v, commit %v; want 0, 75, 0.1, 0.2475", load.MissedEvaluations,
			load.SelfScrapeGapSeconds, load.CPUWaiting5m, load.EtcdCommit5mSeconds)
	}
}

// A Prometheus that is not scraped at one end of the range has a gap there.
func TestGapAtTheEnds(t *testing.T) {
	data := recorded(t, samples{prometheusUp: during(12*minute, 27*minute), "other": always(1),
		`up{job="kps-kube-prometheus-stack-prometheus", i="2"}`: always(1)})

	// The series of i="2" is all there, and does not fill the holes of the other.
	if got := numbers(t, data, 10*minute, 28*minute).SelfScrapeGapSeconds; got != 120 {
		t.Errorf("gap %v at the start, want 120", got)
	}
	if got := numbers(t, data, 12*minute, 30*minute).SelfScrapeGapSeconds; got != 210 {
		t.Errorf("gap %v at the end, want 210", got)
	}
}

// A marker that ends a series is not a sample of it.
func TestMarkersAreNoSamples(t *testing.T) {
	marked := func(at time.Duration) (float64, bool) {
		if at > 10*minute && at < 20*minute {
			return math.Float64frombits(value.StaleNaN), true
		}
		return 1, true
	}
	data := recorded(t, samples{prometheusUp: marked, "prometheus_rule_group_iterations_missed_total": marked})

	load := numbers(t, data, 0, 30*minute)

	if load.SelfScrapeGapSeconds != 600 || load.MissedEvaluations != 0 {
		t.Errorf("gap %v, missed %v; want 600, 0", load.SelfScrapeGapSeconds, load.MissedEvaluations)
	}
}

// A window without a commit gives no number. It does not hide the others.
func TestWindowsWithoutCommits(t *testing.T) {
	data := recorded(t, etcd(0, 20*minute, 25*minute, 1))

	load := numbers(t, data, 0, 30*minute)

	if !close6(load.EtcdCommit5mSeconds, 0.4975) {
		t.Errorf("commit %v, want 0.4975", load.EtcdCommit5mSeconds)
	}
}

// A window is 5 minutes long, and one ends every 30 seconds, from 5 minutes
// after the start of the range on. Each burst is in a range from minute 10 to 30.
func TestLargestOverFiveMinutes(t *testing.T) {
	const waiting = "node_pressure_cpu_waiting_seconds_total"
	for name, c := range map[string]struct {
		from, to time.Duration // of 0.6 over a base of 0.1
		want     float64
	}{
		"all of it is in the first window only":             {10*minute + 30*time.Second, 15 * minute, 0.6},
		"all of it is in the window to 22m30s only":         {18 * minute, 22*minute + 30*time.Second, 0.6},
		"shorter than a window, so the base waters it down": {17 * minute, 19 * minute, 0.1 + 0.5*4/9},
	} {
		t.Run(name, func(t *testing.T) {
			data := recorded(t, samples{waiting: counter(rateBetween(c.from, c.to, 0.6, 0.1))})

			if got := numbers(t, data, 10*minute, 30*minute).CPUWaiting5m; !close6(got, c.want) {
				t.Errorf("waiting %v, want %v", got, c.want)
			}
		})
	}
	// Two minutes of slow commits are under 1 in 100 of the commits of 5 minutes.
	data := recorded(t, etcd(10, 17*minute, 19*minute, 0.2))
	want := 0.25 * 0.99 * 2724 / 2700 // 24 slow commits and 2700 fast ones in the window
	if got := numbers(t, data, 10*minute, 30*minute).EtcdCommit5mSeconds; !close6(got, want) {
		t.Errorf("commit %v, want %v", got, want)
	}
}

// Under 5 minutes of data, as in a trial, there is one window, at the end.
func TestShortRange(t *testing.T) {
	data := record(t, t.TempDir(), 0, 3*minute, samples{
		"node_pressure_cpu_waiting_seconds_total": counter(rateBetween(0, 3*minute, 0.3, 0)),
	})

	load := numbers(t, data, 0, 3*minute)

	// rate reaches back over the whole window, and the data is 3 of its 5 minutes.
	if load.CPUWaiting5m <= 0.15 || load.CPUWaiting5m > 0.3 {
		t.Errorf("waiting %v, want about 0.2", load.CPUWaiting5m)
	}
}

func TestNumbersWithoutData(t *testing.T) {
	// The commit histogram is there, and nothing is committed.
	load := numbers(t, recorded(t, etcd(0, 0, 0, 0)), 0, 30*minute)

	want := result.Load{Missing: []string{
		"missed_evaluations", "self_scrape_gap_seconds", "cpu_waiting_5m", "etcd_commit_5m_seconds"}}
	if !reflect.DeepEqual(load, want) {
		t.Errorf("got %+v\nwant %+v", load, want)
	}
	all := numbers(t, recorded(t, merged(etcd(1, 0, 0, 0), samples{prometheusUp: always(1),
		"prometheus_rule_group_iterations_missed_total": always(0),
		"node_pressure_cpu_waiting_seconds_total":       always(1)})), 0, 30*minute)
	// An empty list, not null, which the reader of our files refuses.
	if all.Missing == nil || len(all.Missing) != 0 {
		t.Errorf("missing %#v, want an empty list", all.Missing)
	}
	if _, err := Numbers(context.Background(), t.TempDir(), start, start); err == nil {
		t.Error("no data: no error")
	}
}
