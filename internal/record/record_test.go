package record

import (
	"context"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

const trialOnly = "trial run: never scored"

// The root of the repository, worked out before any test changes the folder.
var root, _ = filepath.Abs("../..")

// inBubble runs a test where time passes at once, from the root of the
// repository, as the recorder is run.
func inBubble(t *testing.T, test func(t *testing.T, o Options)) {
	t.Helper()
	t.Chdir(root)
	limits, err := spec.ReadLimits("specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := faults(t)
	synctest.Test(t, func(t *testing.T) {
		test(t, Options{Fault: filepath.Join(dir, "02.yaml"), Out: t.TempDir(), Limits: limits, Log: io.Discard})
	})
}

// quietly turns options into those of a quiet run.
func quietly(o Options) Options {
	o.Fault = filepath.Join(filepath.Dir(o.Fault), "quiet.yaml")
	return o
}

// recorded runs the recorder and opens what it wrote. What it says about the
// run must be what proof says about the files.
func recorded(t *testing.T, o Options, f *fake) (Summary, recording.Recording) {
	t.Helper()
	summary, err := Run(context.Background(), o, f, f)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(o.Out, summary.ID)
	r, err := recording.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := proof.Problems(r, o.Limits); !slices.Equal(summary.Problems, want) || summary.Problems == nil {
		t.Errorf("problems %q, proof says %q", summary.Problems, want)
	}
	if summary.Accepted != (len(summary.Problems) == 0) {
		t.Errorf("accepted %v with problems %q", summary.Accepted, summary.Problems)
	}
	unpacked := filepath.Join(t.TempDir(), "unpacked")
	if err := recording.Unpack(filepath.Join(o.Out, summary.Archive), summary.SHA256, unpacked); err != nil {
		t.Error(err)
	}
	info, err := os.Stat(filepath.Join(o.Out, summary.Archive))
	if err != nil || info.Size() != summary.Bytes {
		t.Errorf("archive: %v, %d bytes said", err, summary.Bytes)
	}
	written, err := os.Open(filepath.Join(o.Out, summary.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer written.Close()
	var again Summary
	if err := result.ReadStrict(written, &again); err != nil || again.ID != summary.ID || again.SHA256 != summary.SHA256 {
		t.Errorf("%s.json: %v, %+v", summary.ID, err, again)
	}
	return summary, r
}

// moments gives "before:02:works" for every check of a run, in order.
func moments(m recording.Manifest) []string {
	var ran []string
	for _, c := range m.Checks {
		ran = append(ran, c.Moment+":"+c.Fault+":"+c.Answer)
	}
	return ran
}

func wantProblem(t *testing.T, problems []string, part string) {
	t.Helper()
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, part) }) {
		t.Errorf("problems %q, want one with %q", problems, part)
	}
}

func TestAFaultRunMayBeScored(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		summary, r := recorded(t, o, f)
		m := r.Manifest
		if len(summary.Problems) != 0 {
			t.Errorf("problems %q", summary.Problems)
		}
		if want := []string{"before:02:works", "after:02:broken", "end:02:broken"}; !slices.Equal(moments(m), want) {
			t.Errorf("checks %q, want %q", moments(m), want)
		}
		// The end checks and the snapshot follow at once: no wait ends late.
		due := m.Times.WindowEnd.Add(o.Limits.AfterWindow)
		if late := m.Checks[2].Start.Sub(m.Times.WindowEnd); late > time.Second {
			t.Errorf("the end check started %v after window_end", late)
		}
		if late := m.Times.Snapshot.Sub(due); late < 0 || late > time.Second {
			t.Errorf("the snapshot was made %v after it was due", late)
		}
		if summary.Fault != "02" || !strings.HasPrefix(summary.ID, "02-2000") || m.ID != summary.ID {
			t.Errorf("fault %q, id %q and %q", summary.Fault, summary.ID, m.ID)
		}
		if m.Versions.Prometheus != "3.17.0" || m.Versions.Go == "" || m.Versions.Chart != "96.9.4" || m.Machine.OS == "" {
			t.Errorf("versions %+v, machine %+v", m.Versions, m.Machine)
		}
		if m.Settings.WarmupSeconds != 600 || m.Settings.WindowSeconds != 4500 || m.Settings.ScrapeIntervalSeconds != 30 {
			t.Errorf("settings %+v", m.Settings)
		}
		if bed, err := recording.BedSHA256("."); err != nil || m.BedSHA256 != bed {
			t.Errorf("bed %q, want %q (%v)", m.BedSHA256, bed, err)
		}
		var paths []string
		for _, file := range m.Files {
			paths = append(paths, file.Path)
		}
		want := []string{"faults/02.yaml", "metadata-before.json", "metadata-end.json", "rules.json", "tsdb/01BLOCK/meta.json"}
		if !slices.Equal(paths, want) {
			t.Errorf("files %q, want %q", paths, want)
		}
	})
}

func TestAQuietRunRunsEveryOtherCheck(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		summary, r := recorded(t, quietly(o), f)
		if len(summary.Problems) != 0 {
			t.Errorf("problems %q", summary.Problems)
		}
		want := []string{"before:02:works", "before:03:works", "after:02:works", "after:03:works", "end:02:works", "end:03:works"}
		if !slices.Equal(moments(r.Manifest), want) {
			t.Errorf("checks %q, want %q", moments(r.Manifest), want)
		}
		if slices.Contains(f.scripts, "break it") {
			t.Error("a quiet run injected")
		}
	})
}

func TestATrialIsShortAndSaysOnlyThat(t *testing.T) {
	for window, want := range map[time.Duration]int{0: 180, 15 * time.Minute: 900} {
		inBubble(t, func(t *testing.T, o Options) {
			o.Trial, o.Window = true, window
			start := time.Now()
			summary, r := recorded(t, o, newFake())
			if !slices.Equal(summary.Problems, []string{trialOnly}) {
				t.Errorf("problems %q", summary.Problems)
			}
			if s := r.Manifest.Settings; s.WarmupSeconds != 0 || s.WindowSeconds != want {
				t.Errorf("settings %+v, want a window of %d s and no warm-up", s, want)
			}
			if took := time.Since(start); took > time.Duration(want)*time.Second+3*time.Minute {
				t.Errorf("the trial took %v", took)
			}
		})
	}
}

func TestASkippedInjectionIsRejectedForTheMissingHarm(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		o.Trial, o.SkipInjection = true, true
		f := newFake()
		start := time.Now()
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, "the injection was skipped")
		wantProblem(t, summary.Problems, `no answer to "Does it work?" was broken within 3m0s`)
		if slices.Contains(f.scripts, "break it") {
			t.Error("the injection ran")
		}
		m := r.Manifest
		if !m.Times.WindowEnd.IsZero() || !m.Times.InjectEnd.Equal(m.Times.InjectStart) {
			t.Errorf("times %+v, want no window_end and no time for the injection", m.Times)
		}
		if !slices.ContainsFunc(m.Files, func(f recording.File) bool { return f.Path == "metadata-end.json" }) {
			t.Errorf("files %+v, want the metadata of the end too", m.Files)
		}
		if len(m.Checks) < 10 || m.Checks[len(m.Checks)-1].Moment != "after" {
			t.Errorf("checks %q, want the check repeated and no end check", moments(m))
		}
		if took := time.Since(start); took > 4*time.Minute {
			t.Errorf("took %v: it did not stop early", took)
		}
	})
}

func TestAnInjectionThatFailsStopsTheRun(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		f.inject = 1
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, "the run stopped early: the injection ended with status 1: injected")
		if len(r.Manifest.Checks) != 1 {
			t.Errorf("checks %q, want only the one before", moments(r.Manifest))
		}
	})
}

func TestACheckThatIsBrokenBeforeGoesOnAndIsRejected(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		f.broken = true
		summary, r := recorded(t, o, f)
		wantProblem(t, summary.Problems, `the before check of fault "02" says broken`)
		if len(r.Manifest.Checks) != 3 {
			t.Errorf("checks %q", moments(r.Manifest))
		}
	})
}

func TestAHarmThatGoesAwayIsRejected(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		start := time.Now()
		f.check = func(string) (string, time.Duration) {
			if f.broken && time.Since(start) < time.Hour {
				return "it is broken", time.Second
			}
			return "it works", time.Second
		}
		summary, _ := recorded(t, o, f)
		wantProblem(t, summary.Problems, `the end check of fault "02" says works`)
	})
}

// A quiet run never stops early.
func TestAQuietRunWithAnUnclearCheckGoesOnToTheEnd(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		calls := 0
		f.check = func(string) (string, time.Duration) {
			if calls++; calls == 4 {
				return "no idea", time.Second
			}
			return "it works", time.Second
		}
		summary, r := recorded(t, quietly(o), f)
		wantProblem(t, summary.Problems, `the after check of fault "03" says unclear`)
		if len(r.Manifest.Checks) != 6 || summary.Accepted {
			t.Errorf("checks %q, accepted %v", moments(r.Manifest), summary.Accepted)
		}
	})
}

// silentFor makes Prometheus leave the next n questions of one kind unanswered,
// from the moment from on.
func silentFor(f *fake, question string, from time.Duration, n int) {
	start := time.Now()
	f.silent = func(asked string) bool {
		if asked != question || time.Since(start) < from || n == 0 {
			return false
		}
		n--
		return true
	}
}

func TestOneUnansweredQuestionIsWrittenDownAndAskedAgain(t *testing.T) {
	for _, question := range []string{"time", "rules", "metadata", "version"} {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			silentFor(f, question, 0, 1)
			summary, r := recorded(t, o, f)
			if len(summary.Problems) != 0 {
				t.Errorf("%s: problems %q", question, summary.Problems)
			}
			failures := r.Manifest.PrometheusFailures
			if len(failures) != 1 || !strings.Contains(failures[0].Error, question) || failures[0].Time.IsZero() {
				t.Errorf("%s: failures %+v", question, failures)
			}
		})
	}
}

// A question is asked three times, so two refusals are survived. The tries are
// answerWithin apart, so a short interruption does not use up all three at once.
// Refused and not left hanging: a try that hangs takes that long by itself.
func TestTwoRefusedTriesAreFollowedByAThird(t *testing.T) {
	for _, question := range []string{"time", "rules", "metadata", "version", "snapshot"} {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			left := 2
			f.refuse = func(asked string) bool {
				if asked != question || left == 0 {
					return false
				}
				left--
				return true
			}
			summary, r := recorded(t, o, f)
			if len(summary.Problems) != 0 {
				t.Errorf("%s: problems %q", question, summary.Problems)
			}
			failures := r.Manifest.PrometheusFailures
			if len(failures) != 2 {
				t.Fatalf("%s: failures %+v", question, failures)
			}
			if apart := failures[1].Time.Sub(failures[0].Time); apart < answerWithin {
				t.Errorf("%s: tries %v apart, want %v or more", question, apart, answerWithin)
			}
		})
	}
}

// A snapshot that is refused is asked again soon enough. One that hangs for its
// whole minute is not: the run is kept, and it says why it may not be scored.
func TestASnapshotThatFailsOnce(t *testing.T) {
	for name, late := range map[string]bool{"refused": false, "hangs": true} {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			if late {
				silentFor(f, "snapshot", 0, 1)
			} else {
				failed := false
				f.refuse = func(question string) bool {
					first := question == "snapshot" && !failed
					failed = failed || first
					return first
				}
			}
			summary, r := recorded(t, o, f)
			if len(r.Manifest.PrometheusFailures) != 1 {
				t.Errorf("%s: failures %+v", name, r.Manifest.PrometheusFailures)
			}
			if late {
				wantProblem(t, summary.Problems, "the snapshot was made 1m0s after it was due")
			} else if !summary.Accepted {
				t.Errorf("%s: problems %q", name, summary.Problems)
			}
		})
	}
}

// Prometheus is silent for a long while in the window: the run goes on.
func TestSilenceInTheWindowIsWrittenDownAndTheRunGoesOn(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		silentFor(f, "time", 40*time.Minute, 20)
		summary, r := recorded(t, o, f)
		if len(summary.Problems) != 0 || len(r.Manifest.PrometheusFailures) != 20 {
			t.Errorf("problems %q, %d failures", summary.Problems, len(r.Manifest.PrometheusFailures))
		}
	})
}

func TestNoArchiveWhenPrometheusStaysSilent(t *testing.T) {
	for question, from := range map[string]time.Duration{
		"time": 5 * time.Minute, "rules": 0, "snapshot": 0, "metadata": 30 * time.Minute, "version": 0,
	} {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			silentFor(f, question, from, -1)
			start := time.Now()
			summary, err := Run(context.Background(), o, f, f)
			if err == nil || !strings.Contains(err.Error(), question) {
				t.Errorf("%s: %+v, error %v", question, summary, err)
			}
			if archives, _ := filepath.Glob(filepath.Join(o.Out, "*.tar.gz")); len(archives) != 0 {
				t.Errorf("%s: an archive was written", question)
			}
			if took := time.Since(start); took > 3*time.Hour {
				t.Errorf("%s: gave up only after %v", question, took)
			}
		})
	}
}

// A reply with nothing in it is caught during the run, not days later.
func TestAReplyWithNothingInItIsNotKept(t *testing.T) {
	for _, question := range []string{"rules", "metadata"} {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			f.reply = func(asked, reply string) string {
				if asked == question {
					return `{"status":"success","data":{}}`
				}
				return reply
			}
			if _, err := Run(context.Background(), o, f, f); err == nil || !strings.Contains(err.Error(), question) {
				t.Errorf("%s: error %v", question, err)
			}
			if slices.ContainsFunc(f.scripts, func(s string) bool { return s == "look at 02" }) {
				t.Errorf("%s: the run went on to the checks", question)
			}
		})
	}
}

func TestOneEmptyReplyIsAskedAgain(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		asked := 0
		f.reply = func(question, reply string) string {
			if question == "metadata" {
				if asked++; asked == 2 {
					return ""
				}
			}
			return reply
		}
		summary, r := recorded(t, o, f)
		if len(summary.Problems) != 0 || len(r.Manifest.PrometheusFailures) != 1 {
			t.Errorf("problems %q, failures %+v", summary.Problems, r.Manifest.PrometheusFailures)
		}
	})
}

func TestTheBedMustBeHealthyForTheWholeWarmUp(t *testing.T) {
	tests := map[string]struct {
		sickFrom, sickUntil time.Duration
		error               string
		healthyFrom         time.Duration // of times.healthy, at least
	}{
		"sick at first":      {0, 5 * time.Minute, "", 5 * time.Minute},
		"a short bad answer": {10 * time.Minute, 10*time.Minute + 30*time.Second, "", 0},
		"sick after warm-up": {9 * time.Minute, 13 * time.Minute, "", 13 * time.Minute},
		"sick after both":    {9 * time.Minute, time.Hour, "not healthy within 15m0s: pod not ready", 0},
		"never healthy":      {0, time.Hour, "not healthy within 15m0s: pod not ready", 0},
	}
	for name, test := range tests {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			start := time.Now()
			f.unhealthy = func() []string {
				if since := time.Since(start); since >= test.sickFrom && since < test.sickUntil {
					return []string{"pod not ready"}
				}
				return nil
			}
			summary, err := Run(context.Background(), o, f, f)
			if test.error != "" {
				if err == nil || !strings.Contains(err.Error(), test.error) {
					t.Errorf("%s: error %v, want %q", name, err, test.error)
				}
				return
			}
			if err != nil || len(summary.Problems) != 0 {
				t.Fatalf("%s: %v, %q", name, err, summary.Problems)
			}
			r, err := recording.Open(filepath.Join(o.Out, summary.ID))
			if err != nil {
				t.Fatal(err)
			}
			healthy := r.Manifest.Times.Healthy.Sub(start.Add(ahead))
			if healthy < test.healthyFrom || healthy > test.healthyFrom+time.Minute {
				t.Errorf("%s: healthy is at %v, want about %v", name, healthy, test.healthyFrom)
			}
		})
	}
}

func TestThereAreOnlyTwoWarmUps(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		f := newFake()
		start := time.Now()
		// Sick at the end of every warm-up, healthy when asked between them.
		f.unhealthy = func() []string {
			since := time.Since(start)
			if since >= 10*time.Minute && since < 12*time.Minute || since >= 22*time.Minute && since < 24*time.Minute {
				return []string{"alert pending"}
			}
			return nil
		}
		if _, err := Run(context.Background(), o, f, f); err == nil || !strings.Contains(err.Error(), "alert pending") {
			t.Errorf("error %v", err)
		}
	})
}

func TestRefusedBeforeAnythingStarts(t *testing.T) {
	tests := map[string]struct {
		change func(*Options, *fake)
		says   string
	}{
		"skip in a quiet run": {func(o *Options, _ *fake) { *o = quietly(*o); o.SkipInjection = true }, "injects nothing"},
		"window, no trial":    {func(o *Options, _ *fake) { o.Window = time.Minute }, "only for a trial"},
		"window below 0":      {func(o *Options, _ *fake) { o.Trial, o.Window = true, -time.Minute }, "above 0"},
		"no fault file":       {func(o *Options, _ *fake) { o.Fault += ".gone" }, ".gone"},
		"used cluster":        {func(_ *Options, f *fake) { f.used = true }, "one run per cluster"},
	}
	for name, test := range tests {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			test.change(&o, f)
			if _, err := Run(context.Background(), o, f, f); err == nil || !strings.Contains(err.Error(), test.says) {
				t.Errorf("%s: error %v, want %q", name, err, test.says)
			}
			if name != "used cluster" && len(f.scripts) != 0 {
				t.Errorf("%s: ran %q", name, f.scripts)
			}
			if made, _ := os.ReadDir(o.Out); len(made) != 0 {
				t.Errorf("%s: wrote %v", name, made)
			}
		})
	}
}

// Whatever the checks take, however late the harm shows and whenever a single
// question goes unanswered, a good run comes out as one.
func TestManyRandomTimings(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	for i := range 40 {
		inBubble(t, func(t *testing.T, o Options) {
			f := newFake()
			shows, failed := time.Duration(0), time.Time{}
			f.check = func(string) (string, time.Duration) {
				takes := time.Duration(random.IntN(20000)) * time.Millisecond
				if f.broken && shows == 0 {
					shows = time.Duration(random.IntN(100)) * time.Second
					start := time.Now()
					f.check = func(string) (string, time.Duration) {
						if time.Since(start) < shows {
							return "it works", time.Second
						}
						return "it is broken", takes
					}
					return "it works", time.Second
				}
				return "it works", takes
			}
			// Never in two tries in a row, or all three could fail. Counted by time,
			// because one try for a snapshot is two questions: the next try starts
			// answerWithin after this one, or later.
			// A snapshot is refused and not left hanging.
			fails := func() bool {
				if time.Since(failed) <= answerWithin || random.IntN(20) != 0 {
					return false
				}
				failed = time.Now()
				return true
			}
			f.silent = func(question string) bool { return question != "snapshot" && fails() }
			f.refuse = func(question string) bool { return question == "snapshot" && fails() }
			if i%2 == 1 {
				o = quietly(o)
				f.check = func(string) (string, time.Duration) {
					return "it works", time.Duration(random.IntN(20000)) * time.Millisecond
				}
			}
			if summary, _ := recorded(t, o, f); len(summary.Problems) != 0 {
				t.Errorf("seed %d, run %d: problems %q", seed, i, summary.Problems)
			}
		})
	}
}

func TestWhatTellsWhoseMachineItWas(t *testing.T) {
	for text, want := range map[string]string{
		`{"output": "open /made/up/folder/.kube"}`: "the home folder",
		`{"output": "forbidden: User \"jane\""}`:   "the user name",
		`{"output": "dial janes-box: timeout"}`:    "the host name",
		`{"run": "github.com/abd-uljane/janeway"}`: "",
		`{"output": "pod/proof-1798108535 done"}`:  "",
	} {
		if got := private(text, "/made/up/folder", "jane", "janes-box"); got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	if got := private(`the runner is bob`, "/h", "bob", "box.local"); got != "" {
		t.Errorf("a name of three letters: got %q", got)
	}
}

// A script that prints the home folder must not get it into a published file.
func TestNoArchiveThatTellsWhoseMachineItWas(t *testing.T) {
	inBubble(t, func(t *testing.T, o Options) {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		f := newFake()
		f.check = func(string) (string, time.Duration) { return "it works, says " + home + "/x", time.Second }
		_, err = Run(context.Background(), quietly(o), f, f)
		if err == nil || !strings.Contains(err.Error(), "the home folder") || strings.Contains(err.Error(), home+"/x") {
			t.Errorf("error %v", err)
		}
		if archives, _ := filepath.Glob(filepath.Join(o.Out, "*.tar.gz")); len(archives) != 0 {
			t.Errorf("wrote %q", archives)
		}
	})
}
