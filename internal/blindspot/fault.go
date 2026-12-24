package blindspot

import (
	"fmt"
	"maps"
	"slices"

	"github.com/abd-ulbasit/who-noticed/internal/result"
	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Case is what BlindSpot has on one fault.
type Case struct {
	Fault    string // our id of it
	Relevant Relevant
	Trials   map[string][]Trial // by the name of the set of ours that they are compared with
}

// The answers on a fault. No answer is not an agreement.
const (
	agree      = "agree"
	doNotAgree = "do not agree"
	noAnswer   = "no answer"
)

// Answer is whether we agree on a fault, and what it rests on.
type Answer struct {
	Fault      string       `json:"fault"`
	Answer     string       `json:"answer"`
	Recordings []Comparison `json:"recordings"`
}

// Comparison is one of our recordings with one set.
type Comparison struct {
	Recording string `json:"recording"`
	Set       string `json:"set"`
	Differs   string `json:"differs"` // empty when we agree
}

// Fault compares every scored recording of the fault, with every set that their
// result files name. scores are ours, of any fault and set. They are those of
// one row of the table: a set that is missing, two test beds or two versions of
// a set are an error, because an answer from them would not be about that row.
func Fault(c Case, scores []result.Score, l spec.Limits) (Answer, error) {
	ours := map[string]map[string]result.Score{} // by recording and set
	scored := map[string]struct{}{}              // the recordings that have a scored score of any set
	for _, s := range scores {
		if s.Fault != c.Fault {
			continue
		}
		if ours[s.Recording] == nil {
			ours[s.Recording] = map[string]result.Score{}
		}
		ours[s.Recording][s.Set.Name] = s
		if s.Scored {
			scored[s.Recording] = struct{}{}
		}
	}
	answer := Answer{Fault: c.Fault, Answer: noAnswer, Recordings: []Comparison{}}
	oldest := map[string]result.Score{} // of each set, which the others must fit
	for _, recording := range slices.Sorted(maps.Keys(scored)) {
		for _, set := range slices.Sorted(maps.Keys(c.Trials)) {
			s := ours[recording][set] // a missing one is not scored either
			if !s.Scored {
				return Answer{}, fmt.Errorf("fault %s: recording %s is scored, but not with the set %s, "+
					"which BlindSpot's files name", c.Fault, recording, set)
			}
			o, seen := oldest[set]
			if !seen {
				oldest[set] = s
			} else if o.BedSHA256 != s.BedSHA256 || o.Set.SHA256 != s.Set.SHA256 {
				return Answer{}, fmt.Errorf("fault %s: recordings %s and %s are not of one test bed and one version "+
					"of the set %s: give the scores of one row of the table", c.Fault, o.Recording, recording, set)
			}
			answer.Recordings = append(answer.Recordings, Comparison{recording, set,
				Compare(c.Trials[set], c.Relevant, s, l)})
		}
	}
	differs := func(c Comparison) bool { return c.Differs != "" }
	switch {
	case slices.ContainsFunc(answer.Recordings, differs):
		answer.Answer = doNotAgree
	case len(answer.Recordings) > 0:
		answer.Answer = agree
	}
	return answer, nil
}
