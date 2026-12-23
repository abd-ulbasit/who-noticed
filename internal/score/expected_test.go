package score_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
	"github.com/abd-ulbasit/who-noticed/internal/scorecase"
)

// The expected scores, worked out by hand from specs/README.md.
const scores = "../../specs/scores"

func readCases(t *testing.T) []scorecase.Case {
	t.Helper()
	cases, err := scorecase.ReadAll(scores)
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestExpectedScores(t *testing.T) {
	for _, c := range readCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			got := score.Score(c.Input)
			for _, difference := range c.Differences(got) {
				t.Error(difference)
			}
			noNullList(t, got)
		})
	}
}

// noNullList fails on a list left nil, which would be written as null. Only
// these three fields may be null: the reader refuses a null anywhere else.
func noNullList(t *testing.T, got result.Score) {
	t.Helper()
	var file bytes.Buffer
	if err := result.WriteJSON(&file, got); err != nil {
		t.Fatal(err)
	}
	text := file.String()
	for _, field := range []string{"earned_by", "unjudged_match", "any_critical_seconds"} {
		text = strings.ReplaceAll(text, `"`+field+`": null`, "")
	}
	if strings.Contains(text, ": null") {
		t.Errorf("a list is written as null:\n%s", file.String())
	}
}
