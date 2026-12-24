package record

// Questions to Prometheus: three tries, and every failure written down. Its
// clock is the clock of the run.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// Prometheus is what the recorder asks the server. prom.Client is the real one.
type Prometheus interface {
	Time(ctx context.Context) (time.Time, error)
	Rules(ctx context.Context) ([]byte, error)
	Metadata(ctx context.Context) ([]byte, error)
	BuildInfo(ctx context.Context) (string, error)
	Number(ctx context.Context, query string) (float64, error)
	Snapshot(ctx context.Context) (string, error)
}

const (
	tries        = 3
	answerWithin = 5 * time.Second // for one try, and the least time from one try to the next
)

// ask puts a question up to three times, each time with a deadline. prom.Client
// sets no time limit and never asks twice itself.
func (r *recorder) ask(ctx context.Context, within time.Duration, question func(context.Context) error) error {
	for try := 1; ; try++ {
		next := time.After(answerWithin)
		tryCtx, cancel := context.WithTimeout(ctx, within)
		err := question(tryCtx)
		cancel()
		if err == nil {
			return nil
		}
		// By this machine's clock: Prometheus, whose clock counts, did not answer.
		r.manifest.PrometheusFailures = append(r.manifest.PrometheusFailures,
			recording.Failure{Time: time.Now(), Error: err.Error()})
		r.say("try %d: %v", try, err)
		if try == tries {
			return fmt.Errorf("%d tries: %w", tries, err)
		}
		<-next
	}
}

// now is the time by the clock of Prometheus.
func (r *recorder) now(ctx context.Context) (now time.Time, err error) {
	err = r.ask(ctx, answerWithin, func(ctx context.Context) (err error) {
		now, err = r.prom.Time(ctx)
		return err
	})
	return now, err
}

// waitUntil asks for the time every 10 seconds until the clock of Prometheus
// says until, which is at most "left" away. Silence does not end the wait, as
// long as Prometheus answers again within a minute after that.
func (r *recorder) waitUntil(ctx context.Context, until time.Time, left time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, left+time.Minute)
	defer cancel()
	for {
		wait := 10 * time.Second
		now, err := r.now(ctx)
		if err == nil {
			// The last wait is exactly what is left: what follows must not be late.
			wait = min(wait, until.Sub(now))
			if wait <= 0 {
				return nil
			}
		}
		if ended := pause(ctx, wait); ended != nil {
			return fmt.Errorf("wait until %s: %w, last answer: %v", until.Format(time.RFC3339), ended, err)
		}
	}
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// keep saves a reply of Prometheus in the recording, byte for byte. A reply that
// check cannot read counts as no answer, so it is found while there is still
// time to ask again, and not when the recording is judged.
func (r *recorder) keep(ctx context.Context, name string,
	get func(context.Context) ([]byte, error), check func(io.Reader) error,
) error {
	var reply []byte
	err := r.ask(ctx, answerWithin, func(ctx context.Context) (err error) {
		if reply, err = get(ctx); err == nil {
			err = check(bytes.NewReader(reply))
		}
		return err
	})
	if err == nil {
		err = os.WriteFile(filepath.Join(r.dir, name), reply, 0o644)
	}
	if err != nil {
		return fmt.Errorf("save %s: %w", name, err)
	}
	return nil
}

func (r *recorder) keepMetadata(ctx context.Context, name string) error {
	return r.keep(ctx, name, r.prom.Metadata, func(reply io.Reader) error {
		_, err := recording.ReadMetadataNames(reply)
		return err
	})
}
