package blindspot

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Every alert name and number here is made up.

func limits(t *testing.T) spec.Limits {
	t.Helper()
	l, err := spec.ReadLimits("../../specs/limits.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// relevant is made from a made-up fault file, as Read makes it from one of theirs.
func relevant(t *testing.T) Relevant {
	t.Helper()
	_, r, err := parseFault([]byte(`
id: made-up
relevant:
  - alertname: "MadeUp.*|Watchdog|InfoInhibitor"
  - labels: {team: "made-up"}
  - alertname: Exact
    labels: {zone: "a|b", part: ""}
`))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func alert(seconds float64, name string) result.NewAlert {
	return result.NewAlert{Seconds: seconds, Labels: map[string]string{"alertname": name}}
}

func labelled(labels map[string]string) result.NewAlert {
	return result.NewAlert{Seconds: 60, Labels: labels}
}

func score(alerts ...result.NewAlert) result.Score { return result.Score{Scored: true, New: alerts} }

// fired, quiet and invalid are one result file of theirs each.
func fired(name string, seconds int) Trial {
	return Trial{Valid: true, Fired: true, Alert: name, After: time.Duration(seconds) * time.Second}
}

var (
	quiet   = Trial{Valid: true}
	invalid = Trial{}
)

func TestCompare(t *testing.T) {
	one := []Trial{fired("MadeUpDown", 742)}
	at600 := score(alert(742, "MadeUpDown"))
	early := []Trial{fired("MadeUpDown", 1800)}
	for _, test := range []struct {
		name   string
		trials []Trial
		ours   result.Score
		want   string
	}{
		{"both silent", []Trial{quiet, quiet, quiet}, score(), ""},
		{"silent there, an alert of ours that is not relevant", []Trial{quiet}, score(alert(60, "Other")), ""},
		{"both fire and agree", one, at600, ""},
		{"only there", one, score(), firedThereOnly},
		{"only here", []Trial{quiet}, at600, firedHereOnly},
		{"another name", one, score(alert(742, "MadeUpSlow")), otherName},
		{"5 minutes later", one, score(alert(1042, "MadeUpDown")), ""},
		{"5 minutes and 1 ms later", one, score(alert(1042.001, "MadeUpDown")), tooFarApart},
		{"5 minutes earlier", one, score(alert(442, "MadeUpDown")), ""},
		{"5 minutes and 1 ms earlier", one, score(alert(441.999, "MadeUpDown")), tooFarApart},
		{"ours at 30:00.000 counts", early, score(alert(1800, "MadeUpDown")), ""},
		{"ours at 30:00.001 does not", early, score(alert(1800.001, "MadeUpDown")), firedThereOnly},
		// The median of 100, 500 and 1400 is 500, and their mean is not.
		{"median of an odd number", []Trial{fired("MadeUpDown", 100), fired("MadeUpDown", 1400), fired("MadeUpDown", 500)},
			score(alert(800, "MadeUpDown")), ""},
		// The median of 100, 401, 742 and 1500 is 571.5.
		{"median of an even number, at the edge", []Trial{fired("MadeUpDown", 742), fired("MadeUpDown", 100),
			fired("MadeUpDown", 1500), fired("MadeUpDown", 401)}, score(alert(871.5, "MadeUpDown")), ""},
		{"median of an even number, over it", []Trial{fired("MadeUpDown", 742), fired("MadeUpDown", 100),
			fired("MadeUpDown", 1500), fired("MadeUpDown", 401)}, score(alert(871.501, "MadeUpDown")), tooFarApart},
		// The median of all four is 500. That of the two with the common name is 100.
		{"their time is of all that fired, whatever the name", []Trial{fired("MadeUpDown", 100),
			fired("MadeUpDown", 100), fired("MadeUpSlow", 900), fired("Other", 1000)},
			score(alert(800, "MadeUpDown")), ""},
		{"a trial that is not valid is left out", []Trial{invalid, invalid, fired("MadeUpDown", 742)}, at600, ""},
		{"2 of 4 is not more than half", []Trial{fired("MadeUpDown", 742), fired("MadeUpDown", 742), quiet, quiet},
			score(), ""},
		{"3 of 5 is", []Trial{fired("MadeUpDown", 742), fired("MadeUpDown", 742), fired("MadeUpDown", 742), quiet, quiet},
			score(), firedThereOnly},
		{"two names equally common", []Trial{fired("MadeUpDown", 742), fired("MadeUpSlow", 742)}, at600, noCommonName},
		{"the most common of three", []Trial{fired("MadeUpSlow", 742), fired("MadeUpDown", 742), fired("Other", 742),
			fired("MadeUpDown", 742)}, at600, ""},
		{"two names are level, then one passes them", []Trial{fired("MadeUpSlow", 742), fired("Other", 742),
			fired("MadeUpDown", 742), fired("MadeUpDown", 742)}, at600, ""},
		{"no valid trial", []Trial{invalid}, score(), noValidTrial},
		{"the earliest relevant one is ours", one, score(alert(400, "Other"), alert(500, "MadeUpDown"),
			alert(742, "MadeUpSlow")), ""},
		// The scorer writes New in the order in which an alert earns a verdict.
		{"two at the same millisecond", one, score(alert(742, "MadeUpSlow"), alert(742, "MadeUpDown")), otherName},
		{"Watchdog and InfoInhibitor are never relevant", []Trial{quiet},
			score(alert(60, "Watchdog"), alert(60, "InfoInhibitor")), ""},
		{"a pattern that fits a part of a name", []Trial{quiet}, score(alert(60, "NotMadeUpDown")), ""},
		{"a pattern that fits a part of a label", []Trial{quiet},
			score(labelled(map[string]string{"alertname": "Other", "team": "made-up-too"})), ""},
		{"a label alone is enough", []Trial{quiet},
			score(labelled(map[string]string{"alertname": "Other", "team": "made-up"})), firedHereOnly},
		{"a missing label fits an empty pattern", []Trial{quiet},
			score(labelled(map[string]string{"alertname": "Exact", "zone": "b"})), firedHereOnly},
		{"a label that is there does not", []Trial{quiet},
			score(labelled(map[string]string{"alertname": "Exact", "zone": "b", "part": "x"})), ""},
		{"a missing label does not fit a pattern", []Trial{quiet},
			score(labelled(map[string]string{"alertname": "Exact"})), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := Compare(test.trials, relevant(t), test.ours, limits(t)); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

// Other keys of limits.yaml have the same number as blindspot.median_within, so
// the real file cannot tell which one is read.
func TestCompareTakesTheTimeFromMedianWithin(t *testing.T) {
	l := limits(t)
	l.BlindSpot.MedianWithin = 2 * time.Minute
	l.RepeatWithin = time.Hour
	for seconds, want := range map[float64]string{862: "", 862.001: tooFarApart} {
		got := Compare([]Trial{fired("MadeUpDown", 742)}, relevant(t), score(alert(seconds, "MadeUpDown")), l)
		if got != want {
			t.Errorf("ours at %v s: got %q, want %q", seconds, got, want)
		}
	}
}

// of is our score of a made-up recording with a made-up set.
func of(recording, set string, scored bool, alerts ...result.NewAlert) result.Score {
	return result.Score{Fault: "91", Recording: recording, BedSHA256: "made-up-bed",
		Set: result.Set{Name: set, SHA256: "made-up-" + set}, Scored: scored, New: alerts}
}

func madeUpCase() Case {
	return Case{Fault: "91", Trials: map[string][]Trial{
		"first-set":  {fired("MadeUpDown", 742)},
		"second-set": {quiet},
	}}
}

func TestFault(t *testing.T) {
	down := alert(742, "MadeUpDown")
	other := result.Score{Fault: "92", Recording: "of another fault", Scored: true}
	for _, test := range []struct {
		name   string
		scores []result.Score
		answer string
		differ []string // of each comparison: recording, set and what differs
	}{
		{"no score at all", nil, noAnswer, nil},
		{"only a run that is not scored, and another fault", []result.Score{of("a", "first-set", false),
			of("a", "second-set", false), other}, noAnswer, nil},
		{"both sets agree", []result.Score{of("a", "second-set", true), of("a", "first-set", true, down), other,
			of("b", "first-set", false), of("b", "second-set", false)}, agree,
			[]string{"a first-set ", "a second-set "}},
		{"one set agrees and the other does not", []result.Score{of("a", "first-set", true, down),
			of("a", "second-set", true, down)}, doNotAgree,
			[]string{"a first-set ", "a second-set " + firedHereOnly}},
		{"one recording agrees and the other does not", []result.Score{of("b", "first-set", true),
			of("b", "second-set", true), of("a", "first-set", true, down), of("a", "second-set", true)}, doNotAgree,
			[]string{"a first-set ", "a second-set ", "b first-set " + firedThereOnly, "b second-set "}},
		{"a set that their files do not name is passed over", []result.Score{of("a", "first-set", true, down),
			of("a", "second-set", true), of("a", "third-set", true)}, agree,
			[]string{"a first-set ", "a second-set "}},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := madeUpCase()
			c.Relevant = relevant(t)
			got, err := Fault(c, test.scores, limits(t))
			if err != nil {
				t.Fatal(err)
			}
			var differ []string
			for _, r := range got.Recordings {
				differ = append(differ, r.Recording+" "+r.Set+" "+r.Differs)
			}
			if got.Fault != "91" || got.Answer != test.answer || !slices.Equal(differ, test.differ) {
				t.Errorf("got %q %q %q, want %q %q", got.Fault, got.Answer, differ, test.answer, test.differ)
			}
		})
	}
}

func TestFaultRefusesScoresThatAreNotOneRow(t *testing.T) {
	first, second := of("a", "first-set", true), of("a", "second-set", true)
	otherBed := of("b", "first-set", true)
	otherBed.BedSHA256 = "another-bed"
	otherVersion := of("b", "first-set", true)
	otherVersion.Set.SHA256 = "another-version"
	for _, test := range []struct {
		name, words string
		scores      []result.Score
	}{
		{"a set without a score", "not with the set second-set", []result.Score{first}},
		{"a set that is not scored", "not with the set second-set",
			[]result.Score{first, of("a", "second-set", false)}},
		{"scored with another set only", "not with the set first-set", []result.Score{of("a", "third-set", true)}},
		{"two test beds", "test bed", []result.Score{first, second, otherBed, of("b", "second-set", true)}},
		{"two versions of a set", "version", []result.Score{first, second, otherVersion, of("b", "second-set", true)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Fault(madeUpCase(), test.scores, limits(t))
			if err == nil || !strings.Contains(err.Error(), test.words) {
				t.Errorf("got %v, want an error with %q", err, test.words)
			}
		})
	}
}
