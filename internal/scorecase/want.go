package scorecase

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
)

// Want is what a case expects of a score. Alerts, rules and quiet runs are named
// by their ids. A run that must not be scored says only NotScored and QuietRefused.
type Want struct {
	NotScored               []string            `yaml:"not_scored"` // the kinds of problem, in order
	Verdict                 string              `yaml:"verdict"`
	EarnedBy                string              `yaml:"earned_by"` // "none" if no alert did
	After                   string              `yaml:"after"`     // of EarnedBy, or "none"
	AnyCriticalAfter        string              `yaml:"any_critical_after"`
	VerdictIfPendingCounted string              `yaml:"verdict_if_pending_counted"`
	New                     map[string]string   `yaml:"new"` // id to target, consequence or other
	UnjudgedMatch           string              `yaml:"unjudged_match"`
	TargetChanged           *bool               `yaml:"target_changed"`
	LeftOut                 map[string]string   `yaml:"left_out"` // id to why
	CannotBeJudged          []string            `yaml:"cannot_be_judged"`
	QuietRefused            map[string][]string `yaml:"quiet_refused"` // id to kinds of reason

	// Not written in a case: they follow from the rest of it.
	scored    bool
	severity  string // of EarnedBy, "" if no alert did
	compared  int
	quietUsed []string
}

// Added to what New says of an alert that was pending in a quiet run.
const pendingMark = ", pending in a quiet run"

// complete refuses a want that leaves an answer out, because that answer would
// not be checked. Then it fills in what the case does not write.
func (w *Want) complete(in score.Input) error {
	w.scored = len(w.NotScored) == 0
	for _, answer := range []struct {
		name    string
		written bool
	}{
		{"verdict", w.Verdict != ""},
		{"earned_by", w.EarnedBy != ""},
		{"after", w.After != ""},
		{"any_critical_after", w.AnyCriticalAfter != ""},
		{"verdict_if_pending_counted", w.VerdictIfPendingCounted != ""},
		{"new", w.New != nil},
		{"unjudged_match", w.UnjudgedMatch != ""},
		{"target_changed", w.TargetChanged != nil},
		{"left_out", w.LeftOut != nil},
		{"cannot_be_judged", w.CannotBeJudged != nil},
	} {
		switch {
		case w.scored && !answer.written:
			return fmt.Errorf("want.%s must be there", answer.name)
		case !w.scored && answer.written:
			return fmt.Errorf("want.%s must be left out: the run is not scored", answer.name)
		}
	}
	if w.QuietRefused == nil {
		return fmt.Errorf("want.quiet_refused must be there")
	}
	if !w.scored {
		w.EarnedBy, w.After, w.AnyCriticalAfter, w.UnjudgedMatch = "none", "none", "none", "none"
		w.TargetChanged = new(bool)
	}
	for _, text := range []*string{&w.After, &w.AnyCriticalAfter} {
		if *text == "none" {
			continue
		}
		after, err := time.ParseDuration(*text)
		if err != nil {
			return fmt.Errorf("want: %w", err)
		}
		*text = after.String() // so that 12m and 720s read the same
	}
	if w.EarnedBy != "none" {
		severity, err := severityOf(in.Run.Replay.Alerts, w.EarnedBy)
		if err != nil {
			return err
		}
		w.severity = severity
	}
	if err := w.namesRules(in.Run.Replay.Rules); err != nil {
		return err
	}
	slices.Sort(w.CannotBeJudged) // rules have no order of their own
	w.compared = in.Run.Agreement.Compared
	w.quietUsed = used(in.Quiet, w.QuietRefused)
	return nil
}

// namesRules refuses a name that is no rule of the run. A mistyped one would be
// an answer that no scorer can give.
func (w Want) namesRules(rules []result.Rule) error {
	for _, field := range []struct {
		name string
		ids  []string
	}{
		{"new", slices.Sorted(maps.Keys(w.New))},
		{"left_out", slices.Sorted(maps.Keys(w.LeftOut))},
		{"cannot_be_judged", w.CannotBeJudged},
		{"unjudged_match", []string{w.UnjudgedMatch}},
	} {
		for _, id := range field.ids {
			known := slices.ContainsFunc(rules, func(r result.Rule) bool { return r.ID == id })
			if !known && !(field.name == "unjudged_match" && id == "none") {
				return fmt.Errorf("want.%s: the run has no rule %q", field.name, id)
			}
		}
	}
	return nil
}

// severityOf is the severity of the alert with this id, which a verdict that
// rests on it has to show. specs/README.md: "unset" if it has none.
func severityOf(alerts []result.Alert, id string) (string, error) {
	for _, a := range alerts {
		if a.Rule == id {
			return cmp.Or(a.Labels["severity"], "unset"), nil
		}
	}
	return "", fmt.Errorf("want.earned_by: the run has no alert %q", id)
}

// used is every quiet run given but the refused ones, as all that fit are used.
func used(quiet []score.Side, refused map[string][]string) []string {
	var ids []string
	for _, run := range quiet {
		ids = append(ids, run.Recording.Manifest.ID)
	}
	for id := range refused {
		if i := slices.Index(ids, id); i >= 0 {
			ids = slices.Delete(ids, i, i+1)
		}
	}
	slices.Sort(ids)
	return ids
}

// Differences says where a score is not what the case expects. Empty: as
// expected. Both are written out as the same lines, and compared line by line.
func (c Case) Differences(got result.Score) []string {
	want, have := c.Want.lines(), answers(got).lines()
	var differences []string
	for i := range want {
		if have[i] != want[i] {
			differences = append(differences, fmt.Sprintf("got %s, want %s", have[i], want[i]))
		}
	}
	return differences
}

// lines is one line for each answer. fmt prints a map in the order of its keys.
func (w Want) lines() []string {
	return []string{
		fmt.Sprintf("scored: %t", w.scored),
		fmt.Sprintf("not_scored: %q", w.NotScored),
		fmt.Sprintf("verdict: %q", w.Verdict),
		fmt.Sprintf("earned_by: %q", w.EarnedBy),
		fmt.Sprintf("severity of earned_by: %q", w.severity),
		fmt.Sprintf("after: %q", w.After),
		fmt.Sprintf("any_critical_after: %q", w.AnyCriticalAfter),
		fmt.Sprintf("verdict_if_pending_counted: %q", w.VerdictIfPendingCounted),
		fmt.Sprintf("new: %q", w.New),
		fmt.Sprintf("unjudged_match: %q", w.UnjudgedMatch),
		fmt.Sprintf("target_changed: %t", *w.TargetChanged),
		fmt.Sprintf("left_out: %q", w.LeftOut),
		fmt.Sprintf("cannot_be_judged: %q", w.CannotBeJudged),
		fmt.Sprintf("quiet_refused: %q", w.QuietRefused),
		fmt.Sprintf("quiet_used: %q", w.quietUsed),
		fmt.Sprintf("compared: %d", w.compared),
	}
}

// answers writes a score in the form of a Want.
func answers(got result.Score) Want {
	w := Want{
		Verdict: got.Verdict, VerdictIfPendingCounted: got.VerdictIfPendingCounted,
		EarnedBy: "none", After: "none", AnyCriticalAfter: "none", UnjudgedMatch: "none",
		TargetChanged: &got.TargetChanged,
		New:           map[string]string{}, LeftOut: map[string]string{}, QuietRefused: map[string][]string{},
		scored: got.Scored, compared: got.Compared, quietUsed: slices.Sorted(slices.Values(got.QuietUsed)),
	}
	for _, problem := range got.Problems {
		w.NotScored = append(w.NotScored, problem.Kind)
	}
	w.NotScored = slices.Compact(w.NotScored) // one kind may have several texts
	if got.EarnedBy != nil {
		w.EarnedBy, w.After = got.EarnedBy.Rule, duration(got.EarnedBy.Seconds)
		w.severity = got.EarnedBy.Severity
	}
	if got.AnyCriticalSeconds != nil {
		w.AnyCriticalAfter = duration(*got.AnyCriticalSeconds)
	}
	if got.UnjudgedMatch != nil {
		w.UnjudgedMatch = got.UnjudgedMatch.Rule
	}
	for _, n := range got.New {
		if n.PendingInQuietRun {
			n.Is += pendingMark
		}
		add(w.New, n.Rule, n.Is)
	}
	for _, left := range got.LeftOut {
		add(w.LeftOut, left.Rule, left.Why)
	}
	for _, rule := range got.CannotBeJudged {
		w.CannotBeJudged = append(w.CannotBeJudged, rule.Rule)
	}
	slices.Sort(w.CannotBeJudged)
	for _, refused := range got.QuietRefused {
		var kinds []string
		for _, reason := range refused.Reasons {
			kinds = append(kinds, reason.Kind)
		}
		w.QuietRefused[refused.ID] = append(w.QuietRefused[refused.ID], slices.Compact(kinds)...)
	}
	return w
}

// add puts text under id. A second text for an id is added to the first, so that
// an alert that is listed twice shows.
func add(list map[string]string, id, text string) {
	if first, twice := list[id]; twice {
		text = first + " and " + text
	}
	list[id] = text
}

// duration writes seconds, exact to the millisecond, as 12m0s.
func duration(seconds float64) string {
	return (time.Duration(math.Round(seconds*1000)) * time.Millisecond).String()
}
