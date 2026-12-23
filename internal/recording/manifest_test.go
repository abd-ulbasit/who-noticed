package recording

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

func example(t testing.TB, name string) string {
	t.Helper()
	text, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func written(t testing.TB, v any) string {
	t.Helper()
	var out bytes.Buffer
	if err := result.WriteJSON(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The example has every field. Writing what was read must give the same text,
// so a field that is lost, renamed or written in another form shows.
func TestReadManifestThenWriteGivesTheSameText(t *testing.T) {
	manifest, err := ReadManifest(strings.NewReader(example(t, "manifest.json")))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := written(t, manifest), example(t, "manifest.json"); got != want {
		t.Errorf("written as\n%s\nwant\n%s", got, want)
	}
}

func TestManifestTimesAreWrittenInUTCWithThreeDigits(t *testing.T) {
	at := time.Date(2001, 2, 3, 10, 0, 0, 1_999_999, time.FixedZone("", 3600))
	manifest := Manifest{
		Times:              Times{Healthy: at, InjectStart: at, InjectEnd: at, WindowEnd: at, Snapshot: at},
		Checks:             []CheckRun{{Start: at, End: at}},
		PrometheusFailures: []Failure{{Time: at}},
	}
	if got := strings.Count(written(t, manifest), `"2001-02-03T09:00:00.001Z"`); got != 8 {
		t.Errorf("%d of 8 times are in UTC with three digits:\n%s", got, written(t, manifest))
	}
}

func TestARunThatStoppedEarlyHasNoWindowEnd(t *testing.T) {
	text := written(t, Manifest{StoppedEarly: "never broken",
		Checks: []CheckRun{}, PrometheusFailures: []Failure{}, Files: []File{}})
	if strings.Contains(text, "window_end") {
		t.Errorf("a window_end that never came is written:\n%s", text)
	}
	manifest, err := ReadManifest(strings.NewReader(text))
	if err != nil || !manifest.Times.WindowEnd.IsZero() {
		t.Errorf("window_end %v, error %v, want the zero time", manifest.Times.WindowEnd, err)
	}
}

func TestReadManifestRefuses(t *testing.T) {
	good := example(t, "manifest.json")
	tests := []struct{ name, text, want string }{
		{"unknown field", strings.Replace(good, `"trial"`, `"extra": 1, "trial"`, 1), `unknown field "extra"`},
		{"unknown time", strings.Replace(good, `"healthy"`, `"extra": 1, "healthy"`, 1), `unknown field "extra"`},
		{"unknown field in a check", strings.Replace(good, `"moment"`, `"extra": 1, "moment"`, 1), `unknown field "extra"`},
		{"text after it", good + "{}", "more text after"},
		{"cut off", good[:100], "EOF"},
		{"nothing in it", "{}", "is missing"},
		{"no trial", strings.Replace(good, `"trial": true,`, "", 1), "$.trial is missing"},
		{"no injection_skipped", strings.Replace(good, `"injection_skipped": true,`, "", 1), "$.injection_skipped is missing"},
		{"no time of the injection", strings.Replace(good, `"inject_start": "2001-02-03T10:10:00.000Z",`, "", 1), "$.times.inject_start is missing"},
		{"a check with no answer", strings.Replace(good, `"answer": "works",`, "", 1), "$.checks[0].answer is missing"},
	}
	for _, test := range tests {
		_, err := ReadManifest(strings.NewReader(test.text))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want one with %q", test.name, err, test.want)
		}
	}
}

// Zero, false and empty are answers too. A field that must always be written has
// to be there when it holds one of them. An omitempty only shows on a list that
// is empty, so each list is shown empty and with an element of zeros in it.
func TestManifestWritesEveryFieldAlsoWhenItIsZero(t *testing.T) {
	zero := []Manifest{{}, {Checks: []CheckRun{{}}, PrometheusFailures: []Failure{{}}, Files: []File{{}}}}
	if got, want := written(t, zero), example(t, "zero-manifest.json"); got != want {
		t.Errorf("written as\n%s\nwant\n%s", got, want)
	}
}

// A reader must not panic, and what it accepts must survive: written, read and
// written again it stays the same.
func FuzzReadManifest(f *testing.F) {
	f.Add(example(f, "manifest.json"))
	f.Fuzz(func(t *testing.T, text string) {
		manifest, err := ReadManifest(strings.NewReader(text))
		if err != nil {
			return
		}
		var first bytes.Buffer
		if err := result.WriteJSON(&first, manifest); err != nil {
			t.Fatalf("accepted but not written: %v", err)
		}
		again, err := ReadManifest(strings.NewReader(first.String()))
		if err != nil {
			t.Fatalf("written but not read again: %v", err)
		}
		if second := written(t, again); second != first.String() {
			t.Fatalf("written as\n%s\nthen as\n%s", first.String(), second)
		}
	})
}
