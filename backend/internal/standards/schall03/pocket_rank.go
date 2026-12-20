package schall03

import "slices"

// The order in which the ways round pockets are chosen among those that tie
// (goRoundPockets, choosePocketWays): one that does not depend on the order
// the candidates come in, nor on which end of the path is the source.

// leastShielding is which of n candidates shields least: beats(i, j)
// reports that i shields less than j, and ranksBefore orders candidates that
// beats does not tell apart, in a way that does not turn round with the path.
//
// beats compares lengths and runs as pocketTied says, which is not
// transitive: a beats b and b beats c, but c beats a, as c is too much longer
// than a to be tied with it. No candidate is then unbeaten, and the first of
// them all might be one that each of the cycle beats outright. What is kept
// is a candidate that only those it beats in turn beat, through any number of
// others: one of a cycle that nothing outside it beats, or one nothing beats
// at all, which is a cycle of one. There is always such a cycle, as following
// what beats a candidate back must end in one. Of these, the first by
// ranksBefore is kept. All of it is asked of the whole set of candidates, so
// the order they come in does not matter.
func (s *pathShielding) leastShielding(n int, beats, ranksBefore func(i, j int) bool) int {
	// reach[i*n+j] reports that i beats j, or one that beats j, and so on.
	s.reach = slices.Grow(s.reach[:0], n*n)[:n*n]
	for i := range n {
		for j := range n {
			s.reach[i*n+j] = i != j && beats(i, j)
		}
	}

	for k := range n {
		for i := range n {
			if !s.reach[i*n+k] {
				continue
			}

			for j := range n {
				s.reach[i*n+j] = s.reach[i*n+j] || s.reach[k*n+j]
			}
		}
	}

	kept := -1

	for i := range n {
		if !s.beatenFromOutside(n, i) && (kept < 0 || ranksBefore(i, kept)) {
			kept = i
		}
	}

	return kept
}

// beatenFromOutside reports whether a candidate that i does not beat in turn
// beats it, as reach of leastShielding has it.
func (s *pathShielding) beatenFromOutside(n, i int) bool {
	for j := range n {
		if s.reach[j*n+i] && !s.reach[i*n+j] {
			return true
		}
	}

	return false
}

// choiceRanksBefore reports whether one choice among tied classes comes before
// another in an order that does not turn round with the path: by their ways,
// side by side and corner by corner, as they stand seen from the end that
// comes first in the scene's own coordinates (pocketFlips), each corner by
// where it stands in the scene (cornerRanksBefore).
//
// From the other end, the corners of a way come in the other order. place
// turns the frame at each bounce from the receiver's leg back, so the sides
// are the other way round where the path has an even number of bounces, none
// included, and the same where it has an odd one.
//
// Nothing of this is read from the unfolded frame, whose coordinates the two
// ends compute each with their own rounding: two corners that are mirror
// images across a line at an angle, the same distance along it, would be in
// either order there. Choices that are told apart by none of it leave the
// same corners of the same obstacles, on the same legs and sides, with the
// same tops, so the ways round them are the same and shield alike, whichever
// is kept.
func (s *pathShielding) choiceRanksBefore(a, b *pocketChoice) bool {
	flip := pocketFlips(s.legs[0].start, s.legs[len(s.legs)-1].end)
	bounces := len(s.legs) - 1
	swap := flip && bounces%2 == 0

	at := func(corners []stringCorner, i int) stringCorner {
		if flip {
			i = len(corners) - 1 - i
		}

		return corners[i]
	}

	for k := range a.corners {
		side := k
		if swap {
			side = len(a.corners) - 1 - k
		}

		if a.open[side] != b.open[side] {
			return a.open[side]
		}

		if !a.open[side] {
			continue
		}

		ca, cb := a.corners[side], b.corners[side]
		for i := range min(len(ca), len(cb)) {
			c, d := at(ca, i), at(cb, i)
			if cornerRanksBefore(c, d, flip, bounces) {
				return true
			}

			if cornerRanksBefore(d, c, flip, bounces) {
				return false
			}
		}

		if len(ca) != len(cb) {
			return len(ca) < len(cb)
		}
	}

	return false
}

// cornerRanksBefore orders the corners of ways by where they stand in the
// scene: by their leg, counted from the end that comes first there, by their
// vertex in the scene's own coordinates, as pocketFlips orders points, the
// corner at the receiver that no vertex stands for first, and by their top.
func cornerRanksBefore(c, d stringCorner, flip bool, bounces int) bool {
	legC, legD := c.leg, d.leg
	if flip {
		legC, legD = bounces-legC, bounces-legD
	}

	switch {
	case legC != legD:
		return legC < legD
	case (c.vertex == nil) != (d.vertex == nil):
		return c.vertex == nil
	case c.vertex != nil && c.vertex.at != d.vertex.at:
		return pocketFlips(d.vertex.at, c.vertex.at)
	}

	return c.topM < d.topM
}

// pocketRanksBefore reports whether pocket k comes before pocket other, -1
// the string, in an order that does not turn round with the path: by the
// first corner of its obstacle in the scene's own coordinates, as pocketFlips
// orders the ends, then by its leg, counted from the end that comes first
// there, and then by the next corner where the two obstacles part, and the
// one with fewer corners. The string comes first.
//
// Two obstacles alike in all of that stand in the same place on the same leg:
// the ways round them are the same, their corners raised alike, and whichever
// is kept gives the same level.
func (s *pathShielding) pocketRanksBefore(k, other int) bool {
	if k < 0 || other < 0 {
		return k < 0 && other >= 0
	}

	a, b := &s.obstacles[s.pockets[k].index], &s.obstacles[s.pockets[other].index]
	if at, bt := a.vertices[0].at, b.vertices[0].at; at != bt {
		return pocketFlips(bt, at)
	}

	legA, legB := a.leg, b.leg
	if pocketFlips(s.legs[0].start, s.legs[len(s.legs)-1].end) {
		legA, legB = -legA, -legB
	}

	if legA != legB {
		return legA < legB
	}

	for i := 1; i < min(len(a.vertices), len(b.vertices)); i++ {
		if at, bt := a.vertices[i].at, b.vertices[i].at; at != bt {
			return pocketFlips(bt, at)
		}
	}

	return len(a.vertices) < len(b.vertices)
}
