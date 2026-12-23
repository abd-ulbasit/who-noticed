package score_test

import (
	"bytes"
	"flag"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/score"
)

var seed = flag.Uint64("seed", 0, "seed of TestOrderDoesNotMatter, 0 for a new one")

// some gives a run a few alerts. Names, labels and times come from small sets, so
// that rules make the same alert and alerts meet at the same moment.
func some(r *rand.Rand, side *score.Side) {
	for n := range r.IntN(8) {
		text := "alertname=A" + strconv.Itoa(r.IntN(3)) + []string{" job=scheduler", " namespace=shop", ""}[r.IntN(3)] +
			[]string{" severity=critical", " severity=warning", ""}[r.IntN(3)]
		var changes []string
		at := time.Duration(r.IntN(3)-1) * 5 * time.Minute
		for _, state := range []string{"pending", "firing", "inactive"} {
			if r.IntN(3) > 0 {
				changes = append(changes, at.String()+" "+state)
				at += 5 * time.Minute
			}
		}
		add(side, "rule"+strconv.Itoa(n), labels(text), changes...)
		switch r.IntN(6) {
		case 0:
			lookBack(side)
		case 1:
			last := &side.Replay.Rules[len(side.Replay.Rules)-1]
			last.CannotBeJudged = []result.Reason{{Kind: "missing_metric", Text: "made up"}}
		}
	}
}

func shuffle[T any](r *rand.Rand, list []T) {
	r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
}

func written(t *testing.T, in score.Input) string {
	var out bytes.Buffer
	if err := result.WriteJSON(&out, score.Score(in)); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The score may not depend on the order of the quiet runs, rules or alerts.
func TestOrderDoesNotMatter(t *testing.T) {
	s := *seed
	if s == 0 {
		s = uint64(time.Now().UnixNano())
	}
	t.Logf("seed %d, again with: go test ./internal/score -run OrderDoes -seed %d", s, s)
	r := rand.New(rand.NewPCG(s, 0))
	base := input(t, "silent")
	for range 500 {
		in := base
		// Copies, so that the alerts of one round do not stay for the next.
		sides := []score.Side{base.Run, base.Quiet[0], base.Quiet[1], base.Quiet[2]}
		for i := range sides {
			some(r, &sides[i])
		}
		in.Run, in.Quiet = sides[0], sides[1:]
		want := written(t, in)
		for i := range sides {
			shuffle(r, sides[i].Replay.Rules)
			shuffle(r, sides[i].Replay.Alerts)
		}
		in.Run = sides[0]
		shuffle(r, in.Quiet)
		if got := written(t, in); got != want {
			t.Fatalf("in another order the score is\n%s\nnot\n%s", got, want)
		}
	}
}
