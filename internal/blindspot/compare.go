// Package blindspot says whether we agree with BlindSpot on a fault, as "Do we
// agree with BlindSpot?" in specs/README.md defines it, from their result files
// and our score files. It exists so that code decides it, and not a person who
// has seen both results. If it were wrong, the table would say that someone
// else's runs back ours when they do not, or the other way round.
package blindspot

import (
	"math"
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Trial is what one of their result files says, as far as it is used.
type Trial struct {
	Valid, Fired bool
	Alert        string        // their first relevant alert, of a trial that fired
	After        time.Duration // of that alert, from their injection
}

// The first thing that differs, in fixed words. "" means that we agree.
const (
	noValidTrial   = "they have no valid trial"
	firedThereOnly = "it fired there and not here"
	firedHereOnly  = "it fired here and not there"
	noCommonName   = "no first alert is the most common one of their trials"
	otherName      = "the first alert has another name"
	tooFarApart    = "the times are too far apart"
)

// Compare says what differs first on one of our recordings with one set: score
// is ours for them, and trials and relevant are theirs.
func Compare(trials []Trial, relevant Relevant, score result.Score, l spec.Limits) string {
	valid, fired := 0, []Trial{}
	for _, t := range trials {
		if t.Valid {
			valid++
		}
		if t.Fired {
			fired = append(fired, t)
		}
	}
	if valid == 0 {
		return noValidTrial
	}
	there := float64(len(fired))/float64(valid) > l.BlindSpot.FiredMoreThan
	ours, here := first(score.New, relevant, l.BlindSpot.Window)
	switch {
	case !there && !here:
		return ""
	case !here:
		return firedThereOnly
	case !there:
		return firedHereOnly
	}
	name, one := commonName(fired)
	switch {
	case !one:
		return noCommonName
	case ours.Labels["alertname"] != name:
		return otherName
	case (duration(ours.Seconds) - median(fired)).Abs() > l.BlindSpot.MedianWithin:
		return tooFarApart
	}
	return ""
}

// first gives our first relevant alert within the window. The scorer writes the
// new alerts in the order in which an alert earns a verdict, so the first one
// that fits is it, also when two fired at the same millisecond.
func first(alerts []result.NewAlert, relevant Relevant, window time.Duration) (result.NewAlert, bool) {
	for _, a := range alerts {
		if duration(a.Seconds) <= window && relevant.has(a.Labels) {
			return a, true
		}
	}
	return result.NewAlert{}, false
}

// duration rounds to the millisecond, which is as fine as times are compared.
func duration(seconds float64) time.Duration {
	return time.Duration(math.Round(seconds*1000)) * time.Millisecond
}

// commonName gives the first alert that more of these trials have than any
// other. When two have the most, there is none.
func commonName(fired []Trial) (name string, one bool) {
	count := map[string]int{}
	for _, t := range fired {
		count[t.Alert]++
	}
	most := 0
	for alert, n := range count {
		switch {
		case n > most:
			name, most, one = alert, n, true
		case n == most:
			one = false
		}
	}
	return name, one
}

// median is the time in the middle, or the mean of the two there. There is at
// least one trial.
func median(fired []Trial) time.Duration {
	var times []time.Duration
	for _, t := range fired {
		times = append(times, t.After)
	}
	slices.Sort(times)
	return (times[(len(times)-1)/2] + times[len(times)/2]) / 2
}
