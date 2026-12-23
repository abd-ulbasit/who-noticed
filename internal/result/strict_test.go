package result

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
)

// A field that is left out would read as zero, and zero is often the good answer:
// no load, nothing compared.
func TestReadersRefuseAValueThatIsNotThere(t *testing.T) {
	readReplay := func(text string) error { _, err := ReadReplay(strings.NewReader(text)); return err }
	readScore := func(text string) error { _, err := ReadScore(strings.NewReader(text)); return err }
	replay, score := example(t, "replay.json"), example(t, "score.json")
	change := func(text, old, new string) string { return strings.Replace(text, old, new, 1) }
	load := regexp.MustCompile(`(?s)"load": \{.*?\},`).FindString(replay)
	agreement := regexp.MustCompile(`(?s)"agreement": \{.*?\n  \},`).FindString(replay)
	tests := []struct {
		name string
		read func(string) error
		text string
		want string
	}{
		{"no load", readReplay, change(replay, load, ""), "$.load is missing"},
		{"an empty load", readReplay, change(replay, load, `"load": {},`), "$.load.cpu_waiting_5m is missing"},
		{"a null load", readReplay, change(replay, load, `"load": null,`), "$.load is missing or null"},
		{"a null number", readReplay, change(replay, `"cpu_waiting_5m": 0.08`, `"cpu_waiting_5m": null`), "$.load.cpu_waiting_5m is missing or null"},
		{"a field in a list", readReplay, change(replay, `"failures": 1,`, ""), "$.rules[0].failures is missing"},
		{"a name in another case", readReplay, change(replay, `"load"`, `"Load"`), "$.load is missing"},
		// The second list wins when read, so the two have different lengths.
		{"a list under two names", readReplay, change(replay, `"rules": [`, `"rules": [], "Rules": [`), "$.rules[0] is missing"},
		{"ran live, no agreement", readReplay, change(replay, agreement, ""), "ran_live is true"},
		{"agreement, did not run live", readReplay, change(replay, `"ran_live": true`, `"ran_live": false`), "ran_live is false"},
		{"score: a field that may be null", readScore, change(score, `"any_critical_seconds": 80.5,`, ""), "$.any_critical_seconds is missing"},
		{"score: nothing compared", readScore, change(score, `"compared": 4,`, ""), "$.compared is missing"},
		{"score: no format", readScore, change(score, `"format": 1,`, ""), "$.format is missing"},
		{"only null", readScore, "null", "$ is missing or null"},
		{"a time that cannot be written", readReplay, change(replay, "2001-02-03T10:00:00.000Z", "0000-01-01T00:00:00+01:00"), "four digits"},
	}
	for _, test := range tests {
		err := test.read(test.text)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want one with %q", test.name, err, test.want)
		}
	}
}

func TestReadStrictSaysWhyItCouldNotRead(t *testing.T) {
	failed := errors.New("disk failed")
	// The whole value arrives, and then the reader fails.
	r := io.MultiReader(strings.NewReader(example(t, "replay.json")), iotest.ErrReader(failed))
	if _, err := ReadReplay(r); !errors.Is(err, failed) {
		t.Errorf("error %v, want %v", err, failed)
	}
}

// A list or a map that is null is written back as null, so comparing the two
// texts does not see it. It would be read as an empty one.
func TestReadersRefuseANullList(t *testing.T) {
	readReplay := func(text string) error { _, err := ReadReplay(strings.NewReader(text)); return err }
	readScore := func(text string) error { _, err := ReadScore(strings.NewReader(text)); return err }
	replay, score := example(t, "replay.json"), example(t, "score.json")
	// null puts null in the place of the whole value of the field.
	null := func(text, field string) string {
		var value map[string]any
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			t.Fatal(err)
		}
		at := value
		names := strings.Split(field, ".")
		for _, name := range names[:len(names)-1] {
			next := at[name]
			if list, isList := next.([]any); isList {
				next = list[0]
			}
			at = next.(map[string]any)
		}
		if _, there := at[names[len(names)-1]]; !there {
			t.Fatalf("there is no %s to put null in", field)
		}
		at[names[len(names)-1]] = nil
		changed, err := Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(changed)
	}
	for _, field := range []string{"rules", "rules.cannot_be_judged", "rules.notes", "alerts", "alerts.labels",
		"alerts.changes", "load.missing", "agreement.differences", "agreement.differences.labels", "agreement"} {
		if err := readReplay(null(replay, field)); err == nil || !strings.Contains(err.Error(), "is null") {
			t.Errorf("replay with %s null: error %v, want one that says it is null", field, err)
		}
	}
	for _, field := range []string{"quiet_used", "quiet_refused", "quiet_refused.reasons", "problems", "earned_by.labels",
		"new", "new.labels", "left_out", "left_out.labels", "cannot_be_judged", "cannot_be_judged.why", "notes"} {
		if err := readScore(null(score, field)); err == nil || !strings.Contains(err.Error(), "is null") {
			t.Errorf("score with %s null: error %v, want one that says it is null", field, err)
		}
	}
	// These have no value to give at times.
	for _, field := range []string{"earned_by", "unjudged_match", "any_critical_seconds"} {
		if err := readScore(null(score, field)); err != nil {
			t.Errorf("score with %s null: %v", field, err)
		}
	}
}
