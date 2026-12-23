package proof_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// Mistakes planted in the times of a good run. Each must be refused, but for the
// last two, which show how small a wrong clock goes unseen. Only the start of
// each message is compared.
func TestPlantedTimeMistakes(t *testing.T) {
	start := func(r *recording.Recording) []*time.Time {
		return []*time.Time{&r.Manifest.Times.InjectStart}
	}
	checks := func(r *recording.Recording, indexes ...int) []*time.Time {
		var times []*time.Time
		for _, i := range indexes {
			times = append(times, &r.Manifest.Checks[i].Start, &r.Manifest.Checks[i].End)
		}
		return times
	}
	fromInjection := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 1, 2), &m.InjectStart, &m.InjectEnd, &m.WindowEnd, &m.Snapshot, &r.LastSample)
	}
	manifest := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1, 2), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd, &m.Snapshot)
	}
	allButSnapshot := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1, 2), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd)
	}
	allButTheEnd := func(r *recording.Recording) []*time.Time {
		m := &r.Manifest.Times
		return append(checks(r, 0, 1), &m.Healthy, &m.InjectStart, &m.InjectEnd, &m.WindowEnd)
	}
	const (
		notTheWindow = "window_end is "
		endLate      = "the first check at the end started 2m1s after window_end, more than 15s"
	)
	for name, test := range map[string]struct {
		times func(*recording.Recording) []*time.Time
		shift time.Duration
		want  []string
	}{
		"inject_start alone 10 min later": {start, 10 * time.Minute, []string{
			"the last check before", "inject_end is", notTheWindow}},
		"inject_start alone 10 min earlier": {start, -10 * time.Minute, []string{
			"inject_start is", "a check before the injection ended", "the injection took", notTheWindow}},
		"inject_start alone 16 s later":   {start, 16 * time.Second, []string{"the last check before", "inject_end is", notTheWindow}},
		"inject_start alone 14 s later":   {start, 14 * time.Second, []string{"inject_end is", notTheWindow}},
		"inject_start alone 14 s earlier": {start, -14 * time.Second, []string{"a check before the injection ended", notTheWindow}},
		"all from the injection on 16 s later": {fromInjection, 16 * time.Second, []string{
			"the last check before the injection ended 17s before inject_start"}},
		"the whole manifest 2 min later":   {manifest, 2 * time.Minute, []string{"the last sample is -2m0.02s"}},
		"the whole manifest 2 min earlier": {manifest, -2 * time.Minute, []string{"the last sample is 1m59.98s"}},
		"all but the snapshot 2 min earlier": {allButSnapshot, -2 * time.Minute, []string{
			"the snapshot was made 2m1s after it was due"}},
		"all before the end checks 2 min earlier": {allButTheEnd, -2 * time.Minute, []string{
			endLate, "the snapshot was made 1m28s after it was due"}},
		"NOT caught: the whole manifest 14 s later":   {manifest, 14 * time.Second, []string{}},
		"NOT caught: the whole manifest 14 s earlier": {manifest, -14 * time.Second, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			r := good()
			for _, moment := range test.times(&r) {
				*moment = moment.Add(test.shift)
			}
			got := proof.Problems(r, limits())
			if !slices.EqualFunc(got, test.want, strings.HasPrefix) {
				t.Errorf("problems:\n got %q\nwant these beginnings %q", got, test.want)
			}
		})
	}
}
