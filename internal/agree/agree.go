// Package agree answers two questions about a run: did the replay give the
// alerts that the running cluster had, and was the machine calm enough to
// believe either. It exists because a run that fails one of these is not scored.
// If it were wrong, a verdict could come from a replay that does not behave like
// the cluster, or from an overloaded machine, and nobody would notice.
//
// What "the same" means is written in specs/README.md.
package agree

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// The alert that always fires. An empty side would look calm without it.
const watchdog = "Watchdog"

// Compare says whether the live and the replayed alerts are the same set. The
// window runs from from to to, and dataEnd is the last moment of the recording.
// Starts and ends may be within apart.
//
// Alerts are compared by their labels, so both sides must carry the same ones:
// no __name__ and no alertstate on the live side.
func Compare(live, replayed []result.Alert, from, to, dataEnd time.Time, within time.Duration) result.Agreement {
	c := comparison{from: from, to: to, within: within}
	// Not nil: the reader of our files refuses a list written as null.
	c.result.Differences = []result.Difference{}
	l, r := histories(live, dataEnd), histories(replayed, dataEnd)

	keys := slices.AppendSeq(slices.Collect(maps.Keys(l)), maps.Keys(r))
	slices.Sort(keys)
	sawWatchdog := false
	for _, key := range slices.Compact(keys) {
		labels := l[key].labels
		if labels == nil {
			labels = r[key].labels
		}
		if labels["alertname"] == watchdog {
			sawWatchdog = true
			c.watchdog(labels, l[key].firing, "live")
			c.watchdog(labels, r[key].firing, "in the replay")
			continue
		}
		c.firings(labels, l[key].firing, r[key].firing)
		c.pendings(l[key].pending, r[key].pending)
	}
	if !sawWatchdog {
		c.differ(map[string]string{"alertname": watchdog}, "no Watchdog on either side")
	}
	c.result.Same = len(c.result.Differences) == 0
	return c.result
}

// comparison is the result so far, and what it is measured against.
type comparison struct {
	from, to time.Time
	within   time.Duration
	result   result.Agreement
}

// inWindow is true after the injection, up to and at the end of the window.
func (c *comparison) inWindow(t time.Time) bool {
	return t.After(c.from) && !t.After(c.to)
}

func (c *comparison) differ(labels map[string]string, text string) {
	c.result.Differences = append(c.result.Differences, result.Difference{Labels: labels, Text: text})
}

// watchdog asks for one firing that covers the whole window.
func (c *comparison) watchdog(labels map[string]string, firing []span, side string) {
	covers := func(s span) bool { return !s.start.After(c.from) && !s.end.Before(c.to) }
	if !slices.ContainsFunc(firing, covers) {
		c.differ(labels, "the Watchdog does not fire all through the window, "+side)
	}
}

// firings pairs the firings of one alert. A partner may lie outside the window,
// but a firing that starts inside it must have one.
func (c *comparison) firings(labels map[string]string, live, replayed []span) {
	fits := func(a, b span) bool {
		return a.start.Sub(b.start).Abs() <= c.within && a.end.Sub(b.end).Abs() <= c.within
	}
	pairs, liveAlone, replayedAlone := match(live, replayed, fits)
	for _, p := range pairs {
		if !c.inWindow(p[0].start) && !c.inWindow(p[1].start) {
			continue
		}
		c.result.Compared++
		apart := max(p[0].start.Sub(p[1].start).Abs(), p[0].end.Sub(p[1].end).Abs())
		c.result.LargestSeconds = max(c.result.LargestSeconds, apart.Seconds())
	}
	c.alone(labels, liveAlone, "fires live from %s to %s, and no firing in the replay fits")
	c.alone(labels, replayedAlone, "fires in the replay from %s to %s, and no live firing fits")
}

// alone notes each firing without a partner that starts in the window.
func (c *comparison) alone(labels map[string]string, firings []span, text string) {
	const layout = "2006-01-02T15:04:05.000Z"
	for _, s := range firings {
		if c.inWindow(s.start) {
			c.differ(labels, fmt.Sprintf(text, s.start.UTC().Format(layout), s.end.UTC().Format(layout)))
		}
	}
}

// pendings counts the times an alert was only pending, in the window, with no
// such time on the other side that started close by. It is shown, and never
// makes the two sides differ.
func (c *comparison) pendings(live, replayed []span) {
	fits := func(a, b span) bool { return a.start.Sub(b.start).Abs() <= c.within }
	_, liveAlone, replayedAlone := match(live, replayed, fits)
	for _, s := range append(liveAlone, replayedAlone...) {
		if c.inWindow(s.start) {
			c.result.PendingDifferences++
		}
	}
}

// match pairs the spans of the two sides one to one, in time order. When the
// first of each side do not fit, the one that started first has no partner, and
// with the same start the one that ended first.
func match(live, replayed []span, fits func(a, b span) bool) (pairs [][2]span, liveAlone, replayedAlone []span) {
	for len(live) > 0 && len(replayed) > 0 {
		a, b := live[0], replayed[0]
		order := a.start.Compare(b.start)
		switch {
		case fits(a, b):
			pairs = append(pairs, [2]span{a, b})
			live, replayed = live[1:], replayed[1:]
		case order < 0 || order == 0 && a.end.Before(b.end):
			liveAlone, live = append(liveAlone, a), live[1:]
		default:
			replayedAlone, replayed = append(replayedAlone, b), replayed[1:]
		}
	}
	return pairs, append(liveAlone, live...), append(replayedAlone, replayed...)
}
