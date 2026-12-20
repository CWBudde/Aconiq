package schall03

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// plan is where the corners of a way stand, without their tops.
func plan(corners []stringCorner) []geo.Point2D {
	points := make([]geo.Point2D, 0, len(corners))
	for _, c := range corners {
		points = append(points, c.point())
	}

	return points
}

// Two ways round pockets are a little longer than the string, the one by half
// what pocketTied allows, the other by 1.4 times that: the string and the
// longer one are not tied, but each is tied with the shorter one. Each way was
// compared only with the one kept so far, and which was kept hung on the
// order: the shorter one after the longer, the longer one after the shorter.
// Of the ways tied with the longest, the one that shields least is kept,
// whatever the order: here the one round a single edge.
func TestPocketWaysTiedWithTheLongestDoNotDependOnTheirOrder(t *testing.T) {
	t.Parallel()

	const tie = 1e-9 * 100

	// One edge half a tie longer than the string, two edges 1.4 ties longer.
	half, more := 50+0.5*tie/2, 25+1.4*tie/2
	one := []stringCorner{{xM: 50, yM: math.Sqrt(half*half - 50*50), topM: 5}}
	yTwo := math.Sqrt(more*more - 25*25)
	two := []stringCorner{{xM: 25, yM: yTwo, topM: 5}, {xM: 75, yM: yTwo, topM: 5}}

	lengthOne, lengthTwo := stringLength(100, one...), stringLength(100, two...)
	if !pocketTied(lengthOne, 100) || pocketTied(lengthTwo, 100) || !pocketTied(lengthOne, lengthTwo) {
		t.Fatalf("ways of %.12f m and %.12f m against 100 m: not the ties the test needs", lengthOne, lengthTwo)
	}

	ways := [2][]stringCorner{one, two}
	first := [2]geo.Point2D{{X: 50, Y: 1}, {X: 25, Y: 1}}

	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := tiedPockets([2][]stringCorner{ways[order[0]], ways[order[1]]}, [2]geo.Point2D{first[order[0]], first[order[1]]})
		s.goRoundPockets(leftSide)

		if got := s.sides[leftSide].corners; !slices.Equal(got, one) {
			t.Errorf("in the order %v: kept the way over %v, want the one round a single edge, %v", order, got, one)
		}
	}
}

// meetingAt is an obstacle topM high that meets the ways on the left at the
// given corners, as raiseSharedTops finds them.
func meetingAt(topM float64, corners []stringCorner) legObstacle {
	o := legObstacle{obstacle: &obstacle{topM: topM, vertices: []obstacleVertex{{at: corners[0].point()}}}}
	for _, c := range corners {
		o.placed = append(o.placed, placedVertex{xM: c.xM, yM: c.yM, side: leftSide})
	}

	return o
}

// Two ways round pockets are mirror images, one round an obstacle 3 m high,
// the other round one 5 m high; a third obstacle, 10 m high, meets the lower
// one at both of its corners. Its corners are 10 m high once their tops are
// raised, after the choice: the way round the 5 m obstacle was kept as the one
// that shields least, and shields more. Ways are told apart by their tops as
// they are raised.
func TestPocketWaysCompareTheirCornersRaised(t *testing.T) {
	t.Parallel()

	low := []stringCorner{{xM: 10, yM: 20, topM: 3}, {xM: 30, yM: 20, topM: 3}}
	high := []stringCorner{{xM: 70, yM: 20, topM: 5}, {xM: 90, yM: 20, topM: 5}}
	ways := [2][]stringCorner{low, high}
	first := [2]geo.Point2D{{X: 10, Y: 20}, {X: 70, Y: 20}}

	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := tiedPockets([2][]stringCorner{ways[order[0]], ways[order[1]]}, [2]geo.Point2D{first[order[0]], first[order[1]]})
		s.obstacles = append(s.obstacles, meetingAt(10, low))
		s.counting = []int{2}

		s.goRoundPockets(leftSide)

		if got := s.sides[leftSide].corners; !slices.Equal(plan(got), plan(low)) {
			t.Errorf("round the pockets, in the order %v: kept the way over %v, want the one the higher obstacle meets, %v", order, got, low)
		}
	}

	// The same between tied classes of one obstacle: the way on the other
	// side is the same in both, a longer one.
	other := []stringCorner{{xM: 50, yM: 40, topM: 7}}

	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := &pathShielding{totalM: 100}
		s.legs = []pathLeg{directLeg(geo.Point2D{}, geo.Point2D{X: 100})}
		s.sides[leftSide].open, s.sides[rightSide].open = true, true
		s.obstacles = []legObstacle{{obstacle: &obstacle{vertices: []obstacleVertex{{at: geo.Point2D{X: 10, Y: 20}}}}}, meetingAt(10, low)}
		s.counting = []int{1}

		alts := make([][2]pocketWay, 0, 2)
		for _, k := range order {
			alts = append(alts, [2]pocketWay{{corners: ways[k]}, {corners: other}})
		}

		s.pockets = []pocketObstacle{{index: 0, closes: [2]bool{true, true}, searched: true, ways: alts[0], alts: alts}}
		s.choosePocketWays()

		if got := s.sides[leftSide].corners; !slices.Equal(plan(got), plan(low)) {
			t.Errorf("between tied classes, in the order %v: kept the way over %v, want the one the higher obstacle meets, %v", order, got, low)
		}
	}
}

// Two obstacles on the same leg have their first corner in the same place,
// and leave ways equal in all wayKey reads. Neither came before the other in
// pocketRanksBefore, and the one first along the path was kept, which turns
// round with it. The next corner where they part tells them apart.
func TestPocketWaysRoundObstaclesThatShareAFirstCornerDoNotDependOnTheirOrder(t *testing.T) {
	t.Parallel()

	ways := [2][]stringCorner{
		{{xM: 10, yM: 20, topM: 5}, {xM: 30, yM: 20, topM: 5}},
		{{xM: 70, yM: 20, topM: 5}, {xM: 90, yM: 20, topM: 5}},
	}
	shared := geo.Point2D{X: 400, Y: 20}
	next := [2]geo.Point2D{{X: 420, Y: 20}, {X: 380, Y: 20}}

	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := tiedPockets([2][]stringCorner{ways[order[0]], ways[order[1]]}, [2]geo.Point2D{shared, shared})
		for k, i := range order {
			s.obstacles[k].vertices = append(s.obstacles[k].vertices, obstacleVertex{at: next[i]})
		}

		s.goRoundPockets(leftSide)

		if got := s.sides[leftSide].corners; !slices.Equal(got, ways[1]) {
			t.Errorf("in the order %v: kept the way over %v, want the one round the obstacle whose next corner comes first, %v", order, got, ways[1])
		}
	}
}

// Two ways round one edge each are mirror images, the one round an obstacle
// 50 m high, the other round one 10 m high. e of a way round one edge was
// what its length left over d_s and d_r: nothing for the one, a rounding error
// of the whole length, 4e-15 m, for the other. pocketTied tells runs apart by
// a part in 10⁹ of the longer, and of nothing and 4e-15 m that is less than
// either: the way with the rounding error had the longer run, whichever top
// it had, and which way that was turned round with the path. e is summed
// along the way, and a way round one edge has none.
func TestPocketWaysRoundOneEdgeCompareNoRun(t *testing.T) {
	t.Parallel()

	ways := [2][]stringCorner{
		{{xM: 8.913454339512736, yM: 12.87900300260993, topM: 10}},
		{{xM: 91.08654566048726, yM: 12.87900300260993, topM: 50}},
	}
	first := [2]geo.Point2D{{X: 8, Y: 12}, {X: 91, Y: 12}}

	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		s := tiedPockets([2][]stringCorner{ways[order[0]], ways[order[1]]}, [2]geo.Point2D{first[order[0]], first[order[1]]})
		s.goRoundPockets(leftSide)

		if got := s.sides[leftSide].corners; !slices.Equal(got, ways[1]) {
			t.Errorf("in the order %v: kept the way over %v, want the one round the higher obstacle, %v", order, got, ways[1])
		}
	}

	// The same in a scene: a wall coiled round the source, and its mirror
	// image, 10 m high, round the receiver. The level moved by 0.004 dB with
	// the direction.
	rng := rand.New(rand.NewPCG(1951, 16))

	sc, ok := randomPocketScene(rng)
	if !ok {
		t.Fatal("no scene")
	}

	barriers := sc.barriers()
	for _, b := range sc.barriers() {
		b.A, b.B = geo.Point2D{X: 100 - b.A.X, Y: b.A.Y}, geo.Point2D{X: 100 - b.B.X, Y: b.B.Y}
		b.ObstacleID, b.TopHeightM = "mirror", 10
		barriers = append(barriers, b)
	}

	forth := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 2, 12, barriers, BeiblattSpectrum{})
	back := ComputePathBarrierAttenuation(geo.Point2D{X: 100}, geo.Point2D{}, 12, 2, barriers, BeiblattSpectrum{})
	assertSpectrum(t, "swapped", back, forth, 1e-9)
}
