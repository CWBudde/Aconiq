package schall03

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// placedBy turns and moves a point: the same scene in another frame.
func placedBy(angle float64, origin geo.Point2D) func(geo.Point2D) geo.Point2D {
	sin, cos := math.Sincos(angle)

	return func(p geo.Point2D) geo.Point2D {
		return geo.Point2D{X: origin.X + cos*p.X - sin*p.Y, Y: origin.Y + sin*p.X + cos*p.Y}
	}
}

// sideWaysBetween is the length of the way on each side of a path.
func sideWaysBetween(source, receiver geo.Point2D, sourceH, receiverH float64, barriers []BarrierSegment) [2]float64 {
	s := newPathShielding(barriers)
	s.direct(source, receiver)

	var lengths [2]float64

	if !s.findStanding(sourceH, receiverH) {
		return lengths
	}

	s.countWiderThan(0)
	s.ways(sourceH, receiverH, BeiblattSpectrum{})

	for i, side := range s.sides {
		lengths[i] = math.Inf(1)
		if side.open {
			lengths[i] = stringLength(s.totalM, side.corners...)
		}
	}

	return lengths
}

// A corner in the middle of a straight wall changes no way round it, in any
// frame: unfolded, it may lie a rounding error off the wall's line.
func TestPocketWayPastACornerOnAStraightWall(t *testing.T) {
	t.Parallel()

	ring := uShapedRing()
	split := make([]geo.Point2D, 0, len(ring)+1)

	for i, p := range ring {
		split = append(split, p)
		if i+1 < len(ring) && p == (geo.Point2D{X: 130, Y: 70}) && ring[i+1] == (geo.Point2D{X: 50, Y: 70}) {
			split = append(split, geo.Point2D{X: 90, Y: 70})
		}
	}

	if len(split) != len(ring)+1 {
		t.Fatal("the back wall was not split")
	}

	want, _ := twoShortest(shortestPerWinding(pocketRing(ring...)))

	for k := range 200 {
		move := placedBy(float64(k)*0.0314159+0.001, geo.Point2D{X: 549_944.64 + float64(k), Y: 5_799_975.52})

		placed := make([]geo.Point2D, 0, len(split))
		for _, p := range split {
			placed = append(placed, move(p))
		}

		got := sideWaysBetween(move(geo.Point2D{}), move(geo.Point2D{X: 100}), 2, 2, ringBarriers(placed, 500, "house"))
		for side := range got {
			if math.Abs(got[side]-want[side]) > 1e-6 {
				t.Fatalf("frame %d, side %d: way of %.9f m, want %.9f m", k, side, got[side], want[side])
			}
		}
	}
}

// Two vertices of a ring a nanometre apart, either side of the grid that joins
// corners, are one corner: no way slips between them into the house.
func TestPocketWayThroughNoGapInARing(t *testing.T) {
	t.Parallel()

	ring := uShapedRing()
	want, _ := twoShortest(shortestPerWinding(pocketRing(ring...)))

	for _, gap := range []float64{1e-9, 3e-7, 9e-7} {
		for k := range len(ring) - 1 {
			// The corner on one side of a line of the grid, and the next
			// panel's start a hair across it.
			q := vertexQuantumM / 2
			near, far := geo.Point2D{X: ring[k].X + q - gap/2, Y: ring[k].Y}, geo.Point2D{X: ring[k].X + q + gap/2, Y: ring[k].Y}

			broken := slices.Clone(ring)
			broken[k] = near

			if k == 0 {
				broken[len(broken)-1] = far
			} else {
				broken = slices.Insert(broken, k+1, far)
			}

			got := sideWaysBetween(geo.Point2D{}, geo.Point2D{X: 100}, 2, 2, ringBarriers(broken, 500, "house"))
			for side := range got {
				if got[side] < want[side]-1e-5 {
					t.Errorf("gap %g at corner %d, side %d: way of %.6f m, want no shorter than %.6f m", gap, k, side, got[side], want[side])
				}
			}
		}
	}
}

// Where a lower house meets the pocket house, the corner they share is as
// high as the higher one, on every way round them, whichever is higher.
func TestPocketWayCornerSharedWithANeighbour(t *testing.T) {
	t.Parallel()

	for _, tops := range [][2]float64{{20, 10}, {10, 20}} {
		court := uShapedHouse()
		for i := range court {
			court[i].TopHeightM = tops[0]
		}

		// A house against the near wing, on the path, sharing its corner.
		neighbour := ringBarriers([]geo.Point2D{
			{X: 30, Y: -5}, {X: 50, Y: -20}, {X: 50, Y: 10}, {X: 30, Y: 10}, {X: 30, Y: -5},
		}, tops[1], "neighbour")

		got := stringsPast(geo.Point2D{}, geo.Point2D{X: 100}, 1, 6, append(court, neighbour...))
		shared := 0

		for side, corners := range got {
			for _, c := range corners {
				if p := c.point(); math.Abs(p.X-50) < 1e-9 && math.Abs(math.Abs(p.Y)-20) < 1e-9 {
					shared++

					if c.topM != 20 {
						t.Errorf("tops %v, side %d: shared corner at %v m, want the higher house's 20 m", tops, side, c.topM)
					}
				}
			}
		}

		if shared == 0 {
			t.Errorf("tops %v: no way touches the shared corner: %v", tops, got)
		}
	}
}

// reversed is a way as the other end of the path sees it.
func reversed(totalM float64, corners []stringCorner) []stringCorner {
	out := make([]stringCorner, 0, len(corners))
	for _, c := range slices.Backward(corners) {
		out = append(out, stringCorner{xM: totalM - c.xM, yM: c.yM, topM: c.topM})
	}

	return out
}

// Which of several choices among tied classes is kept does not depend on the
// order they are tried in, nor on which end of the path is the source, also
// where the ways they leave are equally long but differ in their edges.
func TestPocketChoiceDoesNotDependOnTheOrder(t *testing.T) {
	t.Parallel()

	const totalM = 100.0

	// Ways of the same length, 2·√(50² + 30²), round one edge, two and three.
	one := []stringCorner{{xM: 50, yM: 30}}
	two := []stringCorner{{xM: 50 - 1e-3, yM: 30}, {xM: 50 + 1e-3, yM: 30}}
	three := []stringCorner{{xM: 20, yM: 12}, {xM: 50, yM: 30}, {xM: 80, yM: 12}}

	choice := func(left, right []stringCorner) pocketChoice {
		var c pocketChoice

		for side, corners := range [][]stringCorner{left, right} {
			way := &sideWay{corners: corners, open: true}
			c.ways[side], c.corners[side] = sideWayKey(totalM, way), corners
		}

		if c.ways[1].before(c.ways[0]) {
			c.ways[0], c.ways[1] = c.ways[1], c.ways[0]
		}

		return c
	}

	choices := []pocketChoice{choice(three, one), choice(two, two), choice(three, three), choice(one, three)}

	pick := func(cs []pocketChoice) pocketChoice {
		best := cs[0]
		for _, c := range cs[1:] {
			if c.before(best) {
				best = c
			}
		}

		return best
	}

	want := pick(choices)

	for k := range choices {
		turned := append(append([]pocketChoice{}, choices[k:]...), choices[:k]...)
		if got := pick(turned); got.ways != want.ways {
			t.Errorf("tried from %d: kept %+v, want %+v", k, got.ways, want.ways)
		}

		// Seen from the other end, the sides swap and the ways turn round.
		back := make([]pocketChoice, 0, len(turned))
		for _, c := range turned {
			back = append(back, choice(reversed(totalM, c.corners[1]), reversed(totalM, c.corners[0])))
		}

		if got := pick(back); got.ways != want.ways {
			t.Errorf("tried from %d, the other way: kept %+v, want %+v", k, got.ways, want.ways)
		}
	}

	// The way round two edges is a little longer; of the others, those
	// round fewer edges shield less.
	if want.ways[0].edges != 1 || want.ways[1].edges != 3 {
		t.Errorf("kept %+v, want the ways round one edge and three", want.ways)
	}
}

// A side that no obstacle with a pocket closes keeps the string round all of
// them, as on a path without a pocket: the ways round the pocket can only make
// it longer, and so can a way round the others alone.
func TestPocketLeavesTheOpenSideItsString(t *testing.T) {
	t.Parallel()

	checked := 0

	for seed := range uint64(4000) {
		rng := rand.New(rand.NewPCG(seed, 17))

		sc, ok := randomPocketScene(rng)
		if !ok {
			continue
		}

		barriers := sc.barriers()

		other, ok := randomPocketScene(rng)
		if !ok {
			continue
		}

		for _, b := range other.barriers() {
			b.ObstacleID, b.TopHeightM = "other", 30
			barriers = append(barriers, b)
		}

		s := newPathShielding(barriers)
		s.direct(geo.Point2D{}, geo.Point2D{X: 100})

		if !s.findStanding(1, 1) {
			continue
		}

		s.countWiderThan(0)

		var full [2]float64

		for side := range s.sides {
			s.pullString(pathSide(side), false)
			full[side] = stringLength(100, s.sides[side].corners...)
		}

		s.ways(1, 1, BeiblattSpectrum{})

		for side := range s.sides {
			if len(s.pockets) == 0 || !s.sides[side].open || slices.ContainsFunc(s.pockets, func(p pocketObstacle) bool { return p.closes[side] }) {
				continue
			}

			checked++

			if got := stringLength(100, s.sides[side].corners...); got < full[side]-1e-9 {
				t.Fatalf("seed %d, side %d: way of %.6f m, want no shorter than the string round everything, %.6f m", seed, side, got, full[side])
			}
		}
	}

	t.Logf("%d open sides beside a pocket", checked)

	if checked < 300 {
		t.Error("the scenes test too little")
	}
}
