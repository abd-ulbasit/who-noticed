package replay

// Which firings the join holds against each other, and by which limits and times.

import (
	"context"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/value"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/scorecase"
)

// pairs ran live too, but the test writes the live alerts itself, so that they
// can be apart from the replayed ones. Each rule fires while its metric is 1.
const pairs = `groups:
- name: pairs
  rules:
  - alert: Close
    expr: pair_close == 1
  - alert: Apart
    expr: pair_apart == 1
  - alert: OpenAtEnd
    expr: pair_open == 1
`

// liveFired is what a live Prometheus writes of an alert that fires from one time
// to another: 1 at each sample, and at the end the mark that ends a series. With
// to after the last sample, the alert is still firing where the data ends.
func liveFired(from, to time.Duration) func(time.Duration) (float64, bool) {
	return func(at time.Duration) (float64, bool) {
		if at == to {
			return math.Float64frombits(value.StaleNaN), true
		}
		return 1, at >= from && at < to
	}
}

// pairSeries has the metrics that pairs reads and the live alerts of its rules.
// The replay starts and ends a firing less than 30s after its metric does.
func pairSeries() samples {
	return samples{
		// Live starts and ends 30s to 60s before the replay. Both end after the window.
		"pair_close": between(13*minute, 26*minute+30*time.Second, 1, 0),
		`ALERTS{alertname="Close", alertstate="firing"}`: liveFired(12*minute+30*time.Second, 26*minute),
		// Live starts and ends 90s to 120s before the replay.
		"pair_apart": between(16*minute, 22*minute, 1, 0),
		`ALERTS{alertname="Apart", alertstate="firing"}`: liveFired(14*minute+30*time.Second, 20*minute+30*time.Second),
		// Live is still firing where the data ends, the replay ends just before.
		"pair_open": between(20*minute, 29*minute+30*time.Second, 1, 0),
		`ALERTS{alertname="OpenAtEnd", alertstate="firing"}`: liveFired(20*minute, 31*minute),
	}
}

func TestRecordingComparesLiveWithReplay(t *testing.T) {
	replay := replayed(t, madeUp(t, nil))

	agreement := replay.Agreement
	if !replay.RanLive || agreement == nil {
		t.Fatalf("ran live %t, agreement %v", replay.RanLive, agreement)
	}
	// Fires, Close and OpenAtEnd. Close is the pair that is furthest apart.
	i := slices.IndexFunc(replay.Rules, hasName("Close"))
	j := slices.IndexFunc(replay.Alerts, ofRule(replay.Rules[i].ID))
	largest := replay.Alerts[j].Changes[0].At.Sub(at(12*minute + 30*time.Second)).Seconds()
	if agreement.Compared != 3 || agreement.LargestSeconds != largest {
		t.Errorf("%d compared, largest %v s; want 3, %v s", agreement.Compared, agreement.LargestSeconds, largest)
	}
	// Of the alerts that only live had, the one that started in the window counts:
	// Inside, not Early or Late. It started before the injection had ended.
	want := []string{
		"Apart: fires live from 2026-01-01T00:14:30.000Z to 2026-01-01T00:20:30.000Z",
		"Apart: fires in the replay from 2026-01-01T00:16:",
		"Inside: fires live from 2026-01-01T00:12:00.000Z to 2026-01-01T00:30:00.000Z",
	}
	var got []string
	for _, d := range agreement.Differences {
		got = append(got, d.Labels["alertname"]+": "+d.Text)
	}
	if agreement.Same || !slices.EqualFunc(got, want, strings.HasPrefix) {
		t.Errorf("same %t, differences\n%q\nwant the starts\n%q", agreement.Same, got, want)
	}
}

// Live and replay can put the same firing in different minutes. The scorer takes
// the replay's.
func TestScorerTakesTheMinuteOfTheReplay(t *testing.T) {
	job := madeUp(t, nil)
	replay := replayed(t, job)
	live, err := LiveAlerts(context.Background(), filepath.Join(job.Recordings, job.ID, "tsdb"), replay.From, replay.To)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := scorecase.ReadAll("../../specs/scores")
	if err != nil {
		t.Fatal(err)
	}
	// The input of the made-up score "named", with its alerts replaced by Close
	// from the replay, moved to the injection of that input.
	in := cases[slices.IndexFunc(cases, func(c scorecase.Case) bool { return c.Name == "named" })].Input
	inject := at(10 * minute)
	closed := replay.Alerts[slices.IndexFunc(replay.Alerts,
		ofRule(replay.Rules[slices.IndexFunc(replay.Rules, hasName("Close"))].ID))]
	moved := slices.Clone(closed.Changes)
	for i := range moved {
		moved[i].At = in.Run.Recording.Manifest.Times.InjectStart.Add(moved[i].At.Sub(inject))
	}
	closed.Changes = moved
	in.Run.Replay.Rules, in.Run.Replay.Alerts = replay.Rules, []result.Alert{closed}
	// The one live timing that the scorer is given: how far apart the replay
	// found the two. Not the whole Agreement, which would not score this run.
	in.Run.Agreement.LargestSeconds = replay.Agreement.LargestSeconds

	got := score.Score(in)
	if got.EarnedBy == nil {
		t.Fatalf("no alert earned the verdict, problems: %v", got.Problems)
	}
	fired := live[slices.IndexFunc(live, func(a result.Alert) bool { return a.Labels["alertname"] == "Close" })]
	liveMinute := int(fired.Changes[0].At.Sub(inject).Minutes())
	// Live fires 2 and a half minutes after the injection, the replay 3 or more.
	if scored := int(got.EarnedBy.Seconds / 60); liveMinute != 2 || scored != 3 {
		t.Errorf("live minute %d, minute of the scorer %d; want 2 and 3", liveMinute, scored)
	}
}
