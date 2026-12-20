package schall03

import (
	"math"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// pocketsOnTheLeft is a path 100 m long with a string on its left over the
// given corners, and an obstacle for each way that closes a pocket there, its
// first corner as given, in this order along the path.
func pocketsOnTheLeft(taut []stringCorner, ways [][]stringCorner, firstCorners []geo.Point2D) *pathShielding {
	s := &pathShielding{totalM: 100}
	s.legs = []pathLeg{directLeg(geo.Point2D{}, geo.Point2D{X: 100})}
	s.sides[leftSide].open = true
	s.sides[leftSide].corners = slices.Clone(taut)

	for k, corners := range ways {
		s.obstacles = append(s.obstacles, legObstacle{obstacle: &obstacle{vertices: []obstacleVertex{{at: firstCorners[k]}}}})
		s.pockets = append(s.pockets, pocketObstacle{index: k, closes: [2]bool{true, false}, searched: true, ways: [2]pocketWay{{corners: corners}}})
	}

	return s
}

// orders are the orders of n things.
func orders(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}

	var all [][]int

	for _, rest := range orders(n - 1) {
		for at := range n {
			order := slices.Insert(slices.Clone(rest), at, n-1)
			all = append(all, order)
		}
	}

	return all
}

// onEllipse is a corner on the ellipse round the ends of a path 100 m long on
// which every way round one edge is 120 m long, at angle theta from its middle.
func onEllipse(theta, topM float64) []stringCorner {
	const a, c = 60.0, 50.0

	b := math.Sqrt(a*a - c*c)

	return []stringCorner{{xM: 50 - a*math.Cos(theta), yM: b * math.Sin(theta), topM: topM}}
}

// An obstacle has three tied classes, and each leaves a way on the left that
// is a little longer than the last, by 0.6 of what pocketTied allows, round
// one edge fewer: each beats the next as it has fewer edges, and the first
// beats the last, which is too much longer to be tied with it. The choice
// that shields least was the best so far, choice by choice, and the choices
// come in the other order the other way round: the last was kept in the one
// order, the first in the other. The choice kept is the same in every order.
func TestTiedClassesInACycleDoNotDependOnTheirOrder(t *testing.T) {
	t.Parallel()

	lengthM := 2*math.Hypot(25, 20) + 50
	tie := 1e-9 * lengthM
	height := func(halfM, xM float64) float64 { return math.Sqrt(halfM*halfM - xM*xM) }

	hThree, hTwo, hOne := 20.0, height((lengthM+0.6*tie-50)/2, 25), height((lengthM+1.2*tie)/2, 50)
	three := []stringCorner{{xM: 25, yM: hThree, topM: 5}, {xM: 50, yM: hThree, topM: 5}, {xM: 75, yM: hThree, topM: 5}}
	two := []stringCorner{{xM: 25, yM: hTwo, topM: 5}, {xM: 75, yM: hTwo, topM: 5}}
	one := []stringCorner{{xM: 50, yM: hOne, topM: 5}}

	ways := [][]stringCorner{three, two, one}
	keys := make([]wayKey, len(ways))

	for i, w := range ways {
		keys[i] = sideWayKey(100, &sideWay{corners: w, open: true})
	}

	if !keys[1].before(keys[0]) || !keys[2].before(keys[1]) || !keys[0].before(keys[2]) {
		t.Fatalf("ways of %.12f, %.12f and %.12f m: not the cycle the test needs", keys[0].lengthM, keys[1].lengthM, keys[2].lengthM)
	}

	// The way on the right is the same in each, and longer.
	other := []stringCorner{{xM: 50, yM: 40, topM: 7}}

	all := orders(len(ways))
	kept := make([][]stringCorner, 0, len(all))

	for _, order := range all {
		s := &pathShielding{totalM: 100}
		s.legs = []pathLeg{directLeg(geo.Point2D{}, geo.Point2D{X: 100})}
		s.sides[leftSide].open, s.sides[rightSide].open = true, true
		s.obstacles = []legObstacle{{obstacle: &obstacle{vertices: []obstacleVertex{{at: geo.Point2D{X: 50, Y: 20}}}}}}

		alts := make([][2]pocketWay, 0, len(ways))
		for _, k := range order {
			alts = append(alts, [2]pocketWay{{corners: ways[k]}, {corners: other}})
		}

		s.pockets = []pocketObstacle{{index: 0, closes: [2]bool{true, true}, searched: true, ways: alts[0], alts: alts}}
		s.choosePocketWays()

		kept = append(kept, slices.Clone(s.sides[leftSide].corners))
	}

	for i := range kept {
		if !slices.Equal(plan(kept[i]), plan(kept[0])) {
			t.Fatalf("kept the way over %v in one order, over %v in another", kept[0], kept[i])
		}
	}
}

// Three ways round one edge each are tied with each other and form a cycle:
// each beats the next by its higher top, d_s·d_r of each being tied with that
// of the next, and the last beats the first by a larger d_s·d_r, which is not
// tied with it. The string, round two edges, is as long, and every one of
// them beats it. With every way beaten, the first in the scene of them all was
// kept, and that is the string. The way kept is one of the cycle, the first
// of it in the scene, in every order.
func TestPocketWaysInACycleKeepNoWayTheyAllBeat(t *testing.T) {
	t.Parallel()

	// d_s·d_r grows by some 2165 m² a radian here, and a tie is some 3e-6 m².
	const theta, step = math.Pi / 3, 8.2e-10

	ways := [][]stringCorner{onEllipse(theta, 9), onEllipse(theta+step, 7), onEllipse(theta+2*step, 5)}
	keys := make([]wayKey, len(ways))

	for i, w := range ways {
		keys[i] = sideWayKey(100, &sideWay{corners: w, open: true})
		keys[i].lengthM = 120
	}

	if !keys[0].before(keys[1]) || !keys[1].before(keys[2]) || !keys[2].before(keys[0]) {
		t.Fatalf("d_s·d_r of %.12f, %.12f and %.12f m²: not the cycle the test needs", keys[0].dsdr, keys[1].dsdr, keys[2].dsdr)
	}

	h := math.Sqrt(30*30 - 20*20)
	taut := []stringCorner{{xM: 20, yM: h, topM: 5}, {xM: 80, yM: h, topM: 5}}

	for i, w := range append(slices.Clone(ways), taut) {
		if lengthM := stringLength(100, w...); !pocketTied(lengthM, 120) {
			t.Fatalf("way %d is %.12f m long, not tied with 120 m", i, lengthM)
		}
	}

	first := []geo.Point2D{{X: 30, Y: 5}, {X: 10, Y: 5}, {X: 20, Y: 5}}

	for _, order := range orders(len(ways)) {
		orderedWays, orderedFirst := make([][]stringCorner, 0, len(ways)), make([]geo.Point2D, 0, len(ways))
		for _, k := range order {
			orderedWays, orderedFirst = append(orderedWays, ways[k]), append(orderedFirst, first[k])
		}

		s := pocketsOnTheLeft(taut, orderedWays, orderedFirst)
		s.goRoundPockets(leftSide)

		if got := s.sides[leftSide].corners; !slices.Equal(got, ways[1]) {
			t.Errorf("in the order %v: kept the way over %v, want the one of the cycle first in the scene, %v", order, got, ways[1])
		}
	}
}
