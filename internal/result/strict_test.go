package result

import (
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
