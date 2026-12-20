package schall03

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// An obstacle closes a side only through a part of it on that side: a way
// that winds across the line and runs through a part on the other side makes
// it an obstacle to go round, but where its classes cannot be counted, its
// one corner is sought on the side of that part, never on a side it has none
// on. Among the scenes are obstacles in several pieces, which fall back so,
// one of them a house on one side of the line, touching it between source and
// receiver and meeting it beyond an end.
func TestPocketObstacleClosesOnlyItsOwnSide(t *testing.T) {
	t.Parallel()

	fallbacks := 0

	for seed := range uint64(20000) {
		rng := rand.New(rand.NewPCG(seed, 18))

		sc, ok := randomPocketScene(rng)
		if !ok {
			continue
		}

		barriers := sc.barriers()

		for range 2 + rng.IntN(2) {
			other, ok := randomPocketScene(rng)
			if !ok {
				continue
			}

			dx, dy := rng.Float64()*60-30, rng.Float64()*40-20
			for _, b := range other.barriers() {
				b.A.X, b.A.Y, b.B.X, b.B.Y = b.A.X+dx, b.A.Y+dy, b.B.X+dx, b.B.Y+dy
				b.ObstacleID, b.TopHeightM = "other", 30
				barriers = append(barriers, b)
			}
		}

		// A house in two pieces on one side of the line: one touching the
		// line between source and receiver, one meeting it beyond an end.
		flip := float64(1 - 2*rng.IntN(2))
		x0, x1 := rng.Float64()*90, 100+rng.Float64()*30

		if rng.IntN(2) == 0 {
			x1 = -x1 + 100
		}

		for _, ring := range [][]geo.Point2D{
			{{X: x0, Y: -5 * flip}, {X: x0 + 5, Y: -5 * flip}, {X: x0 + 5}, {X: x0}, {X: x0, Y: -5 * flip}},
			{{X: x1 - 6, Y: -10 * flip}, {X: x1 + 6, Y: -6 * flip}, {X: x1}, {X: x1 - 6, Y: -10 * flip}},
		} {
			barriers = append(barriers, ringBarriers(ring, 30, "q")...)
		}

		s := newPathShielding(barriers)
		s.direct(geo.Point2D{}, geo.Point2D{X: 100})

		if !s.findStanding(1, 1) {
			continue
		}

		s.countWiderThan(0)
		s.ways(1, 1, BeiblattSpectrum{})

		for _, p := range s.pockets {
			if p.searched {
				continue
			}

			fallbacks++

			for side, closes := range p.closes {
				if closes && !slices.ContainsFunc(s.obstacles[p.index].placed, func(v placedVertex) bool { return v.side == pathSide(side) && !v.hidden }) {
					t.Fatalf("seed %d: %s closes side %d, where it has no corner", seed, s.obstacles[p.index].name, side)
				}
			}
		}
	}

	t.Logf("%d obstacles that fall back to one corner", fallbacks)

	if fallbacks < 1000 {
		t.Error("the scenes test too little")
	}
}

// The receiver stands in the court of U-house P, whose left way comes back
// round the far wing below the line. On its last stretch it runs through Q, a
// house in two pieces wholly right of the line: one touching the line from
// below on the way, one in the court meeting the line beyond the receiver.
// Q's classes cannot be counted, so it keeps one corner, but on the left it
// has none: the left way stays.
func TestPocketWayIsNotClosedByTheOtherSide(t *testing.T) {
	t.Parallel()

	q := append(ringBarriers([]geo.Point2D{{X: 40, Y: -10}, {X: 45, Y: -10}, {X: 45}, {X: 40}, {X: 40, Y: -10}}, 30, "q"),
		ringBarriers([]geo.Point2D{{X: 108, Y: -14}, {X: 114, Y: -8}, {X: 104}, {X: 108, Y: -14}}, 30, "q")...)
	barriers := append(uShapedHouse(), q...)

	s := newPathShielding(barriers)
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(1, 1) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)
	s.ways(1, 1, BeiblattSpectrum{})

	k := slices.IndexFunc(s.pockets, func(p pocketObstacle) bool { return s.obstacles[p.index].name == "q" })
	if k < 0 || s.pockets[k].searched {
		t.Fatalf("q is no pocket obstacle that keeps one corner: %+v", s.pockets)
	}

	if !s.sides[leftSide].open {
		t.Errorf("the left way is closed, by an obstacle with no corner left of the line")
	}
}
