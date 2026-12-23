package judgeable

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

const limit = 24 * time.Hour

func recordingRule(name, expr string) result.SetRule {
	return result.SetRule{ID: "record " + name + " " + expr, Record: name, Expr: expr}
}

// check judges one alert rule. The data has x, y and seen_total. The metadata
// announced fam.
func check(t *testing.T, expr string, records ...result.SetRule) Finding {
	t.Helper()
	set := append([]result.SetRule{{ID: "a", Expr: expr}}, records...)
	found, err := Check(set, []string{"x", "y", "seen_total"}, []string{"fam"}, limit)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("%d findings, want one for the one alert rule", len(found))
	}
	return found["a"]
}

// reason gives the text of the reason of this kind, or "".
func reason(f Finding, kind string) string {
	for _, r := range f.Reasons {
		if r.Kind == kind {
			return r.Text
		}
	}
	return ""
}

func TestMissingMetric(t *testing.T) {
	tests := []struct {
		expr    string
		records []result.SetRule
		missing string // the names in the reason, empty for none
	}{
		{expr: `x{job="nobody"} == 1`}, // only names count, not labels
		{expr: `gone == 0`, missing: "gone"},
		{expr: `{__name__="gone"}`, missing: `{__name__="gone"}`},
		{expr: `{__name__=~"x|gone"}`},
		{expr: `{__name__=~"gone.*", job="j"}`, missing: `{__name__=~"gone.*",job="j"}`},
		// Every matcher on the name counts: here the second one rules x out.
		{expr: `{__name__=~"x|gone",__name__!="x"}`, missing: `{__name__!="x",__name__=~"x|gone"}`},
		{expr: `{__name__=~"x|y",__name__!="x"}`},
		{expr: `{job="j"}`},
		{expr: `vector(1)`},

		// Announced names, and the series of a family.
		{expr: `fam + fam_total + fam_bucket + fam_sum + fam_count + fam_created + fam_info`},
		{expr: `fam_max`, missing: "fam_max"},
		// Only an announced name stands for a family, not one in the data.
		{expr: `x_total`, missing: "x_total"},
		{expr: `seen`, missing: "seen"},
		{expr: `ALERTS or gone`},
		{expr: `ALERTS_FOR_STATE`},
		{expr: `ALERTS`},

		// Every part needs its metrics, each named once and in order.
		{expr: `x unless gone`, missing: "gone"},
		{expr: `gone2 and gone1 and gone2`, missing: "gone1, gone2"},
		{expr: `topk(scalar(gone), x)`, missing: "gone"},
		{expr: `absent_over_time(gone[5m])`, missing: "gone"},
		{expr: `max_over_time((-gone)[1h:5m])`, missing: "gone"},

		// With or, one side is enough.
		{expr: `gone or x`},
		{expr: `x or gone`},
		{expr: `x or y`},
		{expr: `gone1 or gone2`, missing: "gone1, gone2"},
		{expr: `(gone1 or gone2) * x`, missing: "gone1, gone2"},

		// A name that the set records needs what its definitions need.
		{expr: `made`, records: []result.SetRule{recordingRule("made", `x * 2`)}},
		{expr: `made`, records: []result.SetRule{recordingRule("made", `gone * 2`)}, missing: "gone"},
		{expr: `made`, records: []result.SetRule{recordingRule("made", `gone`), recordingRule("made", `x`)}},
		{expr: `made`, records: []result.SetRule{recordingRule("made", `x`), recordingRule("made", `gone`)}},
		{expr: `made`, records: []result.SetRule{recordingRule("made", `gone2`), recordingRule("made", `gone1`)}, missing: "gone1, gone2"},
		{expr: `made`, records: []result.SetRule{recordingRule("other", `x`)}, missing: "made"},
		{expr: `x`, records: []result.SetRule{recordingRule("x", `gone`)}}, // in the data as well
		{expr: `{__name__=~"ma.*"}`, records: []result.SetRule{recordingRule("made", `x`)}},
		{expr: `made + made`, records: []result.SetRule{recordingRule("made", `deeper`), recordingRule("deeper", `gone`)}, missing: "gone"},

		// Rules that read each other in a circle give nothing, and it ends.
		{expr: `a`, records: []result.SetRule{recordingRule("a", `b`), recordingRule("b", `a`)}, missing: "a"},
		{expr: `a`, records: []result.SetRule{recordingRule("a", `b`), recordingRule("b", `a or x`)}},
		{expr: `a`, records: []result.SetRule{recordingRule("a", `x`), recordingRule("a", `a * 2`)}},
	}
	for _, test := range tests {
		want := ""
		if test.missing != "" {
			want = "nothing offered " + test.missing
		}
		f := check(t, test.expr, test.records...)
		if got := reason(f, "missing_metric"); got != want {
			t.Errorf("%s %v: %q, want %q", test.expr, test.records, got, want)
		}
	}
}

func TestOrNote(t *testing.T) {
	const note = "one side of an or does without "
	tests := []struct {
		expr    string
		records []result.SetRule
		notes   []string
	}{
		{expr: `x or y`, notes: []string{}},
		{expr: `x and y`, notes: []string{}},
		{expr: `gone or gone2`, notes: []string{}},
		{expr: `gone or x`, notes: []string{note + "gone"}},
		{expr: `x or gone`, notes: []string{note + "gone"}},
		// Each note once, in order, also from a recording rule. Only the recording
		// rule names three, so that note cannot come from anywhere else.
		{expr: `(x or two) / (x or one) + made + made`, records: []result.SetRule{recordingRule("made", `x or three`)},
			notes: []string{note + "one", note + "three", note + "two"}},
	}
	for _, test := range tests {
		if got := check(t, test.expr, test.records...).Notes; !reflect.DeepEqual(got, test.notes) {
			t.Errorf("%s: notes %q, want %q", test.expr, got, test.notes)
		}
	}
}

func TestLookBack(t *testing.T) {
	const day = 24 * time.Hour
	tests := []struct {
		expr    string
		records []result.SetRule
		back    time.Duration
	}{
		{expr: `x`},
		{expr: `rate(x[5m])`, back: 5 * time.Minute},
		{expr: `x offset 1h`, back: time.Hour},
		{expr: `x offset -1h`},
		{expr: `rate(x[5m] offset 1h)`, back: time.Hour + 5*time.Minute},
		{expr: `rate(x[1h]) / rate(x[5m])`, back: time.Hour},
		{expr: `max_over_time(rate(x[5m])[1h:1m])`, back: time.Hour + 5*time.Minute},
		{expr: `max_over_time(x[1h:1m] offset 2h)`, back: 3 * time.Hour},
		{expr: `max_over_time(x[1h:1m] offset -2h)`, back: time.Hour},
		{expr: `max_over_time(max_over_time(x[2h:])[1h:] offset 3h)`, back: 6 * time.Hour},
		{expr: `rate(x[23h59m59s])`, back: day - time.Second},
		{expr: `rate(x[1d])`, back: day},
		// A step written as a calculation changes nothing about how far back.
		{expr: `max_over_time(x[1h:1m*2])`, back: time.Hour},
		{expr: `x offset 3d`, back: 3 * day},
		// No or here: the side with the long range is still read.
		{expr: `x or rate(gone[3d])`, back: 3 * day},
		// A fixed time can be any age, so it counts as the limit at least.
		{expr: `x @ 100`, back: day},
		{expr: `x @ start()`, back: day},
		{expr: `rate(x[5m] @ end())`, back: day + 5*time.Minute},
		{expr: `max_over_time(x[1h:] @ 100)`, back: day},
		{expr: `max_over_time(x[1h:] @ end())`, back: day},
		{expr: `x offset 2d @ 100`, back: 2 * day},
		// What the set records is read further back still. The longest counts.
		{expr: `rate(made[1h])`, back: time.Hour + 2*day,
			records: []result.SetRule{recordingRule("made", `rate(x[2d])`), recordingRule("made", `x`)}},
		{expr: `made offset 1h`, back: time.Hour + 5*time.Minute,
			records: []result.SetRule{recordingRule("made", `rate(x[5m])`)}},
		{expr: `a`, back: 2 * time.Hour,
			records: []result.SetRule{recordingRule("a", `avg_over_time(b[1h])`), recordingRule("b", `avg_over_time(a[1h])`)}},
	}
	for _, test := range tests {
		f := check(t, test.expr, test.records...)
		if f.LookBack != test.back {
			t.Errorf("%s: looks back %s, want %s", test.expr, f.LookBack, test.back)
		}
		want := ""
		if test.back >= limit {
			want = "looks back " + test.back.String() + ", too long for a young cluster"
		}
		if got := reason(f, "look_back"); got != want {
			t.Errorf("%s: %q, want %q", test.expr, got, want)
		}
	}
}

func TestBothReasonsAndNone(t *testing.T) {
	f := check(t, `rate(gone[3d])`)
	if len(f.Reasons) != 2 {
		t.Errorf("reasons %v, want two", f.Reasons)
	}
	// Lists, never null: a result file with null in it is refused.
	f = check(t, `x`)
	if f.Reasons == nil || len(f.Reasons) != 0 || f.Notes == nil {
		t.Errorf("want empty lists: %#v", f)
	}
}

func TestCheckRefusesWhatDoesNotParse(t *testing.T) {
	for _, bad := range []result.SetRule{
		{ID: "bad-alert", Expr: `x ==`},
		{ID: "bad-record", Record: "made", Expr: `x ==`},
	} {
		_, err := Check([]result.SetRule{bad}, nil, nil, limit)
		if err == nil || !strings.Contains(err.Error(), bad.ID) {
			t.Errorf("%s: %v", bad.ID, err)
		}
	}
}

// The parser leaves a calculated range or offset at 0, so reading it as
// written would call a rule that looks back days judgeable.
func TestCheckRefusesACalculatedRangeOrOffset(t *testing.T) {
	for _, expr := range []string{
		`rate(x[1d*3])`,
		`rate(x[(2d)])`,
		`x offset (3d)`,
		`rate(x[5m] offset (3d))`,
		`max_over_time(x[1d*3:1m])`,
		`max_over_time(x[1h:] offset (3d))`,
		`1 + max_over_time(rate(x[1d*3])[1h:])`,
		// A part written as usual, after the calculated one, changes nothing.
		`x offset (3d) and x`,
		`rate(x[1d*3]) + rate(x[5m])`,
		`max_over_time(x[1d*3:]) + max_over_time(x[1h:])`,
	} {
		for _, rule := range []result.SetRule{{ID: "sum-alert", Expr: expr}, {ID: "sum-record", Record: "made", Expr: expr}} {
			_, err := Check([]result.SetRule{rule}, []string{"x"}, nil, limit)
			if err == nil || !strings.Contains(err.Error(), rule.ID) || !strings.Contains(err.Error(), expr) {
				t.Errorf("%s %s: %v, want an error that names both", rule.ID, expr, err)
			}
		}
	}
}

func TestEveryAlertIsJudged(t *testing.T) {
	set := []result.SetRule{{ID: "fine", Expr: `made`}, recordingRule("made", `x`), {ID: "blind", Expr: `gone`}}
	got, err := Check(set, []string{"x"}, nil, limit)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Finding{
		"fine": {Reasons: []result.Reason{}, Notes: []string{}},
		"blind": {Reasons: []result.Reason{{Kind: "missing_metric", Text: "nothing offered gone"}},
			Notes: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// Definitions are walked again on every path, so there is a limit for one alert.
func TestCheckEndsWithManyPaths(t *testing.T) {
	// This many definitions of one name, each walked once by an alert that reads it.
	set := []result.SetRule{{ID: "first", Expr: `made`}, {ID: "second", Expr: `made`}}
	for range maxDefinitions {
		set = append(set, recordingRule("made", `vector(1)`))
	}
	if _, err := Check(set, nil, nil, limit); err != nil {
		t.Errorf("the limit is for each alert, and it may be reached: %v", err)
	}
	_, err := Check(append(set, recordingRule("made", `vector(1)`)), nil, nil, limit)
	if err == nil || !strings.Contains(err.Error(), "rule first") && !strings.Contains(err.Error(), "rule second") {
		t.Errorf("one definition too many: %v", err)
	}
	// Each of these reads all of them, so the paths are every order of the rules.
	set = []result.SetRule{{ID: "a", Expr: `r > 0`}}
	for i := range 12 {
		set = append(set, recordingRule("r", fmt.Sprintf(`count({__name__=~".+", job="j%d"})`, i)))
	}
	if _, err := Check(set, nil, nil, limit); err == nil || !strings.Contains(err.Error(), "rule a") {
		t.Errorf("rules that all read each other: %v", err)
	}
}

func TestNotes(t *testing.T) {
	f := Finding{LookBack: 2 * time.Hour, Notes: []string{"kept"}}
	before, window := 17*time.Minute, 75*time.Minute
	long := "looks back 2h0m0s, the recording has 17m0s before the injection"
	tests := []struct {
		back, wait time.Duration
		want       []string
	}{
		{back: 2 * time.Hour, wait: 2 * time.Hour,
			want: []string{"kept", long, "waits 2h0m0s, longer than the window"}},
		{back: before, wait: window, want: []string{"kept"}},
		{back: before + time.Second, wait: window + time.Second, want: []string{"kept",
			"looks back 17m1s, the recording has 17m0s before the injection", "waits 1h15m1s, longer than the window"}},
	}
	for _, test := range tests {
		f.LookBack = test.back
		if got := Notes(f, test.wait, before, window); !slices.Equal(got, test.want) {
			t.Errorf("back %s, wait %s: %q, want %q", test.back, test.wait, got, test.want)
		}
	}
	if got := Notes(Finding{}, 0, before, window); got == nil || len(got) != 0 {
		t.Errorf("want an empty list, got %#v", got)
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(`x or gone`, `a`)
	f.Add(`rate(made[1d]) > a @ 100`, `made + {__name__=~".+"} offset 1h`)
	f.Add(`max_over_time(a[1h:])`, `a or b`)
	f.Fuzz(func(t *testing.T, alert, recorded string) {
		set := []result.SetRule{{ID: "a", Expr: alert}, recordingRule("made", recorded), recordingRule("a", "made or x")}
		some, err := Check(set, []string{"x"}, nil, limit)
		if err != nil {
			return
		}
		finding := some["a"]
		long := finding.LookBack >= limit
		if long != (reason(finding, "look_back") != "") {
			t.Errorf("looks back %s, reasons %v", finding.LookBack, finding.Reasons)
		}
		// More metrics never make one missing.
		more, err := Check(set, []string{"x", "y", "gone"}, []string{"fam"}, limit)
		if err != nil {
			t.Fatal(err)
		}
		if reason(finding, "missing_metric") == "" && reason(more["a"], "missing_metric") != "" {
			t.Errorf("missing only with more metrics: %v", more["a"].Reasons)
		}
	})
}
