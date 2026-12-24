package record

// The question about etcd just before the injection: when the run goes on, and
// when it stops with nothing broken.

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

const notKnown = "etcd's commit time before the injection is not known"

// etcdSays makes the fake answer the question about etcd with these seconds.
func etcdSays(f *fake, seconds string) {
	f.reply = func(question, reply string) string {
		if question == "commit" {
			return seconds
		}
		return reply
	}
}

// bothKinds runs a test with a fault run and with a quiet run.
func bothKinds(t *testing.T, test func(t *testing.T, o Options)) {
	t.Helper()
	inBubble(t, test)
	inBubble(t, func(t *testing.T, o Options) { test(t, quietly(o)) })
}

// wantStopped records a run that must stop for this reason before the injection:
// nothing is broken or checked, the log says why at once, and there is a recording
// all the same.
func wantStopped(t *testing.T, o Options, f *fake, reason string) recording.Manifest {
	t.Helper()
	var log bytes.Buffer
	o.Log = &log
	start := time.Now()
	summary, r := recorded(t, o, f)
	m := r.Manifest
	if want := []string{"the run stopped early: " + reason}; !slices.Equal(summary.Problems, want) {
		t.Errorf("%s: problems %q, want %q", summary.Fault, summary.Problems, want)
	}
	if !strings.Contains(log.String(), reason) {
		t.Errorf("%s: the log does not say %q:\n%s", summary.Fault, reason, log.String())
	}
	checked := slices.ContainsFunc(f.scripts, func(s string) bool { return strings.HasPrefix(s, "look at") })
	if slices.Contains(f.scripts, "break it") || checked || len(m.Checks) != 0 {
		t.Errorf("%s: ran %q, checks %q: want no injection and no check", summary.Fault, f.scripts, moments(m))
	}
	at := m.Times
	if at.InjectStart.IsZero() || !at.InjectEnd.Equal(at.InjectStart) || !at.WindowEnd.IsZero() {
		t.Errorf("%s: times %+v, want equal marks and no window_end", summary.Fault, at)
	}
	if !slices.ContainsFunc(m.Files, func(f recording.File) bool { return f.Path == "metadata-end.json" }) {
		t.Errorf("%s: files %+v, want the metadata of the end too", summary.Fault, m.Files)
	}
	// The warm-up is 10 minutes. No window follows it.
	if took := time.Since(start); took > 12*time.Minute {
		t.Errorf("%s: took %v", summary.Fault, took)
	}
	return m
}

func TestSlowEtcdStopsTheRunBeforeAnythingIsBroken(t *testing.T) {
	// The limit is 50 ms. A time just over it must not be shown as the limit.
	for seconds, shown := range map[string]string{"0.1873": "187.3ms", "0.05004": "50.1ms"} {
		bothKinds(t, func(t *testing.T, o Options) {
			f := newFake()
			etcdSays(f, seconds)
			m := wantStopped(t, o, f, "etcd was slow before the injection, so nothing was broken: "+
				"99% of its commits took up to "+shown+" in the last 5 minutes, limit 50ms")
			if len(m.PrometheusFailures) != 0 {
				t.Errorf("failures %+v", m.PrometheusFailures)
			}
		})
	}
}

// Such a run is rejected either way. It stops all the same, before any check.
func TestSlowEtcdStopsARunWithASkippedInjectionToo(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		o.SkipInjection = true
		f := newFake()
		etcdSays(f, "0.1873")
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, "the run stopped early: etcd was slow before the injection")
		if len(r.Manifest.Checks) != 0 {
			t.Errorf("checks %q, want none", moments(r.Manifest))
		}
	})
}

func TestEtcdAtTheLimitGoesOn(t *testing.T) {
	// 0.0079 seconds is a little over 7900000 ns as a float: it must not be shown as 8ms.
	for seconds, shown := range map[string]string{"0.05": "50ms", "0.0079": "7.9ms"} {
		inBubble(t, func(t *testing.T, o Options) {
			var log bytes.Buffer
			o.Log = &log
			f := newFake()
			etcdSays(f, seconds)
			summary, r := recorded(t, o, f)
			if !summary.Accepted || !slices.Contains(f.scripts, "break it") {
				t.Fatalf("%s: problems %q, scripts %q", seconds, summary.Problems, f.scripts)
			}
			if want := "99% of its commits took up to " + shown + " in the last 5 minutes"; !strings.Contains(log.String(), want) {
				t.Errorf("%s: the log does not say %q:\n%s", seconds, want, log.String())
			}
			m := r.Manifest
			// After the warm-up, and before the first check: the last check before
			// the injection must stay close to it.
			if warm := m.Times.Healthy.Add(o.Limits.Warmup); f.queriedAt.Before(warm) || f.queriedAt.After(m.Checks[0].Start) {
				t.Errorf("asked at %v, want from %v to %v", f.queriedAt, warm, m.Checks[0].Start)
			}
			if f.queried != spec.EtcdCommitQuery {
				t.Errorf("asked %q", f.queried)
			}
		})
	}
}

func TestEtcdNotKnownStopsTheRun(t *testing.T) {
	ways := map[string]func(*fake){
		"refused":   func(f *fake) { f.refuse = func(q string) bool { return q == "commit" } },
		"no answer": func(f *fake) { f.silent = func(q string) bool { return q == "commit" } },
		"no number": func(f *fake) { etcdSays(f, "") },
	}
	for name, way := range ways {
		bothKinds(t, func(t *testing.T, o Options) {
			f := newFake()
			way(f)
			m := wantStopped(t, o, f, notKnown+", so nothing was broken")
			if len(m.PrometheusFailures) != 3 {
				t.Errorf("%s: failures %+v, want three tries", name, m.PrometheusFailures)
			}
		})
	}
}

func TestOneFailureAboutEtcdIsAskedAgain(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		silentFor(f, "commit", 0, 1)
		summary, r := recorded(t, o, f)
		if !summary.Accepted || len(r.Manifest.PrometheusFailures) != 1 {
			t.Errorf("problems %q, failures %+v", summary.Problems, r.Manifest.PrometheusFailures)
		}
	})
}

// A trial has no warm-up, so the last 5 minutes are the busy start of the bed.
func TestATrialSaysWhatEtcdSaysAndGoesOn(t *testing.T) {
	ways := map[string]struct {
		way      func(*fake)
		says     string
		failures int
	}{
		"slow":      {func(f *fake) { etcdSays(f, "0.1873") }, "up to 187.3ms in the last 5 minutes", 0},
		"no answer": {func(f *fake) { f.refuse = func(q string) bool { return q == "commit" } }, notKnown, 3},
	}
	for name, test := range ways {
		inBubble(t, func(t *testing.T, o Options) {
			var log bytes.Buffer
			o.Log, o.Trial = &log, true
			f := newFake()
			test.way(f)
			summary, r := recorded(t, o, f)
			if !slices.Equal(summary.Problems, []string{trialOnly}) {
				t.Errorf("%s: problems %q", name, summary.Problems)
			}
			if !slices.Contains(f.scripts, "break it") || len(r.Manifest.Checks) != 3 {
				t.Errorf("%s: scripts %q, checks %q", name, f.scripts, moments(r.Manifest))
			}
			if len(r.Manifest.PrometheusFailures) != test.failures {
				t.Errorf("%s: failures %+v", name, r.Manifest.PrometheusFailures)
			}
			if !strings.Contains(log.String(), test.says) || strings.Contains(log.String(), "nothing was broken") {
				t.Errorf("%s: want %q and no word of stopping in the log:\n%s", name, test.says, log.String())
			}
		})
	}
}
