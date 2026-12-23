package record

// The last step: from a folder to an archive and the answer about the run.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// For the snapshot and the copy together.
const saveWithin = 10 * time.Minute

// Summary is OUT/ID.json: the fields of a line of the index of recordings, and
// why the run may not be scored.
type Summary struct {
	Format   int      `json:"format"`
	ID       string   `json:"id"`
	Fault    string   `json:"fault"`
	Trial    bool     `json:"trial"`
	Accepted bool     `json:"accepted"` // no problem, so a trial never is
	Problems []string `json:"problems"`
	Archive  string   `json:"archive"` // file name, next to the .json
	Bytes    int64    `json:"bytes"`
	SHA256   string   `json:"sha256"`
}

func (r *recorder) save(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, saveWithin)
	defer cancel()
	if err := r.snapshot(ctx); err != nil {
		return fmt.Errorf("take the snapshot: %w", err)
	}
	files, err := recording.Files(r.dir)
	if err != nil {
		return err
	}
	r.manifest.Files = files
	if err := writeJSON(filepath.Join(r.dir, "manifest.json"), r.manifest); err != nil {
		return err
	}
	return r.pack()
}

func (r *recorder) snapshot(ctx context.Context) error {
	var name string
	// The time is read again with every try, right before the snapshot it is of.
	// A snapshot may take long to write, so a try has more time than a question.
	err := r.ask(ctx, time.Minute, func(ctx context.Context) (err error) {
		timeCtx, cancel := context.WithTimeout(ctx, answerWithin)
		defer cancel()
		if r.manifest.Times.Snapshot, err = r.prom.Time(timeCtx); err == nil {
			name, err = r.prom.Snapshot(ctx)
		}
		return err
	})
	if err != nil {
		return err
	}
	r.say("copying the snapshot %s", name)
	return r.bed.CopySnapshot(ctx, name, filepath.Join(r.dir, "tsdb"))
}

// pack reads the recording back as a judge would, asks whether it may be scored,
// and writes the archive and ID.json next to the folder.
func (r *recorder) pack() error {
	read, err := recording.Open(r.dir)
	if err != nil {
		return err
	}
	problems := proof.Problems(read, r.Limits)
	id := r.manifest.ID
	r.summary = Summary{
		Format: 1, ID: id, Fault: r.fault.ID, Trial: r.Trial,
		Accepted: len(problems) == 0, Problems: problems, Archive: id + ".tar.gz",
	}
	archive := filepath.Join(r.Out, r.summary.Archive)
	if r.summary.SHA256, err = recording.Pack(r.dir, archive); err != nil {
		return err
	}
	info, err := os.Stat(archive)
	if err != nil {
		return err
	}
	r.summary.Bytes = info.Size()
	return writeJSON(filepath.Join(r.Out, id+".json"), r.summary)
}

// writeJSON writes a file that gets published, so it refuses to write one that
// tells whose machine the run was made on.
func writeJSON(path string, v any) error {
	var text bytes.Buffer
	if err := result.WriteJSON(&text, v); err != nil {
		return err
	}
	home, homeErr := os.UserHomeDir()
	me, userErr := user.Current()
	host, hostErr := os.Hostname()
	if err := errors.Join(homeErr, userErr, hostErr); err != nil {
		return fmt.Errorf("write %s: find out what must not be in it: %w", path, err)
	}
	if what := private(text.String(), home, me.Username, host); what != "" {
		return fmt.Errorf("write %s: refused, it would hold %s", path, what)
	}
	return os.WriteFile(path, text.Bytes(), 0o644)
}

// private names what in text tells whose machine this is, or gives "".
func private(text, home, username, host string) string {
	switch {
	case strings.Contains(text, home):
		return "the home folder"
	// A shorter name is too likely to be a word of its own.
	case len(username) >= 4 && regexp.MustCompile(`\b`+regexp.QuoteMeta(username)+`\b`).MatchString(text):
		return "the user name"
	case strings.Contains(text, host):
		return "the host name"
	}
	return ""
}
