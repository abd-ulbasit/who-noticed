package agree

import "cmp"

// match pairs the spans of the two sides one to one, so that as many spans that
// need a partner get one as can. A span needs one when it starts in the window.
//
// Taking the first two that fit is not enough: a span may fit several of the
// other side, and only some of those may need it. The spans of one side are in
// time order and apart, so pairs never have to cross, and a table over the two
// lists finds the best pairing.
func (c *comparison) match(live, replayed []span, fits func(a, b span) bool) (pairs [][2]span, liveAlone, replayedAlone []span) {
	// worth counts the spans of a pair that need a partner. A pair in which none
	// does is not made.
	worth := func(a, b span) int {
		n := 0
		for _, s := range []span{a, b} {
			if fits(a, b) && c.inWindow(s.start) {
				n++
			}
		}
		return n
	}
	// best[i][j] is the most that live[i:] and replayed[j:] can be worth.
	best := make([][]int, len(live)+1)
	for i := range best {
		best[i] = make([]int, len(replayed)+1)
	}
	for i := len(live) - 1; i >= 0; i-- {
		for j := len(replayed) - 1; j >= 0; j-- {
			with := best[i+1][j+1] + worth(live[i], replayed[j])
			best[i][j] = max(with, best[i+1][j], best[i][j+1])
		}
	}
	i, j := 0, 0
	for i < len(live) && j < len(replayed) {
		a, b := live[i], replayed[j]
		w := worth(a, b)
		// When either could be left out, it is the one that started first, or with
		// the same start the one that ended first. So the side does not decide,
		// unless the two are identical: then the replayed one is left out. That can
		// change compared and largest_seconds, never same or how many differ.
		older := cmp.Or(a.start.Compare(b.start), a.end.Compare(b.end)) < 0
		switch {
		case w > 0 && best[i][j] == best[i+1][j+1]+w:
			pairs = append(pairs, [2]span{a, b})
			i, j = i+1, j+1
		case best[i][j] == best[i+1][j] && (older || best[i][j] != best[i][j+1]):
			liveAlone, i = append(liveAlone, live[i]), i+1
		default:
			replayedAlone, j = append(replayedAlone, replayed[j]), j+1
		}
	}
	return pairs, append(liveAlone, live[i:]...), append(replayedAlone, replayed[j:]...)
}
