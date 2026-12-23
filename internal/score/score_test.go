package score_test

import (
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/score"
)

func TestScoreSaysThatItIsNotBuilt(t *testing.T) {
	got := score.Score(score.Input{})
	if got.Scored || got.Verdict != "" {
		t.Errorf("scored %t, verdict %q: want no verdict", got.Scored, got.Verdict)
	}
	if len(got.Problems) != 1 || got.Problems[0].Kind != "not_built" {
		t.Errorf("problems %v, want one of kind not_built", got.Problems)
	}
}
