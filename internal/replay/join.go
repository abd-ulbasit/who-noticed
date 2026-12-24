package replay

// The replay of one recording: what Run gives, and beside it what the judge's
// packages say. Nothing is decided here.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/agree"
	"github.com/abd-ulbasit/who-noticed/internal/judgeable"
	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Job says which recording to replay with which rule set, and by which limits.
type Job struct {
	Recordings string // folder of the unpacked recordings
	ID         string // of the recording, which is the name of its folder
	RulesDir   string
	SetName    string
	Limits     spec.Limits
	Strict     bool // see Options.Strict
}

// Recording replays a rule set over one recording: the alerts, the rules that
// cannot be judged, how busy the machine was and, if the set is the one that ran
// live, whether replay and live agree.
func Recording(ctx context.Context, job Job) (result.Replay, error) {
	replay, err := job.run(ctx)
	if err != nil {
		return result.Replay{}, fmt.Errorf("replay recording %s with the rules in %s: %w", job.ID, job.RulesDir, err)
	}
	return replay, nil
}

func (job Job) run(ctx context.Context) (result.Replay, error) {
	var none result.Replay
	dir := filepath.Join(job.Recordings, job.ID)
	opened, err := job.open(dir)
	if err != nil {
		return none, err
	}
	live, announced, err := readReplies(dir)
	if err != nil {
		return none, err
	}
	for _, metric := range job.Limits.OnFailureMetrics {
		announced = append(announced, metric.Name)
	}
	data := filepath.Join(dir, "tsdb")
	// Before the replay, which takes longer: a rule that cannot be worked out ends it.
	findings, err := job.findings(ctx, data, live, announced)
	if err != nil {
		return none, err
	}
	interval := time.Duration(opened.Manifest.Settings.EvaluationIntervalSeconds) * time.Second
	replay, err := Run(ctx, Options{TSDB: data, RulesDir: job.RulesDir, SetName: job.SetName, Live: live,
		Interval: interval, Strict: job.Strict})
	if err != nil {
		return none, err
	}
	replay.Recording, replay.ManifestSHA256 = opened.Manifest.ID, opened.ManifestSHA256
	times := opened.Manifest.Times
	job.addFindings(replay.Rules, findings, times.InjectStart.Sub(replay.From))
	return replay, job.addMeasured(ctx, &replay, data, times)
}

// addMeasured adds what the recording itself says about the run: how busy the
// machine was, and how the live alerts compare with the replayed ones.
func (job Job) addMeasured(ctx context.Context, replay *result.Replay, data string, times recording.Times) (err error) {
	// Not from before the first sample, where every scrape would look missed.
	from := times.InjectStart.Add(-job.Limits.Overload.Before)
	if from.Before(replay.From) {
		from = replay.From
	}
	if replay.Load, err = Numbers(ctx, data, from, times.WindowEnd); err != nil {
		return err
	}
	if !replay.RanLive {
		return nil
	}
	alerts, err := LiveAlerts(ctx, data, replay.From, replay.To)
	if err != nil {
		return err
	}
	agreement := agree.Compare(alerts, replay.Alerts, times.InjectStart, times.WindowEnd, replay.To,
		job.Limits.AgreeWithin)
	replay.Agreement = &agreement
	return nil
}

// open checks the files of the recording, and that it can be replayed at all.
func (job Job) open(dir string) (recording.Recording, error) {
	opened, err := recording.Open(dir)
	if err != nil {
		return recording.Recording{}, err
	}
	switch m := opened.Manifest; {
	// The output is filed under the folder's name, and says the manifest's.
	case m.ID != job.ID:
		return recording.Recording{}, fmt.Errorf("the folder %s holds recording %s", dir, m.ID)
	case m.Times.WindowEnd.IsZero():
		return recording.Recording{}, fmt.Errorf("the recording has no window_end (stopped early: %s)", m.StoppedEarly)
	}
	return opened, nil
}

// readReplies reads what Prometheus said: the rules it ran, and the names of the
// metrics that were announced before the injection and at the end.
func readReplies(dir string) (live recording.Rules, announced []string, err error) {
	err = readReply(filepath.Join(dir, "rules.json"), func(r io.Reader) (err error) {
		live, err = recording.ReadRules(r)
		return err
	})
	// Both: a metric of a target that is gone at the end was announced before.
	for _, name := range []string{"metadata-before.json", "metadata-end.json"} {
		if err != nil {
			break
		}
		err = readReply(filepath.Join(dir, name), func(r io.Reader) error {
			names, err := recording.ReadMetadataNames(r)
			announced = append(announced, names...)
			return err
		})
	}
	return live, announced, err
}

// readReply opens a saved reply and parses it.
func readReply(path string, parse func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := parse(file); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// findings asks, for every alert rule of the set, what stands in its way.
func (job Job) findings(ctx context.Context, data string, live recording.Rules, announced []string) (
	map[string]judgeable.Finding, error) {
	set, err := ReadSet(job.RulesDir)
	if err != nil {
		return nil, err
	}
	series, err := MetricNames(ctx, data, live)
	if err != nil {
		return nil, err
	}
	findings, err := judgeable.Check(set.Rules, series, announced, job.Limits.LookBack)
	if err != nil {
		return nil, fmt.Errorf("work out which rules can be judged: %w", err)
	}
	return findings, nil
}

// addFindings puts each finding beside its rule. before is how much the
// recording has before the injection.
func (job Job) addFindings(rules []result.Rule, findings map[string]judgeable.Finding, before time.Duration) {
	for i := range rules {
		rule := &rules[i]
		finding := findings[rule.ID]
		rule.CannotBeJudged = finding.Reasons
		wait := time.Duration(rule.ForSeconds * float64(time.Second))
		rule.Notes = append(rule.Notes, judgeable.Notes(finding, wait, before, job.Limits.Window)...)
	}
}
