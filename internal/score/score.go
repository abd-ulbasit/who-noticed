package score

import "github.com/abd-ulbasit/who-noticed/internal/result"

// Score is not written yet. It answers one problem, so that nothing can read the
// answer as a verdict.
func Score(Input) result.Score {
	return result.Score{Problems: []result.Reason{{Kind: "not_built", Text: "the scorer is not written yet"}}}
}
