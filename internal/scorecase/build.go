package scorecase

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The injection of every made-up run, or its mark in a quiet run. The other
// times are counted from it.
var injection = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// How long a made-up check takes, and the pause between two steps of a run. Both
// are far under clock_within.
const (
	checkTook = 2 * time.Second
	step      = time.Second
)

// side is one run, as a case writes it.
type side struct {
	Recorded    []string `yaml:"recorded"` // the fault files in the recording
	Bed         string   `yaml:"bed"`
	SetVersion  string   `yaml:"set_version"`
	Trial       bool     `yaml:"trial"`
	Load        load     `yaml:"load"`
	Compared    count    `yaml:"compared"`
	Differences count    `yaml:"differences"`
	Alerts      []alert  `yaml:"alerts"`
}

// load is result.Load with the names that a case writes.
type load struct {
	MissedEvaluations    float64  `yaml:"missed_evaluations"`
	SelfScrapeGapSeconds float64  `yaml:"self_scrape_gap_seconds"`
	CPUWaiting5m         float64  `yaml:"cpu_waiting_5m"`
	EtcdCommit5mSeconds  float64  `yaml:"etcd_commit_5m_seconds"`
	Missing              []string `yaml:"missing"`
}

// finite refuses a number that is not one, such as .nan. A NaN is above no
// limit, so a run with one could pass as not overloaded.
func (l load) finite() error {
	for _, number := range []struct {
		name  string
		value float64
	}{
		{"missed_evaluations", l.MissedEvaluations},
		{"self_scrape_gap_seconds", l.SelfScrapeGapSeconds},
		{"cpu_waiting_5m", l.CPUWaiting5m},
		{"etcd_commit_5m_seconds", l.EtcdCommit5mSeconds},
	} {
		if math.IsNaN(number.value) || math.IsInf(number.value, 0) {
			return fmt.Errorf("load.%s is not a number", number.name)
		}
	}
	return nil
}

type alert struct {
	ID     string            `yaml:"id"`   // how want names it: the alertname, unless two alerts of a run share that
	Rule   string            `yaml:"rule"` // why its rule cannot be judged: missing_metric or look_back
	Labels map[string]string `yaml:"labels"`
	States *string           `yaml:"states"` // "1m pending, 6m firing". "": the rule never became active
}

// count is a whole number from 0 to maxCount. The library would cut 2.9 down to 2.
type count int

// More than a made-up run needs. Each difference takes memory, and a very large
// count would end the reader with a panic.
const maxCount = 1000

// UnmarshalYAML refuses what is not written as such a number.
func (c *count) UnmarshalYAML(node *yaml.Node) error {
	if node.ShortTag() != "!!int" || node.Decode((*int)(c)) != nil || *c < 0 || *c > maxCount {
		return fmt.Errorf("line %d: %q is not a count from 0 to %d", node.Line, node.Value, maxCount)
	}
	return nil
}

// build makes what the scorer is given: the fault file, the run and the quiet
// runs, filled with all that a case does not write.
func build(dir string, w world, limits spec.Limits) (score.Input, error) {
	fault, err := spec.ReadFault(filepath.Join(dir, w.Fault))
	if err != nil {
		return score.Input{}, err
	}
	if len(w.Target) > 0 {
		fault.Target = nil
		for _, text := range w.Target {
			selector, err := spec.ParseSelector(text)
			if err != nil {
				return score.Input{}, err
			}
			fault.Target = append(fault.Target, selector)
		}
	}
	input := score.Input{Fault: fault, Limits: limits}
	if input.Run, err = buildSide(dir, "run", w.Run, limits); err != nil {
		return score.Input{}, err
	}
	quiet := map[string]side{"quiet1": w.Quiet1, "quiet2": w.Quiet2, "quiet3": w.Quiet3, "quiet4": w.Quiet4}
	for _, id := range w.UseQuiet {
		written, ok := quiet[id]
		if !ok {
			return score.Input{}, fmt.Errorf("use_quiet: there is no quiet run %q", id)
		}
		built, err := buildSide(dir, id, written, limits)
		if err != nil {
			return score.Input{}, err
		}
		input.Quiet = append(input.Quiet, built)
	}
	return input, nil
}

// buildSide makes one run. Its id is "run", or the name of a quiet run.
func buildSide(dir, id string, s side, limits spec.Limits) (score.Side, error) {
	if err := s.Load.finite(); err != nil {
		return score.Side{}, fmt.Errorf("%s: %w", id, err)
	}
	var faults []spec.Fault
	for _, path := range s.Recorded {
		fault, err := spec.ReadFault(filepath.Join(dir, path))
		if err != nil {
			return score.Side{}, err
		}
		faults = append(faults, fault)
	}
	recorded := made(id, faults, s, limits)
	replay := result.Replay{
		Format: 1, Recording: id, Set: result.Set{Name: "made-up", SHA256: s.SetVersion},
		// Prometheus had data for a while before the bed was healthy.
		From: recorded.Manifest.Times.Healthy.Add(-30 * time.Minute), To: recorded.LastSample,
		Load: result.Load(s.Load), Rules: []result.Rule{}, Alerts: []result.Alert{},
	}
	if err := addAlerts(&replay, s.Alerts); err != nil {
		return score.Side{}, fmt.Errorf("%s: %w", id, err)
	}
	agreement := result.Agreement{
		Compared: int(s.Compared), Same: s.Differences == 0, Differences: make([]result.Difference, s.Differences),
	}
	return score.Side{Recording: recorded, Replay: replay, Agreement: agreement}, nil
}

// addAlerts gives each alert a rule of its own.
func addAlerts(replay *result.Replay, alerts []alert) error {
	seen := map[string]bool{}
	for _, a := range alerts {
		name := a.Labels["alertname"]
		if name == "" {
			return fmt.Errorf("an alert needs an alertname, in %v", a.Labels)
		}
		// The id is how a case points at an alert, so two may not share one.
		id := cmp.Or(a.ID, name)
		if seen[id] {
			return fmt.Errorf("each alert needs an id of its own, not %q", id)
		}
		seen[id] = true
		if err := addAlert(replay, id, a); err != nil {
			return fmt.Errorf("alert %s: %w", id, err)
		}
	}
	return nil
}

// addAlert adds the rule of an alert and, if it ever became active, its changes.
func addAlert(replay *result.Replay, id string, a alert) error {
	// Left out, it would read like an alert that fires and be one that never did.
	if a.States == nil {
		return errors.New(`states must be written. "" is a rule that never became active`)
	}
	reasons := []result.Reason{}
	switch a.Rule {
	case "":
	case "missing_metric", "look_back":
		reasons = append(reasons, result.Reason{Kind: a.Rule, Text: "made up"})
	default:
		return fmt.Errorf("%q is not why a rule cannot be judged", a.Rule)
	}
	replay.Rules = append(replay.Rules, result.Rule{ID: id, Alert: a.Labels["alertname"],
		Severity: a.Labels["severity"], CannotBeJudged: reasons, Notes: []string{}})
	if *a.States == "" {
		return nil
	}
	changes, err := parseStates(*a.States)
	if err != nil {
		return err
	}
	replay.Alerts = append(replay.Alerts, result.Alert{Rule: id, Labels: a.Labels, Changes: changes})
	return nil
}

// made is the recording of a run that went well, as proof.Problems wants it,
// except where the case says otherwise. "run" is the fault run.
func made(id string, faults []spec.Fault, s side, limits spec.Limits) recording.Recording {
	quiet := id != "run"
	ran, injected, harmed := recording.FaultRef{ID: "quiet"}, injection, "works"
	if !quiet {
		injected, harmed = injection.Add(step), "broken"
		for _, f := range faults { // a fault run has one
			ran = recording.FaultRef{ID: f.ID, ActionSHA256: f.ActionSHA256()}
		}
	}
	windowEnd := injection.Add(limits.Window)
	snapshot := windowEnd.Add(limits.AfterWindow + step) // a step after it was due
	var checks []recording.CheckRun
	for _, f := range faults {
		check := func(moment string, start time.Time, answer string) {
			output := "it works" // what the made-up fault's check prints
			if answer == "broken" {
				output = "it is broken"
			}
			checks = append(checks, recording.CheckRun{Moment: moment, Fault: f.ID, CheckSHA256: f.CheckSHA256(),
				Start: start, End: start.Add(checkTook), Answer: answer, Output: output})
		}
		check("before", injection.Add(-step-checkTook), "works")
		check("after", injected.Add(step), harmed)
		check("end", windowEnd.Add(step), harmed)
	}
	manifest := recording.Manifest{
		Format: 1, ID: id, Trial: s.Trial, Fault: ran, BedSHA256: s.Bed, CommitClean: true, Checks: checks,
		Settings: recording.Settings{
			WarmupSeconds: int(limits.Warmup.Seconds()), WindowSeconds: int(limits.Window.Seconds()),
		},
		Times: recording.Times{
			Healthy:     injection.Add(-limits.Warmup - time.Minute), // a minute more than needed
			InjectStart: injection, InjectEnd: injected, WindowEnd: windowEnd, Snapshot: snapshot,
		},
	}
	return recording.Recording{Manifest: manifest, Faults: faults, LastSample: snapshot}
}

// parseStates reads "1m pending, 6m firing": each part is a time after the injection
// and the state that the alert goes to then.
func parseStates(states string) ([]result.Change, error) {
	var all []result.Change
	for _, part := range strings.Split(states, ",") {
		words := strings.Fields(part)
		if len(words) != 2 || !slices.Contains([]string{"pending", "firing", "inactive"}, words[1]) {
			return nil, fmt.Errorf("%q is not a time and a state", strings.TrimSpace(part))
		}
		after, err := time.ParseDuration(words[0])
		if err != nil {
			return nil, err
		}
		at := injection.Add(after)
		if len(all) > 0 && !at.After(all[len(all)-1].At) {
			return nil, fmt.Errorf("%q is not later than the change before it", strings.TrimSpace(part))
		}
		all = append(all, result.Change{At: at, State: words[1]})
	}
	return all, nil
}
