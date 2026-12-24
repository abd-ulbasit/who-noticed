package record

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The clock of the fake Prometheus is this far ahead of the machine's clock, so
// that a time taken from the wrong one does not fit the others.
const ahead = 2 * time.Minute

// fake is a test bed and its Prometheus in one. Every test runs inside
// synctest, where time passes at once.
type fake struct {
	// What a test changes. Each is asked every time.
	unhealthy func() []string
	check     func(run string) (output string, takes time.Duration)
	silent    func(question string) bool // no answer to this question
	refuse    func(question string) bool // an error at once, not an answer
	reply     func(question, reply string) string
	inject    int           // exit status of the injection
	injects   time.Duration // how long the injection takes

	used, broken bool
	snapshot     time.Time
	named        int64    // the second that the last check named its Pod after
	scripts      []string // every script that ran, in order
	queried      string   // the last query for a number
	queriedAt    time.Time
}

func newFake() *fake {
	f := &fake{
		injects:   time.Second,
		unhealthy: func() []string { return nil },
		silent:    func(string) bool { return false },
		refuse:    func(string) bool { return false },
		reply:     func(_, reply string) string { return reply },
	}
	f.check = func(string) (string, time.Duration) {
		if f.broken {
			return "it is broken", 300 * time.Millisecond
		}
		return "it works", 300 * time.Millisecond
	}
	return f
}

func (f *fake) Healthy(context.Context) ([]string, error) { return f.unhealthy(), nil }

const facts = `{"commit":"0123456789012345678901234567890123456789","commit_clean":true,
"versions":{"kubernetes":"v1.37.0","kind":"v0.33.0","chart":"96.9.4"},
"machine":{"cpus":4,"memory_mib":15989,"run":""},
"settings":{"evaluation_interval_seconds":30,"scrape_interval_seconds":30,"look_back_delta_seconds":300}}`

func (f *fake) Script(_ context.Context, run string, strict bool, limit time.Duration) (string, int, error) {
	f.scripts = append(f.scripts, run)
	switch {
	case strings.Contains(run, "who-noticed-used"):
		if f.used {
			return "mkdir: File exists", 1, nil
		}
		f.used = true
		return "", 0, nil
	case strings.Contains(run, "git rev-parse"):
		return facts, 0, nil
	case run == "break it":
		if !strict {
			return "", 0, errors.New("the injection must stop at its first failing command")
		}
		if f.injects > limit {
			time.Sleep(limit)
			return "", -1, nil
		}
		time.Sleep(f.injects)
		f.broken = f.inject == 0
		return "injected", f.inject, nil
	}
	// What is left is a check. Fault 2's deletes its Pod after a command that
	// fails, so a check must not stop there.
	if strict {
		return "", 0, errors.New("a check must go on after a failed command")
	}
	// A check names its Pod after the second it starts in, as fault 2's does, so
	// a second one in the same second finds the Pod there.
	if second := time.Now().Unix(); second == f.named {
		time.Sleep(300 * time.Millisecond)
		return "already exists", 1, nil
	} else {
		f.named = second
	}
	output, takes := f.check(run)
	if takes > limit {
		time.Sleep(limit)
		return "", -1, nil
	}
	time.Sleep(takes)
	return output, 0, nil
}

func (f *fake) CopySnapshot(_ context.Context, name, dir string) error {
	block := filepath.Join(dir, "01BLOCK")
	if err := os.MkdirAll(block, 0o755); err != nil {
		return err
	}
	meta := fmt.Sprintf(`{"maxTime": %d}`, f.snapshot.UnixMilli()-20)
	return os.WriteFile(filepath.Join(block, "meta.json"), []byte(meta), 0o644)
}

func (f *fake) now() time.Time { return time.Now().Add(ahead) }

func (f *fake) ask(ctx context.Context, question, reply string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		return "", fmt.Errorf("asked for %s without a deadline", question)
	}
	if f.refuse(question) {
		return "", fmt.Errorf("ask for %s: connection refused", question)
	}
	if f.silent(question) {
		<-ctx.Done()
		return "", fmt.Errorf("ask for %s: %w", question, ctx.Err())
	}
	return f.reply(question, reply), nil
}

func (f *fake) Time(ctx context.Context) (time.Time, error) {
	_, err := f.ask(ctx, "time", "")
	return f.now().UTC().Truncate(time.Millisecond), err
}

func (f *fake) Rules(ctx context.Context) ([]byte, error) {
	reply, err := f.ask(ctx, "rules", `{"status":"success","data":{"groups":[{"file":"a.yaml","name":"a","interval":30,
		"rules":[{"type":"alerting","name":"Down","query":"up == 0"}]}]}}`)
	return []byte(reply), err
}

func (f *fake) Metadata(ctx context.Context) ([]byte, error) {
	reply, err := f.ask(ctx, "metadata", `{"status":"success","data":{"up":[]}}`)
	return []byte(reply), err
}

func (f *fake) BuildInfo(ctx context.Context) (string, error) { return f.ask(ctx, "version", "3.17.0") }

func (f *fake) Snapshot(ctx context.Context) (string, error) {
	f.snapshot = f.now()
	return f.ask(ctx, "snapshot", "20261223T000000Z-abc")
}

// Number answers the one query for a number, which is about etcd. A reply that
// is no number is an error, as from prom.Client.
func (f *fake) Number(ctx context.Context, query string) (float64, error) {
	f.queried, f.queriedAt = query, f.now()
	reply, err := f.ask(ctx, "commit", "0.004")
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(reply, 64)
}

// faults writes the fault files 02 and 03 and the quiet run into a folder.
func faults(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"02", "03"} {
		write(id+".yaml", `{format: 1, id: "`+id+`", name: n, breaks: b,
inject: {within: 1m, run: break it},
check: {asks: "Does it work?", within: 3m, run: look at `+id+`, works: it works, broken: it is broken},
target: ['{job="x"}']}`)
	}
	write("quiet.yaml", `{format: 1, id: quiet, name: quiet run, breaks: Nothing.}`)
	return dir
}
