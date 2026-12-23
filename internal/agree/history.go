package agree

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// span is a stretch of time.
type span struct{ start, end time.Time }

// history is what one side did with one set of labels, in time order.
type history struct {
	labels  map[string]string
	firing  []span // the times it was firing
	pending []span // the times it was pending, and never went on to fire
}

// histories gathers the alerts by their labels. Several rules can make the same
// alert. It then fires while any of them fires, as in the live series.
func histories(alerts []result.Alert, dataEnd time.Time) map[string]history {
	firing, active := map[string][]span{}, map[string][]span{}
	labels := map[string]map[string]string{}
	for _, a := range alerts {
		// JSON writes the keys in order, so equal labels give equal text.
		// A map of strings cannot fail to be written.
		text, _ := json.Marshal(a.Labels)
		key := string(text)
		labels[key] = a.Labels
		firing[key] = append(firing[key], spans(a.Changes, dataEnd, "firing")...)
		active[key] = append(active[key], spans(a.Changes, dataEnd, "pending", "firing")...)
	}
	out := map[string]history{}
	for key := range labels {
		h := history{labels: labels[key], firing: union(firing[key])}
		for _, s := range union(active[key]) {
			fired := func(f span) bool { return !f.start.Before(s.start) && f.start.Before(s.end) }
			if !slices.ContainsFunc(h.firing, fired) {
				h.pending = append(h.pending, s)
			}
		}
		out[key] = h
	}
	return out
}

// spans gives the stretches in which the state was one of those asked for. One
// that is still open when the data ends counts as ending there.
func spans(changes []result.Change, dataEnd time.Time, states ...string) []span {
	var out []span
	open := false
	for _, c := range changes {
		switch in := slices.Contains(states, c.State); {
		case in && !open:
			out = append(out, span{c.At, dataEnd})
			open = true
		case !in && open:
			out[len(out)-1].end = c.At
			open = false
		}
	}
	return out
}

// union joins the spans that overlap or touch.
func union(all []span) []span {
	slices.SortFunc(all, func(a, b span) int { return a.start.Compare(b.start) })
	var out []span
	for _, s := range all {
		if last := len(out) - 1; last >= 0 && !s.start.After(out[last].end) {
			if s.end.After(out[last].end) {
				out[last].end = s.end
			}
			continue
		}
		out = append(out, s)
	}
	return out
}
