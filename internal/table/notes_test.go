package table_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/table"
)

// said is what stands below the table for one recording and rule set: the lists
// of its score file.
type said struct {
	quiet []string // the quiet runs used, and each refused one with each reason
	rules []string // the rules that cannot be judged
	notes []string // every other line
}

// wantSaid is what has to stand there, from the score alone.
func wantSaid(s result.Score) said {
	var want said
	add := func(list *[]string, format string, args ...any) { *list = append(*list, fmt.Sprintf(format, args...)) }
	for _, id := range s.QuietUsed {
		add(&want.quiet, "used: %s", id)
	}
	if len(s.QuietUsed) == 0 {
		add(&want.quiet, "no quiet run used")
	}
	for _, q := range s.QuietRefused {
		for _, r := range q.Reasons {
			add(&want.quiet, "refused: %s, %s: %s", q.ID, r.Kind, r.Text)
		}
	}
	for _, u := range s.CannotBeJudged {
		var why []string
		for _, r := range u.Why {
			why = append(why, r.Text)
		}
		add(&want.rules, "%s (rule %s): %s", u.Alert, u.Rule, strings.Join(why, "; "))
	}
	if s.Scored && len(s.CannotBeJudged) == 0 {
		add(&want.rules, "none")
	}
	if s.VerdictIfPendingCounted != s.Verdict {
		add(&want.notes, `\* would be "%s" if alerts that were only pending in a quiet run counted as known`,
			words(s.VerdictIfPendingCounted))
	}
	if s.TargetChanged {
		add(&want.notes, "the target was changed after the recording")
	}
	for _, p := range s.Problems {
		add(&want.notes, "not scored, %s: %s", p.Kind, p.Text)
	}
	if s.Verdict == "unjudged" {
		add(&want.notes, "nothing new fired, but a rule that cannot be judged matched the target or a consequence")
	}
	if s.UnjudgedMatch != nil && (s.Verdict == "symptom" || s.Verdict == "misleading") {
		add(&want.notes, "a rule that cannot be judged matched the target or a consequence: %s", s.UnjudgedMatch.Alert)
	}
	if s.Verdict == "misleading" {
		for _, a := range s.New {
			add(&want.notes, "new alert: %s, severity %s, minutes %d", a.Labels["alertname"], a.Severity,
				int(a.Seconds)/60)
		}
	}
	return want
}

func words(verdict string) string {
	if long, ok := map[string]string{"named": "named it", "unjudged": "cannot be judged"}[verdict]; ok {
		return long
	}
	return verdict
}

// world is what most made-up scores of one table agree on, so that some things
// hold for all recordings and some for a few.
type world struct {
	random *rand.Rand
	quiet  map[string][]string // the usual reasons to refuse each quiet run, none if it is used
}

func (w world) chance(percent int) bool { return w.random.IntN(100) < percent }

func (w world) pick(from ...string) string { return from[w.random.IntN(len(from))] }

// reasons are why one score refuses a quiet run, if it does. The text of a check
// names the fault, so it cannot be the same for two faults.
func (w world) reasons(fault string) []string {
	if w.chance(50) {
		return nil
	}
	var reasons []string
	for _, reason := range []string{"bed|another test bed", "check|no check of fault " + fault,
		"overload|" + w.pick("made-up load 1", "made-up load 2"), "set|another version of the rule set"} {
		if w.chance(35) {
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

func (w world) quietRuns(s *result.Score) {
	if w.chance(8) {
		return // a recording without quiet runs
	}
	for _, id := range []string{"quiet-1", "quiet-2", "quiet-3", "quiet-4", "quiet-5"} {
		why := w.quiet[id]
		if w.chance(20) {
			why = w.reasons(s.Fault)
		}
		if why == nil {
			s.QuietUsed = append(s.QuietUsed, id)
			continue
		}
		refused := result.Refused{ID: id}
		for _, reason := range why {
			kind, text, _ := strings.Cut(reason, "|")
			refused.Reasons = append(refused.Reasons, result.Reason{Kind: kind, Text: text})
		}
		s.QuietRefused = append(s.QuietRefused, refused)
	}
}

// rules gives a score the rules that cannot be judged. One alert name is in two
// rules, and set-none has no such rule at all.
func (w world) rules(s *result.Score) {
	if s.Set.Name == "set-none" {
		return
	}
	for i, alert := range []string{"MadeUpTwice", "MadeUpTwice", "MadeUpDay", "MadeUpData"} {
		if w.chance(15) {
			continue
		}
		why := []string{"looks back 24h"}
		if w.chance(20) {
			why = []string{"no metric made_up_total", w.pick("looks back 24h", "looks back 48h")}
		}
		s.CannotBeJudged = append(s.CannotBeJudged, unjudged(alert, fmt.Sprintf("made-up.yaml/group/%d", i), why...))
	}
}

// verdict gives a score what stands in the part of one recording.
func (w world) verdict(s *result.Score) {
	s.Verdict = w.pick("named", "symptom", "misleading", "silent", "unjudged")
	s.VerdictIfPendingCounted = s.Verdict
	if w.chance(20) {
		s.VerdictIfPendingCounted = w.pick("named", "symptom", "silent", "unjudged")
	}
	s.TargetChanged = w.chance(15)
	if w.chance(30) {
		s.UnjudgedMatch = earned(w.pick("MadeUpTwice", "MadeUpDay"), "warning", 60)
	}
	// Two of them can read the same: their labels are not shown.
	for range w.random.IntN(4) {
		s.New = append(s.New, fresh(w.pick("MadeUpNew", "MadeUpTwice"), "warning", float64(60*w.random.IntN(2))))
	}
}

// madeUpScores is several faults, test beds, rule sets and recordings, some not scored.
func madeUpScores(random *rand.Rand) []result.Score {
	w := world{random: random, quiet: map[string][]string{}}
	for _, id := range []string{"quiet-1", "quiet-2", "quiet-3", "quiet-4", "quiet-5"} {
		w.quiet[id] = w.reasons("91")
	}
	var scores []result.Score
	for _, fault := range []string{"91", "92", "93"}[:1+random.IntN(3)] {
		for n := range 1 + random.IntN(4) {
			run, bed := fmt.Sprintf("%s-made-%d", fault, n), w.pick("bed-new", "bed-new", "bed-old")
			isScored, sets := w.chance(75), []string{"set-a", "set-b", "set-none"}
			for _, set := range sets[:1+random.IntN(3)] {
				s := made(fault, set, run, "")
				s.BedSHA256, s.QuietUsed, s.Scored = bed, []string{}, isScored
				w.quietRuns(&s)
				if isScored {
					w.rules(&s)
					w.verdict(&s)
				} else {
					s.Problems = []result.Reason{{Kind: "overload", Text: "made-up load of " + run}}
					if w.chance(30) {
						s.Problems = append(s.Problems, result.Reason{Kind: "agreement", Text: "live and replay differ"})
					}
				}
				scores = append(scores, s)
			}
		}
	}
	return scores
}

// Nothing is lost below the table, and nothing is claimed for a recording that
// its score file does not say.
func TestTheTextBelowTheTableSaysWhatTheScoreFilesSay(t *testing.T) {
	seed := rand.Uint64()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	for round := range 500 {
		scores := madeUpScores(random)
		markdown, _ := render(t, table.Table{Scores: scores})
		r := takeApart(t, markdown)
		for _, s := range scores {
			want, got := wantSaid(s), r.of(s.Recording, s.Set.Name)
			for name, lists := range map[string][2][]string{
				"quiet runs": {got.quiet, want.quiet},
				"rules":      {got.rules, want.rules},
				"notes":      {got.notes, want.notes},
			} {
				slices.Sort(lists[0])
				slices.Sort(lists[1])
				if !slices.Equal(lists[0], lists[1]) {
					t.Errorf("%s of %s, %s: the text says\n%q\nthe score file says\n%q", name, s.Recording, s.Set.Name,
						lists[0], lists[1])
				}
			}
			if bed := r.beds[s.Recording]; bed != s.BedSHA256 {
				t.Errorf("%s is named under test bed %q, it is of %q", s.Recording, bed, s.BedSHA256)
			}
			if fault := r.faults[s.Recording]; fault != "" && fault != s.Fault {
				t.Errorf("%s is named under fault %q, it is of %q", s.Recording, fault, s.Fault)
			}
			listed := slices.DeleteFunc(slices.Clone(got.rules), func(rule string) bool { return rule == "none" })
			if count := r.counts[s.Recording+" / "+s.Set.Name]; s.Scored && count != strconv.Itoa(len(listed)) {
				t.Errorf("%s, %s: %d rules listed, the column has %s", s.Recording, s.Set.Name, len(listed), count)
			}
		}
		scored := map[string][]string{}
		for _, s := range scores {
			if s.Scored {
				scored[s.Set.Name] = append(scored[s.Set.Name], s.Recording)
			}
		}
		for _, ids := range scored {
			slices.Sort(ids)
		}
		if !maps.EqualFunc(r.scored, scored, slices.Equal) {
			t.Errorf("named as scored %v, scored are %v", r.scored, scored)
		}
		if len(r.got) != len(scores) {
			t.Errorf("the text speaks of %d recordings and rule sets, there are %d", len(r.got), len(scores))
		}
		random.Shuffle(len(scores), func(i, j int) { scores[i], scores[j] = scores[j], scores[i] })
		if again, _ := render(t, table.Table{Scores: scores}); again != markdown {
			t.Error("the text depends on the order of the scores")
		}
		if t.Failed() {
			t.Fatalf("seed %d, round %d, the text:\n%s", seed, round, markdown)
		}
	}
}

// Only a scored run has a list of rules that cannot be judged. "noticed score"
// writes none for any other, and a list that is there all the same is not shown,
// as "rules not judged" has "-" for that run.
func TestARunThatIsNotScoredHasNoListOfRules(t *testing.T) {
	unscored := made("91", "set-a", "91-made-1", "")
	unscored.Scored = false
	unscored.CannotBeJudged = []result.Unjudged{unjudged("MadeUpDay", "made-up.yaml/group/1", "looks back 24h")}

	alone, _ := render(t, table.Table{Scores: []result.Score{unscored}})
	if strings.Contains(alone, "### Rules of") || strings.Contains(alone, "MadeUpDay") {
		t.Errorf("a set without a scored recording has a list of rules:\n%s", alone)
	}
	scored := made("91", "set-a", "91-made-0", "silent")
	both, _ := render(t, table.Table{Scores: []result.Score{scored, unscored}})
	_, list, _ := strings.Cut(both, "### Rules of set-a that cannot be judged\n")
	want := "\nA rule with nothing under it holds for every scored recording of this set: 91-made-0\n\n- none\n"
	if list != want {
		t.Errorf("the list of set-a is\n%q\nwant\n%q", list, want)
	}
}
