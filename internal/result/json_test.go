package result

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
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
	if err := WriteJSON(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The examples have every field. Writing what was read must give the same text,
// so a field that is lost, renamed or written in another form shows.
func TestReadThenWriteGivesTheSameText(t *testing.T) {
	replay, err := ReadReplay(strings.NewReader(example(t, "replay.json")))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := written(t, replay), example(t, "replay.json"); got != want {
		t.Errorf("replay written as\n%s\nwant\n%s", got, want)
	}
	score, err := ReadScore(strings.NewReader(example(t, "score.json")))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := written(t, score), example(t, "score.json"); got != want {
		t.Errorf("score written as\n%s\nwant\n%s", got, want)
	}
}

func TestWhatIsNotThereIsWrittenAsNullOrLeftOut(t *testing.T) {
	score := written(t, Score{Format: 1})
	for _, want := range []string{`"earned_by": null`, `"unjudged_match": null`, `"any_critical_seconds": null`} {
		if !strings.Contains(score, want) {
			t.Errorf("score has no %s:\n%s", want, score)
		}
	}
	if replay := written(t, Replay{Format: 1}); strings.Contains(replay, "agreement") {
		t.Errorf("replay without an agreement has one:\n%s", replay)
	}
}

func TestReadersRefuse(t *testing.T) {
	readReplay := func(text string) error { _, err := ReadReplay(strings.NewReader(text)); return err }
	readScore := func(text string) error { _, err := ReadScore(strings.NewReader(text)); return err }
	replay, score := example(t, "replay.json"), example(t, "score.json")
	// with puts an unknown field into the first object that starts after "before".
	with := func(text, before string) string {
		return strings.Replace(text, before, before+`"extra": 1, `, 1)
	}
	tests := []struct {
		name string
		read func(string) error
		text string
		want string
	}{
		{"replay: unknown field", readReplay, with(replay, "{"), `unknown field "extra"`},
		{"replay: unknown field deep down", readReplay, with(replay, `"changes": [
        {`), `unknown field "extra"`},
		{"replay: text after it", readReplay, replay + "{}", "more text after"},
		{"replay: another format", readReplay, strings.Replace(replay, `"format": 1`, `"format": 2`, 1), "format 2"},
		{"replay: nothing", readReplay, "", "EOF"},
		{"score: unknown field", readScore, with(score, "{"), `unknown field "extra"`},
		{"score: unknown field deep down", readScore, with(score, `"earned_by": {`), `unknown field "extra"`},
		{"score: text after it", readScore, score + "x", "more text after"},
		{"score: no test bed", readScore, strings.Replace(score, `"bed_sha256": "made-up-bed",`, "", 1), "$.bed_sha256 is missing"},
		{"score: format 0", readScore, strings.Replace(score, `"format": 1`, `"format": 0`, 1), "format 0"},
	}
	for _, test := range tests {
		err := test.read(test.text)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want one with %q", test.name, err, test.want)
		}
	}
}

func TestTimesAreWrittenInUTCWithThreeDigits(t *testing.T) {
	india := time.FixedZone("", 5*3600+1800)
	replay := Replay{
		From:   time.Date(2001, 2, 3, 10, 0, 0, 0, india),
		To:     time.Date(2001, 2, 3, 11, 0, 0, 1_999_999, time.UTC),
		Alerts: []Alert{{Changes: []Change{{At: time.Date(2001, 2, 3, 10, 0, 0, 120_000_000, india)}}}},
	}
	got := regexp.MustCompile(`"2001-[^"]*"`).FindAllString(written(t, replay), -1)
	want := `"2001-02-03T04:30:00.120Z" "2001-02-03T04:30:00.000Z" "2001-02-03T11:00:00.001Z"`
	if strings.Join(got, " ") != want {
		t.Errorf("times written as %s, want %s", got, want)
	}
}

func TestWriteJSONSaysWhatFailed(t *testing.T) {
	tests := []struct {
		name string
		v    any
		want string
	}{
		{"not a number", Load{CPUWaiting5m: math.NaN()}, "result.Load"},
		{"a year of five digits", Change{At: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}, "four digits"},
	}
	for _, test := range tests {
		var out bytes.Buffer
		err := WriteJSON(&out, test.v)
		if err == nil || !strings.Contains(err.Error(), test.want) || out.Len() != 0 {
			t.Errorf("%s: error %v after %d bytes, want one with %q and nothing written", test.name, err, out.Len(), test.want)
		}
	}
}

// Zero, false and empty are answers too. A field that must always be written has
// to be there when it holds one of them. An omitempty only shows on a list that
// is empty, so each list is shown empty and with an element of zeros in it.
func TestEveryFieldIsWrittenAlsoWhenItIsZero(t *testing.T) {
	replays := []Replay{
		{},
		{Rules: []Rule{{}}, Alerts: []Alert{{}}, Agreement: &Agreement{}},
		{
			Rules:     []Rule{{CannotBeJudged: []Reason{{}}}},
			Alerts:    []Alert{{Changes: []Change{{}}}},
			Agreement: &Agreement{Differences: []Difference{{}}},
		},
	}
	if got, want := written(t, replays), example(t, "zero-replay.json"); got != want {
		t.Errorf("replays written as\n%s\nwant\n%s", got, want)
	}
	scores := []Score{
		{},
		{
			QuietRefused: []Refused{{}}, Problems: []Reason{{}}, EarnedBy: &Earned{},
			New: []NewAlert{{}}, LeftOut: []LeftOut{{}}, CannotBeJudged: []Unjudged{{}},
		},
		{QuietRefused: []Refused{{Reasons: []Reason{{}}}}, CannotBeJudged: []Unjudged{{Why: []Reason{{}}}}},
	}
	if got, want := written(t, scores), example(t, "zero-score.json"); got != want {
		t.Errorf("scores written as\n%s\nwant\n%s", got, want)
	}
}

// A reader must not panic, and what it accepts must survive: written, read and
// written again it stays the same.
func survives[T any](t *testing.T, read func(string) (T, error), text string) {
	v, err := read(text)
	if err != nil {
		return
	}
	var first bytes.Buffer
	if err := WriteJSON(&first, v); err != nil {
		t.Fatalf("accepted but not written: %v", err)
	}
	again, err := read(first.String())
	if err != nil {
		t.Fatalf("written but not read again: %v", err)
	}
	if second := written(t, again); second != first.String() {
		t.Fatalf("written as\n%s\nthen as\n%s", first.String(), second)
	}
}

func FuzzReadReplay(f *testing.F) {
	f.Add(example(f, "replay.json"))
	// A year that leaves four digits when moved to UTC.
	f.Add(strings.Replace(example(f, "replay.json"), "2001-02-03T10:00:00.000Z", "0000-01-01T00:00:00+01:00", 1))
	f.Fuzz(func(t *testing.T, text string) {
		survives(t, func(s string) (Replay, error) { return ReadReplay(strings.NewReader(s)) }, text)
	})
}

func FuzzReadScore(f *testing.F) {
	f.Add(example(f, "score.json"))
	f.Fuzz(func(t *testing.T, text string) {
		survives(t, func(s string) (Score, error) { return ReadScore(strings.NewReader(s)) }, text)
	})
}
