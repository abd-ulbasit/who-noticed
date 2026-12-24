package record

// The steps before the first check.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

const (
	healthyWithin = 15 * time.Minute // for a bed to get healthy
	askAgain      = time.Minute      // for one bad answer to turn out not to matter
)

func (r *recorder) prepare(ctx context.Context) error {
	if err := r.waitHealthy(ctx, healthyWithin); err != nil {
		return err
	}
	now, err := r.now(ctx)
	if err != nil {
		return err
	}
	// Runs start side by side, so the time alone could give two the same name.
	var random [2]byte
	rand.Read(random[:])
	r.manifest.ID = fmt.Sprintf("%s-%s-%x", r.fault.ID, now.Format("20060102T150405Z"), random)
	r.dir = filepath.Join(r.Out, r.manifest.ID)
	r.say("recording into %s", r.dir)
	if err := r.copyFaults(); err != nil {
		return fmt.Errorf("copy the fault files: %w", err)
	}
	r.manifest.Fault = recording.FaultRef{ID: r.fault.ID, ActionSHA256: r.fault.ActionSHA256()}
	return nil
}

// copyFaults puts the files of the checks that will run into the recording: the
// fault's own, or for a quiet run every other one in the same folder. What then
// runs is read from these copies.
func (r *recorder) copyFaults() error {
	paths := []string{r.Fault}
	if r.fault.Quiet() {
		entries, err := os.ReadDir(filepath.Dir(r.Fault))
		if err != nil {
			return err
		}
		paths = nil
		for _, entry := range entries {
			if entry.Name() != filepath.Base(r.Fault) {
				paths = append(paths, filepath.Join(filepath.Dir(r.Fault), entry.Name()))
			}
		}
	}
	into := filepath.Join(r.dir, "faults")
	if err := os.MkdirAll(into, 0o755); err != nil {
		return err
	}
	for _, path := range paths {
		text, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(filepath.Join(into, filepath.Base(path)), text, 0o644)
		}
		if err != nil {
			return err
		}
	}
	var err error
	r.faults, err = spec.ReadFaults(into)
	return err
}

// describe writes down what the run runs on, and saves the rules and the metadata.
func (r *recorder) describe(ctx context.Context) error {
	if err := r.facts(ctx); err != nil {
		return fmt.Errorf("find out what the run runs on: %w", err)
	}
	warmup, window := r.lengths()
	r.manifest.Settings.WarmupSeconds = int(warmup.Seconds())
	r.manifest.Settings.WindowSeconds = int(window.Seconds())
	err := r.keep(ctx, "rules.json", r.prom.Rules, func(reply io.Reader) error {
		_, err := recording.ReadRules(reply)
		return err
	})
	if err != nil {
		return err
	}
	return r.keepMetadata(ctx, "metadata-before.json")
}

func (r *recorder) facts(ctx context.Context) error {
	output, status, err := r.bed.Script(ctx, factsScript, true, time.Minute)
	if err == nil && status != 0 {
		err = fmt.Errorf("status %d: %s", status, output)
	}
	if err != nil {
		return err
	}
	// The script prints a part of a manifest, with the manifest's names.
	if err := json.Unmarshal([]byte(output), &r.manifest); err != nil {
		return fmt.Errorf("%w in %q", err, output)
	}
	if r.manifest.BedSHA256, err = recording.BedSHA256("."); err != nil {
		return err
	}
	r.manifest.Versions.Go = runtime.Version()
	r.manifest.Machine.OS, r.manifest.Machine.Arch = runtime.GOOS, runtime.GOARCH
	return r.ask(ctx, answerWithin, func(ctx context.Context) (err error) {
		r.manifest.Versions.Prometheus, err = r.prom.BuildInfo(ctx)
		return err
	})
}

// waitHealthy waits until the bed has nothing wrong. One bad answer does not
// matter: the bed is asked again for as long as within allows.
func (r *recorder) waitHealthy(ctx context.Context, within time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	for {
		problems, err := r.bed.Healthy(ctx)
		if err == nil && len(problems) == 0 {
			return nil
		}
		wrong := strings.Join(problems, "; ")
		if err != nil {
			wrong = err.Error()
		}
		r.say("not healthy yet: %s", wrong)
		if pause(ctx, 10*time.Second) != nil {
			return fmt.Errorf("the bed was not healthy within %v: %s", within, wrong)
		}
	}
}

// warmUp waits until the bed has been healthy for the warm-up. A bed that is not
// healthy at its end gets one more warm-up. times.healthy is the start of the
// one that counts.
func (r *recorder) warmUp(ctx context.Context) error {
	warmup, _ := r.lengths()
	for try := 1; ; try++ {
		start, err := r.now(ctx)
		if err != nil {
			return err
		}
		r.say("warm-up of %v", warmup)
		if err := pause(ctx, warmup); err != nil {
			return err
		}
		err = r.waitHealthy(ctx, askAgain)
		if err == nil {
			r.manifest.Times.Healthy = start
			return nil
		}
		if try == 2 {
			return fmt.Errorf("after the second warm-up: %w", err)
		}
		if err := r.waitHealthy(ctx, healthyWithin); err != nil {
			return err
		}
	}
}

// askEtcd asks how long etcd's commits took just before the injection. If they
// took too long, or Prometheus cannot say, the run stops early with nothing
// broken: a slow disk mostly stays slow, so such a run would mostly be discarded
// as overloaded after the whole window. A trial only says what it got and goes
// on: it has no warm-up, so its last 5 minutes are the busy start of the bed.
func (r *recorder) askEtcd(ctx context.Context) error {
	var seconds float64
	err := r.ask(ctx, answerWithin, func(ctx context.Context) (err error) {
		seconds, err = r.prom.Number(ctx, spec.EtcdCommitQuery)
		return err
	})
	// The reason has fixed words: the error, with its address, is in prometheus_failures.
	found := "etcd's commit time before the injection is not known"
	reason := found + ", so nothing was broken"
	if err == nil {
		// In steps of 0.1 ms, rounded up, so that a time over the limit never reads
		// as the limit. Whole nanoseconds first, or 7.9 ms would round up to 8.
		tenths := math.Ceil(math.Round(seconds*1e9) / 1e5)
		limit := r.Limits.Overload.EtcdCommitBefore
		found = fmt.Sprintf("99%% of its commits took up to %v in the last 5 minutes, limit %v",
			time.Duration(tenths)*100*time.Microsecond, limit)
		reason = ""
		if seconds > limit.Seconds() {
			reason = "etcd was slow before the injection, so nothing was broken: " + found
		}
	}
	if reason == "" || r.Trial {
		r.say("asked about etcd: %s", found)
		return nil
	}
	r.manifest.StoppedEarly = reason
	r.say("%s", reason)
	return nil
}
