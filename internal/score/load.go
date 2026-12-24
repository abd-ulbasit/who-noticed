package score

// This file reads for Score what the command is told to score. It decides nothing
// about a run. What it cannot read, or what does not belong together, is an
// error, and never a quiet run that is left out without a word.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Job says what to score and where the files are.
type Job struct {
	ID         string // of the recording to score, which is the name of its folder
	Set        string // the rule set to score
	Live       string // the rule set that ran live
	Fault      string // the fault file. Empty: the one in specs/faults for the fault that ran
	Recordings string // folder of the unpacked recordings
	Runs       string // folder of the replay outputs
	Index      string // the list of released recordings
	Limits     spec.Limits
}

// Load reads what Score needs. There is no way to say which quiet runs count: it
// takes all that are in the folder. The note is what the user has to be told
// about what was read, or empty: that there is no index, so nothing says whether
// a quiet run is missing.
func Load(job Job) (Input, string, error) {
	in, note, err := job.load()
	if err != nil {
		return Input{}, "", fmt.Errorf("read what scores %s with the rule set %s: %w", job.ID, job.Set, err)
	}
	return in, note, nil
}

func (job Job) load() (Input, string, error) {
	var none Input
	run, err := openFolder(job.Recordings, job.ID)
	if err != nil {
		return none, "", err
	}
	// It would be its own baseline: all that fired in it would be left out.
	if (spec.Fault{ID: run.Manifest.Fault.ID}).Quiet() {
		return none, "", fmt.Errorf("%s is a quiet run: a quiet run is not scored", job.ID)
	}
	fault, err := job.fault(run.Manifest.Fault.ID)
	if err != nil {
		return none, "", err
	}
	quiet, err := quietRuns(job.Recordings)
	if err != nil {
		return none, "", err
	}
	note, err := job.checkIndex(run.Manifest.BedSHA256, quiet)
	if err != nil {
		return none, "", err
	}
	scored, err := job.side(run)
	if err != nil {
		return none, "", err
	}
	in := Input{Fault: fault, Limits: job.Limits, Run: scored}
	for _, r := range quiet {
		side, err := job.side(r)
		if err != nil {
			return none, "", err
		}
		// Score would refuse it. Replaying again takes seconds, so ask for that.
		if side.Replay.Set.SHA256 != scored.Replay.Set.SHA256 {
			return none, "", fmt.Errorf("quiet run %s and run %s were replayed with other versions of the rule set %s. "+
				"Replay both from the same files. For the quiet run: %s", r.Manifest.ID, job.ID, job.Set, job.replayCommand(r.Manifest.ID, job.Set))
		}
		in.Quiet = append(in.Quiet, side)
	}
	return in, note, nil
}

// openFolder opens the recording in folder/id, which must be the one of that id.
func openFolder(folder, id string) (recording.Recording, error) {
	dir := filepath.Join(folder, id)
	opened, err := recording.Open(dir)
	if err == nil && opened.Manifest.ID != id {
		err = fmt.Errorf("the folder %s holds recording %s", dir, opened.Manifest.ID)
	}
	return opened, err
}

// fault reads the fault file to score against. It must be of the fault that ran,
// or a run could be scored as another fault with the same injection and check.
func (job Job) fault(ran string) (spec.Fault, error) {
	path := job.Fault
	if path == "" {
		path = filepath.Join("specs", "faults", ran+".yaml")
	}
	fault, err := spec.ReadFault(path)
	if err == nil && fault.ID != ran {
		err = fmt.Errorf("%s is the file of fault %q, but the run is of fault %q", path, fault.ID, ran)
	}
	return fault, err
}

// quietRuns opens every quiet run in folder, in the order of their ids.
func quietRuns(folder string) ([]recording.Recording, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var quiet []recording.Recording
	for _, entry := range entries {
		dir := filepath.Join(folder, entry.Name())
		// Stat, so that a link to a folder counts as the folder.
		info, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		// The recorder leaves its archives and reports beside the folders.
		if !info.IsDir() {
			continue
		}
		fault, err := ranFault(filepath.Join(dir, "manifest.json"))
		if err != nil {
			return nil, err
		}
		if !(spec.Fault{ID: fault}).Quiet() {
			continue
		}
		opened, err := openFolder(folder, entry.Name())
		if err != nil {
			return nil, err
		}
		quiet = append(quiet, opened)
	}
	return quiet, nil
}

// ranFault reads which fault a manifest names.
func ranFault(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	manifest, err := recording.ReadManifest(file)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return manifest.Fault.ID, nil
}

// The first line of recordings/index.tsv.
const indexHeader = "id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256"

// checkIndex refuses to go on without a quiet run that has to be there and is
// not. The note says that there is no index.
func (job Job) checkIndex(bed string, quiet []recording.Recording) (string, error) {
	text, err := os.ReadFile(job.Index)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("there is no %s: only the quiet runs in %s count", job.Index, job.Recordings), nil
	}
	if err != nil {
		return "", err
	}
	id, err := notDownloaded(string(text), bed, quiet)
	if err != nil {
		return "", fmt.Errorf("%s %w", job.Index, err)
	}
	if id != "" {
		return "", fmt.Errorf("%s lists %s as an accepted quiet run of this test bed, but it is not in %s. "+
			"Get it: recordings/get.sh %s, which unpacks it into .recordings/%s", job.Index, id, job.Recordings, id, id)
	}
	return "", nil
}

// notDownloaded gives the first accepted quiet run of this test bed that the
// text of the index lists and that is not among quiet, or empty: not downloading
// one may not leave it out. One of another bed could not count, so it need not be
// there.
func notDownloaded(index, bed string, quiet []recording.Recording) (string, error) {
	lines := strings.Split(strings.TrimSuffix(index, "\n"), "\n")
	if lines[0] != indexHeader {
		return "", fmt.Errorf("does not start with the header of the index, %q", indexHeader)
	}
	for i, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		// A line that could not be told apart from an accepted quiet run is refused.
		// An empty id could not be told apart from "nothing is missing".
		if len(fields) != 8 || fields[0] == "" || (fields[2] != "yes" && fields[2] != "no") || fields[7] == "" {
			return "", fmt.Errorf("has a line %d that is not a run: want 8 columns with an id, accepted yes or no, and a bed_sha256", i+2)
		}
		id, fault, accepted, its := fields[0], fields[1], fields[2], fields[7]
		here := slices.ContainsFunc(quiet, func(r recording.Recording) bool { return r.Manifest.ID == id })
		if (spec.Fault{ID: fault}).Quiet() && accepted == "yes" && its == bed && !here {
			return id, nil
		}
	}
	return "", nil
}

// side reads what the replays say about a recording.
func (job Job) side(r recording.Recording) (Side, error) {
	// replay refuses a run without a window end, so do not ask for a replay of one.
	if r.Manifest.Times.WindowEnd.IsZero() {
		return Side{}, fmt.Errorf("recording %s stopped early, so it cannot be replayed and gets no score file: %s",
			r.Manifest.ID, r.Manifest.StoppedEarly)
	}
	scored, err := job.replayOf(r, job.Set)
	if err != nil {
		return Side{}, err
	}
	live, err := job.replayOf(r, job.Live)
	if err != nil {
		return Side{}, err
	}
	// The reader has made sure that there is an agreement exactly if it ran live.
	if !live.RanLive {
		return Side{}, fmt.Errorf("%s: ran_live is false, so it cannot say whether live and replay agree. "+
			"-live must name the set that ran live", job.replayPath(r.Manifest.ID, job.Live))
	}
	return Side{Recording: r, Replay: scored, Agreement: *live.Agreement}, nil
}

func (job Job) replayPath(id, set string) string { return filepath.Join(job.Runs, id, set+".json") }

// replayCommand is what makes a replay output. The scorer does not know where
// the files of a rule set are.
func (job Job) replayCommand(id, set string) string {
	return fmt.Sprintf("noticed replay -recording %s -set %s -rules DIR -recordings %s -runs %s",
		id, set, job.Recordings, job.Runs)
}

// replayOf reads what the replay of a set says about a recording, and refuses one
// that was made of another recording, of another copy of it, or of another set:
// the score file is named after the set asked for, and says the replay's.
func (job Job) replayOf(r recording.Recording, set string) (result.Replay, error) {
	path := job.replayPath(r.Manifest.ID, set)
	replay, err := readReplay(path)
	switch {
	case err != nil:
	case replay.Recording != r.Manifest.ID:
		err = fmt.Errorf("%s is of recording %q", path, replay.Recording)
	case replay.ManifestSHA256 != r.ManifestSHA256:
		err = fmt.Errorf("%s was made from another manifest than the one in %s", path, r.Dir)
	case replay.Set.Name != set:
		err = fmt.Errorf("%s is of rule set %q", path, replay.Set.Name)
	}
	if err != nil {
		return result.Replay{}, fmt.Errorf("%w. To make it: %s", err, job.replayCommand(r.Manifest.ID, set))
	}
	return replay, nil
}

func readReplay(path string) (result.Replay, error) {
	file, err := os.Open(path)
	if err != nil {
		return result.Replay{}, err
	}
	defer file.Close()
	replay, err := result.ReadReplay(file)
	if err != nil {
		return result.Replay{}, fmt.Errorf("%s: %w", path, err)
	}
	return replay, nil
}
