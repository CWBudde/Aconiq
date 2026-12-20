package schall03

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// pocketScene is one obstacle beside the path from (0, 0) to (lengthM, 0), as
// the panels between its corners; rings holds it again where it is a house.
type pocketScene struct {
	lengthM float64
	panels  [][2]geo.Point2D
	rings   [][]geo.Point2D
	kind    string
}

func (sc pocketScene) barriers() []BarrierSegment {
	out := make([]BarrierSegment, 0, len(sc.panels))
	for _, p := range sc.panels {
		out = append(out, BarrierSegment{A: p[0], B: p[1], TopHeightM: 50, ObstacleID: "obstacle"})
	}

	return out
}

// shortestPerWinding is the reference: the length of the shortest way from
// (0, 0) to (lengthM, 0) past the obstacle, for each number of times the way,
// closed along the line, winds round the middle of one of its panels.
//
// It tries every way from corner to corner that runs through no panel and no
// house (Dijkstra), as shortestOnTheLeft does, and keeps apart what the
// production search keeps apart in its own way: at a corner, the gap between
// two panels the way is in, by angles; along a panel, the side it keeps to;
// and the winding, by the signed crossings of a ray off the panel.
func shortestPerWinding(sc pocketScene) map[int]float64 {
	nodes := []geo.Point2D{{}, {X: sc.lengthM}}
	index := map[geo.Point2D]int{}

	for _, p := range sc.panels {
		for _, v := range p {
			if _, ok := index[v]; !ok {
				index[v] = len(nodes)
				nodes = append(nodes, v)
			}
		}
	}

	n := len(nodes)

	// The ray starts in the middle of the first panel whose middle is off the
	// line back from the receiver.
	var ref [2]geo.Point2D

	for _, p := range sc.panels {
		middle := geo.Point2D{X: (p[0].X + p[1].X) / 2, Y: (p[0].Y + p[1].Y) / 2}
		if geo.DistancePointToSegment(middle, nodes[0], nodes[1]) > 1e-6 {
			ref = p

			break
		}
	}

	mid := geo.Point2D{X: (ref[0].X + ref[1].X) / 2, Y: (ref[0].Y + ref[1].Y) / 2}
	nx, ny := -(ref[1].Y - ref[0].Y), ref[1].X-ref[0].X
	crossZ := func(ax, ay, bx, by float64) float64 { return ax*by - ay*bx }

	isPanel := make([][]bool, n)
	for i := range isPanel {
		isPanel[i] = make([]bool, n)
	}

	dirs := make([][]float64, n)

	for _, p := range sc.panels {
		i, j := index[p[0]], index[p[1]]
		isPanel[i][j], isPanel[j][i] = true, true
		dirs[i] = append(dirs[i], math.Atan2(p[1].Y-p[0].Y, p[1].X-p[0].X))
		dirs[j] = append(dirs[j], math.Atan2(p[0].Y-p[1].Y, p[0].X-p[1].X))
	}

	for i := range dirs {
		sort.Float64s(dirs[i])
	}

	angle := func(i, j int) float64 { return math.Atan2(nodes[j].Y-nodes[i].Y, nodes[j].X-nodes[i].X) }
	sectorOf := func(i int, a float64) int {
		for k, d := range dirs[i] {
			if a < d {
				return k
			}
		}

		return 0
	}
	lower := func(i, k int) float64 { return dirs[i][(k-1+len(dirs[i]))%len(dirs[i])] }
	same := func(a, b float64) bool { return math.Abs(math.Mod(a-b+3*math.Pi, 2*math.Pi)-math.Pi) < 1e-12 }

	free := func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if i > 1 && j > 1 && isPanel[i][j] {
			return true
		}

		middle := geo.Point2D{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
		for _, ring := range sc.rings {
			if geo.PointInPolygonInterior(middle, [][]geo.Point2D{ring}) {
				return false
			}
		}

		for _, p := range sc.panels {
			_, t, ok := geo.SegmentIntersection(a, b, p[0], p[1])
			_, u, _ := geo.SegmentIntersection(p[0], p[1], a, b)

			if ok && t > 1e-9 && t < 1-1e-9 && u > 1e-9 && u < 1-1e-9 {
				return false
			}

			for _, v := range p {
				if v != a && v != b && geo.DistancePointToSegment(v, a, b) < 1e-9 {
					return false
				}
			}
		}

		return true
	}

	// across is the winding a straight way adds, along the side that a way
	// along the reference panel keeps to, where it does.
	across := func(i, j int, left bool) int {
		a, b := nodes[i], nodes[j]
		ex, ey := b.X-a.X, b.Y-a.Y

		if a == ref[0] && b == ref[1] || a == ref[1] && b == ref[0] {
			if left != (a == ref[0]) {
				return 0
			}

			if crossZ(nx, ny, ex, ey) > 0 {
				return 1
			}

			return -1
		}

		den := crossZ(ex, ey, nx, ny)
		if den == 0 {
			return 0
		}

		wx, wy := mid.X-a.X, mid.Y-a.Y
		if t, s := crossZ(wx, wy, nx, ny)/den, crossZ(wx, wy, ex, ey)/den; t <= 0 || t >= 1 || s <= 0 {
			return 0
		}

		if crossZ(nx, ny, ex, ey) > 0 {
			return 1
		}

		return -1
	}

	visible := make([][]bool, n)
	for i := range visible {
		visible[i] = make([]bool, n)
		for j := range visible[i] {
			visible[i][j] = i != j && free(i, j)
		}
	}

	const window = 8

	type state struct{ node, gap, winding int }

	dist := map[state]float64{}
	queue := &bruteQueue{}
	push := func(s state, d float64) {
		if old, ok := dist[s]; ok && old <= d {
			return
		}

		dist[s] = d
		heap.Push(queue, bruteItem{d, s.node, s.gap, s.winding})
	}

	push(state{0, 0, across(1, 0, false)}, 0)

	best := map[int]float64{}

	for queue.Len() > 0 {
		it := heap.Pop(queue).(bruteItem)
		s := state{it.node, it.gap, it.winding}

		if dist[s] < it.d {
			continue
		}

		if s.node == 1 {
			if _, ok := best[s.winding]; !ok {
				best[s.winding] = it.d
			}

			continue
		}

		u := s.node
		for v := range n {
			if !visible[u][v] {
				continue
			}

			th := angle(u, v)
			along := u > 1 && v > 1 && isPanel[u][v]
			sides := []bool{false}

			switch k := len(dirs[u]); {
			case k >= 2 && along && same(th, lower(u, s.gap)):
				sides = []bool{true}
			case k >= 2 && along && same(th, dirs[u][s.gap]):
			case k >= 2 && along:
				continue
			case k >= 2 && sectorOf(u, th) != s.gap:
				continue
			case k == 1 && along:
				// Round a free end, or back along the side it came by.
				sides = []bool{false, true}
			}

			for _, left := range sides {
				w := s.winding + across(u, v, left)
				if w < -window || w > window {
					continue
				}

				gap, back := 0, angle(v, u)

				switch k := len(dirs[v]); {
				case v <= 1 || k < 2:
				case along:
					for g := range dirs[v] {
						if left && same(dirs[v][g], back) || !left && same(lower(v, g), back) {
							gap = g
						}
					}
				default:
					gap = sectorOf(v, back)
				}

				push(state{v, gap, w}, it.d+geo.Distance(nodes[u], nodes[v]))
			}
		}
	}

	return best
}

type bruteItem struct {
	d                  float64
	node, gap, winding int
}

type bruteQueue []bruteItem

func (q *bruteQueue) Len() int           { return len(*q) }
func (q *bruteQueue) Less(i, j int) bool { return (*q)[i].d < (*q)[j].d }
func (q *bruteQueue) Swap(i, j int)      { (*q)[i], (*q)[j] = (*q)[j], (*q)[i] }
func (q *bruteQueue) Push(x any)         { *q = append(*q, x.(bruteItem)) }

func (q *bruteQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]

	return it
}

// twoShortest is the lengths of the two shortest classes, the one that winds
// less often counterclockwise first: the left way, then the right.
func twoShortest(best map[int]float64) ([2]float64, bool) {
	windings := make([]int, 0, len(best))
	for w := range best {
		windings = append(windings, w)
	}

	if len(windings) < 2 {
		return [2]float64{}, false
	}

	slices.SortFunc(windings, func(a, b int) int {
		if best[a] != best[b] {
			if best[a] < best[b] {
				return -1
			}

			return 1
		}

		return a - b
	})

	a, b := windings[0], windings[1]
	if a > b {
		a, b = b, a
	}

	return [2]float64{best[a], best[b]}, true
}

// randomPocketScene is an open wall, a wall coiled round one end of the path,
// or a U-shaped house, across the path and not crossing itself.
func randomPocketScene(rng *rand.Rand) (pocketScene, bool) {
	sc := pocketScene{lengthM: 100}

	switch rng.IntN(4) {
	case 0:
		sc.kind = "wall"
		p := geo.Point2D{X: rng.Float64()*140 - 20, Y: rng.Float64()*60 - 30}
		points := make([]geo.Point2D, 0, 8)
		points = append(points, p)

		for range 2 + rng.IntN(6) {
			p = geo.Point2D{X: p.X + rng.Float64()*80 - 40, Y: p.Y + rng.Float64()*80 - 40}
			points = append(points, p)
		}

		sc.panels = chain(points)
	case 1, 2:
		sc.kind = "spiral"
		sc.panels = chain(spiral(rng, sc.lengthM))
	default:
		sc.kind = "house"
		shape := []geo.Point2D{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0.8, Y: 1}, {X: 0.8, Y: 0.2}, {X: 0.2, Y: 0.2}, {X: 0.2, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}}
		sin, cos := math.Sincos(rng.Float64() * 2 * math.Pi)
		w, h := 10+rng.Float64()*80, 10+rng.Float64()*80
		x, y := rng.Float64()*140-20, rng.Float64()*40-20

		ring := make([]geo.Point2D, 0, len(shape))
		for _, p := range shape {
			px, py := (p.X-0.5)*w, (p.Y-0.5)*h
			ring = append(ring, geo.Point2D{X: x + cos*px - sin*py, Y: y + sin*px + cos*py})
		}

		if geo.PointInPolygonInterior(geo.Point2D{}, [][]geo.Point2D{ring}) || geo.PointInPolygonInterior(geo.Point2D{X: sc.lengthM}, [][]geo.Point2D{ring}) {
			return sc, false
		}

		sc.rings, sc.panels = [][]geo.Point2D{ring}, chain(ring)
	}

	for i := range sc.panels {
		for j := i + 2; j < len(sc.panels); j++ {
			if i == 0 && j == len(sc.panels)-1 && sc.rings != nil {
				continue
			}

			if _, _, ok := geo.SegmentIntersection(sc.panels[i][0], sc.panels[i][1], sc.panels[j][0], sc.panels[j][1]); ok {
				return sc, false
			}
		}
	}

	return sc, true
}

func chain(points []geo.Point2D) [][2]geo.Point2D {
	panels := make([][2]geo.Point2D, 0, len(points)-1)
	for i := range len(points) - 1 {
		panels = append(panels, [2]geo.Point2D{points[i], points[i+1]})
	}

	return panels
}

// spiral is a wall that coils round the source or the receiver.
func spiral(rng *rand.Rand, lengthM float64) []geo.Point2D {
	centre := geo.Point2D{X: rng.Float64()*10 - 5, Y: rng.Float64()*10 - 5}
	if rng.IntN(2) == 1 {
		centre.X += lengthM
	}

	start, turns, dir := rng.Float64()*2*math.Pi, 0.6+rng.Float64()*1.8, 1.0
	if rng.IntN(2) == 1 {
		dir = -1
	}

	n := 4 + rng.IntN(10)
	r0, r1 := 5+rng.Float64()*10, 20+rng.Float64()*60

	points := make([]geo.Point2D, 0, n+1)
	for i := range n + 1 {
		t := float64(i) / float64(n)
		sin, cos := math.Sincos(start + dir*t*turns*2*math.Pi)
		r := r0 + (r1-r0)*t
		points = append(points, geo.Point2D{X: centre.X + r*cos, Y: centre.Y + r*sin})
	}

	return points
}

// sideWays is the length of the way on each side of the path along the x
// axis, and whether a pocket had a say in them.
func sideWays(lengthM float64, barriers []BarrierSegment) (lengths [2]float64, open [2]bool, pocket, obstructed bool) {
	s := newPathShielding(barriers)
	s.direct(geo.Point2D{}, geo.Point2D{X: lengthM})

	if !s.findStanding(1, 1) {
		return lengths, open, false, false
	}

	s.countWiderThan(0)
	s.ways(1, 1, BeiblattSpectrum{})

	for i, side := range s.sides {
		lengths[i], open[i] = stringLength(lengthM, side.corners...), side.open
	}

	return lengths, open, s.sides[leftSide].pocket, true
}

// Round one obstacle with a pocket, the ways on the two sides are the shortest
// ways of the two winding classes with the shortest ways: walls bent at random,
// walls coiled round the source or the receiver, and U-shaped houses with
// either end in their court.
func TestPocketWaysAreTheShortestOfTheirClass(t *testing.T) {
	t.Parallel()

	count := map[string]int{}
	strings, fallbacks := 0, 0

	for seed := range uint64(5000) {
		sc, ok := randomPocketScene(rand.New(rand.NewPCG(seed, 15)))
		if !ok {
			continue
		}

		lengths, open, pocket, obstructed := sideWays(sc.lengthM, sc.barriers())
		if !obstructed {
			continue
		}

		want, ok := twoShortest(shortestPerWinding(sc))
		if !ok {
			t.Fatalf("seed %d: the reference has no two ways", seed)
		}

		if !pocket {
			// The string of a path without a pocket is the shortest way of its
			// class as well.
			strings++
		}

		if !open[leftSide] || !open[rightSide] {
			fallbacks++

			continue
		}

		for side := range lengths {
			if math.Abs(lengths[side]-want[side]) > 1e-9*want[side] {
				t.Fatalf("seed %d, %s, pocket %v, side %d: way of %.9f m, want the shortest of its class, %.9f m (both %v)",
					seed, sc.kind, pocket, side, lengths[side], want[side], want)
			}
		}

		if pocket {
			count[sc.kind]++
		}
	}

	t.Logf("pockets %v, %d paths without one, %d with a closed side", count, strings, fallbacks)

	if count["wall"] < 40 || count["spiral"] < 1000 || count["house"] < 100 || strings < 500 || fallbacks > 0 {
		t.Error("the scenes test too little")
	}
}

// pocketLevel is A_bar of the path from (0, 0) to (100, 0) past an obstacle.
func pocketLevel(barriers []BarrierSegment) BeiblattSpectrum {
	return ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, barriers, BeiblattSpectrum{})
}

// assertPocketWays checks the ways past one obstacle against the reference.
func assertPocketWays(t *testing.T, what string, points []geo.Point2D, ring bool) [2]float64 {
	t.Helper()

	sc := pocketScene{lengthM: 100, panels: chain(points)}
	if ring {
		sc.rings = [][]geo.Point2D{points}
	}

	lengths, open, pocket, obstructed := sideWays(100, sc.barriers())
	want, ok := twoShortest(shortestPerWinding(sc))

	if !obstructed || !pocket || !ok || !open[leftSide] || !open[rightSide] {
		t.Fatalf("%s: obstructed %v, pocket %v, open %v, reference %v", what, obstructed, pocket, open, ok)
	}

	for side := range lengths {
		if math.Abs(lengths[side]-want[side]) > 1e-9*want[side] {
			t.Errorf("%s, side %d: way of %.9f m, want %.9f m", what, side, lengths[side], want[side])
		}
	}

	return lengths
}

// A wall coiled round the receiver one and a half times. The shorter way goes
// in round its outer end, (80, -4), on along the coil past (88, 8), (108, 8)
// and (108, -6), and round its inner end, (95, -6), to the receiver. One
// corner of the wall stood for that.
func TestPocketWayIntoASpiral(t *testing.T) {
	t.Parallel()

	coil := []geo.Point2D{
		{X: 95, Y: -6},
		{X: 108, Y: -6},
		{X: 108, Y: 8},
		{X: 88, Y: 8},
		{X: 88, Y: -14},
		{X: 118, Y: -14},
		{X: 118, Y: 18},
		{X: 80, Y: 18},
		{X: 80, Y: -4},
	}

	assertPocketWays(t, "spiral round the receiver", coil, false)
	assertCorners(t, "into the coil", stringsPast(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, polyline("coil", 50, coil...))[rightSide],
		geo.Point2D{X: 80, Y: 4}, geo.Point2D{X: 88, Y: -8}, geo.Point2D{X: 108, Y: -8}, geo.Point2D{X: 108, Y: 6}, geo.Point2D{X: 95, Y: 6})
}

// A wall hooked round the receiver whose free end lies exactly on the line
// between source and receiver: the way past that end touches the line. It does
// not vanish, and it is the way of a free end a hair to either side.
func TestPocketWayPastAFreeEndOnTheLine(t *testing.T) {
	t.Parallel()

	hook := func(endY float64) []geo.Point2D {
		return []geo.Point2D{{X: 90, Y: endY}, {X: 90, Y: 10}, {X: 110, Y: 10}, {X: 110, Y: -10}, {X: 70, Y: -10}, {X: 70, Y: -30}}
	}

	lengths := assertPocketWays(t, "free end on the line", hook(0), false)
	if math.Abs(lengths[leftSide]-100) > 1e-9 && math.Abs(lengths[rightSide]-100) > 1e-9 {
		t.Errorf("ways of %v m, want one that only touches the end, 100 m", lengths)
	}

	// Just above the line the wall is not in the way at all, which is the
	// limit of deviation 8 for an obstacle just below the sight line.
	at := pocketLevel(polyline("hook", 50, hook(0)...))
	for _, off := range []float64{-1e-9, -1e-7} {
		assertSpectrum(t, fmt.Sprintf("free end %g m across the line", -off), pocketLevel(polyline("hook", 50, hook(off)...)), at, 1e-4)
	}
}

// A corner of a house round the receiver crosses the line: the ways and the
// level change smoothly as it does.
func TestPocketWayAsACornerCrossesTheLine(t *testing.T) {
	t.Parallel()

	house := func(cornerY float64) []geo.Point2D {
		return []geo.Point2D{
			{X: 80, Y: -20},
			{X: 90, Y: -20},
			{X: 90, Y: 15},
			{X: 115, Y: 15},
			{X: 115, Y: cornerY},
			{X: 125, Y: cornerY - 5},
			{X: 125, Y: 25},
			{X: 80, Y: 25},
			{X: 80, Y: -20},
		}
	}

	for _, y := range []float64{-1e-3, -1e-9, 0, 1e-9, 1e-3} {
		assertPocketWays(t, fmt.Sprintf("corner %g m off the line", y), house(y), true)
	}

	at := pocketLevel(ringBarriers(house(0), 50, "house"))
	for _, off := range []float64{-1e-9, 1e-9} {
		assertSpectrum(t, fmt.Sprintf("corner %g m off the line", off), pocketLevel(ringBarriers(house(off), 50, "house")), at, 1e-6)
	}
}

// swapped is A_bar of a path from its receiver back to its source.
func swappedLevels(source, receiver geo.Point2D, barriers []BarrierSegment) (forth, back BeiblattSpectrum) {
	return ComputePathBarrierAttenuation(source, receiver, 3, 3, barriers, BeiblattSpectrum{}),
		ComputePathBarrierAttenuation(receiver, source, 3, 3, barriers, BeiblattSpectrum{})
}

// Which end of a path is the source does not matter, with one pocket or with a
// pocket at either end. The ways are summed in the other order, so they agree
// to a rounding error.
func TestPocketWaysDoNotDependOnTheDirection(t *testing.T) {
	t.Parallel()

	single, double := 0, 0

	for seed := range uint64(2000) {
		rng := rand.New(rand.NewPCG(seed, 16))

		sc, ok := randomPocketScene(rng)
		if !ok {
			continue
		}

		barriers := sc.barriers()

		// Every other path has a second obstacle, turned round to the other end.
		if seed%2 == 0 {
			other, ok := randomPocketScene(rng)
			if !ok {
				continue
			}

			for _, b := range other.barriers() {
				b.A, b.B = geo.Point2D{X: 100 - b.A.X, Y: -b.A.Y}, geo.Point2D{X: 100 - b.B.X, Y: -b.B.Y}
				b.ObstacleID, b.TopHeightM = "other", 30
				barriers = append(barriers, b)
			}
		}

		s := newPathShielding(barriers)
		s.direct(geo.Point2D{}, geo.Point2D{X: 100})

		if !s.findStanding(3, 3) {
			continue
		}

		s.countWiderThan(0)
		s.ways(3, 3, BeiblattSpectrum{})

		if len(s.pockets) == 0 {
			continue
		}

		single += boolCount(len(s.pockets) == 1)
		double += boolCount(len(s.pockets) > 1)

		forth, back := swappedLevels(geo.Point2D{}, geo.Point2D{X: 100}, barriers)
		assertSpectrum(t, fmt.Sprintf("seed %d, %s, %d pockets, swapped", seed, sc.kind, len(s.pockets)), back, forth, 1e-9)
	}

	t.Logf("%d paths with one pocket, %d with two or more", single, double)

	if single < 600 || double < 150 {
		t.Error("the scenes test too little")
	}
}

// A wall and a U-shaped house both close a pocket round the receiver. The
// string was tested against what was already pulled round the one first along
// the path, and turned out 0.62 dB apart in the two directions.
func TestTwoPocketsDoNotDependOnTheDirection(t *testing.T) {
	t.Parallel()

	barriers := []BarrierSegment{
		{A: geo.Point2D{X: 101.52545289323535, Y: 3.9502111999538014}, B: geo.Point2D{X: 84.44276649895058, Y: -3.676233833136969}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 84.44276649895058, Y: -3.676233833136969}, B: geo.Point2D{X: 112.48731800074077, Y: 12.693692074577989}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 112.48731800074077, Y: 12.693692074577989}, B: geo.Point2D{X: 111.58608148641846, Y: -15.06540801133858}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 111.58608148641846, Y: -15.06540801133858}, B: geo.Point2D{X: 86.31690908899103, Y: -39.23231777874821}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 86.31690908899103, Y: -39.23231777874821}, B: geo.Point2D{X: 103.65136392284344, Y: -39.88179935099722}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 63.54916078771518, Y: 4.340585046259847}, B: geo.Point2D{X: 91.59640967470523, Y: -34.67850875060229}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 91.59640967470523, Y: -34.67850875060229}, B: geo.Point2D{X: 130.7241210028556, Y: -6.553184679462867}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 130.7241210028556, Y: -6.553184679462867}, B: geo.Point2D{X: 125.1146712254576, Y: 1.2506340799095592}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 125.1146712254576, Y: 1.2506340799095592}, B: geo.Point2D{X: 93.81250216293729, Y: -21.249625177001978}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 93.81250216293729, Y: -21.249625177001978}, B: geo.Point2D{X: 76.98415283074327, Y: 2.1618311011153026}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 76.98415283074327, Y: 2.1618311011153026}, B: geo.Point2D{X: 108.28632189326358, Y: 24.66209035802684}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 108.28632189326358, Y: 24.66209035802684}, B: geo.Point2D{X: 102.67687211586556, Y: 32.46590911739927}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 102.67687211586556, Y: 32.46590911739927}, B: geo.Point2D{X: 63.54916078771518, Y: 4.340585046259847}, TopHeightM: 30, ObstacleID: "1"},
	}

	s := newPathShielding(barriers)
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(0.5, 4) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)
	s.ways(0.5, 4, BeiblattSpectrum{})

	if len(s.pockets) < 2 {
		t.Fatalf("%d pockets, want two", len(s.pockets))
	}

	forth := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 0.5, 4, barriers, BeiblattSpectrum{})
	back := ComputePathBarrierAttenuation(geo.Point2D{X: 100}, geo.Point2D{}, 4, 0.5, barriers, BeiblattSpectrum{})
	assertSpectrum(t, "swapped", back, forth, 1e-9)
}

// Three walls coil round each other across the path. Round the third, the
// second shortest way goes round a loop of it, and the way that goes round
// that loop the other way is just as long. Which of the two was the second
// side decided which side it was the longest way on, and the level moved by
// 4 dB with the direction. The choice that leaves the shorter ways does not.
func TestTiedWindingClassesDoNotDependOnTheDirection(t *testing.T) {
	t.Parallel()

	barriers := []BarrierSegment{
		{A: geo.Point2D{X: -8.145467005829323, Y: -21.048462652112928}, B: geo.Point2D{X: 2.6847508996310485, Y: -28.895428735653027}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 2.6847508996310485, Y: -28.895428735653027}, B: geo.Point2D{X: 32.319280821796156, Y: 12.005527527705787}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 32.319280821796156, Y: 12.005527527705787}, B: geo.Point2D{X: 30.15323724070408, Y: 13.574920744413808}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 30.15323724070408, Y: 13.574920744413808}, B: geo.Point2D{X: 6.445613302971996, Y: -19.145844266273244}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 6.445613302971996, Y: -19.145844266273244}, B: geo.Point2D{X: -0.05251744030422679, Y: -14.437664616149183}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: -0.05251744030422679, Y: -14.437664616149183}, B: geo.Point2D{X: 23.65510649742786, Y: 18.28310039453787}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 23.65510649742786, Y: 18.28310039453787}, B: geo.Point2D{X: 21.489062916335783, Y: 19.85249361124589}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 21.489062916335783, Y: 19.85249361124589}, B: geo.Point2D{X: -8.145467005829323, Y: -21.048462652112928}, TopHeightM: 20, ObstacleID: "0"},
		{A: geo.Point2D{X: 58.787710022068936, Y: 9.98301424602753}, B: geo.Point2D{X: 69.22276982073157, Y: 13.242681292835643}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 69.22276982073157, Y: 13.242681292835643}, B: geo.Point2D{X: 78.22413320777224, Y: -0.9850926804505474}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 78.22413320777224, Y: -0.9850926804505474}, B: geo.Point2D{X: 64.22974612924781, Y: -19.209701616397275}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 64.22974612924781, Y: -19.209701616397275}, B: geo.Point2D{X: 36.06778403417452, Y: -11.464042848595776}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 36.06778403417452, Y: -11.464042848595776}, B: geo.Point2D{X: 31.306452200102495, Y: 23.694456961346987}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 31.306452200102495, Y: 23.694456961346987}, B: geo.Point2D{X: 66.99027387200998, Y: 45.414062488249165}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 66.99027387200998, Y: 45.414062488249165}, B: geo.Point2D{X: 106.50314641996944, Y: 18.0154812711347}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 106.50314641996944, Y: 18.0154812711347}, B: geo.Point2D{X: 96.501342482201, Y: -35.4576257710638}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 96.501342482201, Y: -35.4576257710638}, B: geo.Point2D{X: 37.502760706480665, Y: -49.83202902727028}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 37.502760706480665, Y: -49.83202902727028}, B: geo.Point2D{X: -3.8556925953062313, Y: 2.946454045599869}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: -3.8556925953062313, Y: 2.946454045599869}, B: geo.Point2D{X: 29.972843445058533, Y: 68.06896053555684}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 29.972843445058533, Y: 68.06896053555684}, B: geo.Point2D{X: 109.58798809413247, Y: 64.00113991957888}, TopHeightM: 30, ObstacleID: "1"},
		{A: geo.Point2D{X: 54.17152917661903, Y: 2.4204803392584027}, B: geo.Point2D{X: 45.36471680725298, Y: 7.6377890871686756}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 45.36471680725298, Y: 7.6377890871686756}, B: geo.Point2D{X: 35.47337617338259, Y: -1.7172817943089393}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 35.47337617338259, Y: -1.7172817943089393}, B: geo.Point2D{X: 42.9541270130278, Y: -17.008296684529494}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 42.9541270130278, Y: -17.008296684529494}, B: geo.Point2D{X: 63.19934071233774, Y: -14.149280552232739}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 63.19934071233774, Y: -14.149280552232739}, B: geo.Point2D{X: 67.50603762975443, Y: 9.337012829806548}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 67.50603762975443, Y: 9.337012829806548}, B: geo.Point2D{X: 43.63165603026554, Y: 22.608168216980925}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 43.63165603026554, Y: 22.608168216980925}, B: geo.Point2D{X: 20.807504481235334, Y: 1.9933944430374477}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 20.807504481235334, Y: 1.9933944430374477}, B: geo.Point2D{X: 34.241223039458, Y: -29.456441958928718}, TopHeightM: 40, ObstacleID: "2"},
		{A: geo.Point2D{X: 34.241223039458, Y: -29.456441958928718}, B: geo.Point2D{X: 71.78919822062679, Y: -26.773559395918383}, TopHeightM: 40, ObstacleID: "2"},
	}

	s := newPathShielding(barriers)
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(0.5, 4) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)
	s.ways(0.5, 4, BeiblattSpectrum{})

	if !slices.ContainsFunc(s.pockets, func(p pocketObstacle) bool { return len(p.alts) > 1 }) {
		t.Fatal("no tied classes")
	}

	forth := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 0.5, 4, barriers, BeiblattSpectrum{})
	back := ComputePathBarrierAttenuation(geo.Point2D{X: 100}, geo.Point2D{}, 4, 0.5, barriers, BeiblattSpectrum{})
	assertSpectrum(t, "swapped", back, forth, 1e-9)
}

// A receiver on the corner at the end of its facade, where the neighbour's
// party wall begins, hears a source in front of the house past its own wings.
// The way round the closed side goes round the back of the house and up the
// party wall to the receiver, and comes round the corner there. An unlinked
// receiver just in front of the facade has that corner as an edge, a hair
// before it; the linked one has it as its last edge, with d_r = 0, and hears
// what the unlinked ones do as they approach the corner.
func TestPocketWayRoundTheReceiversCorner(t *testing.T) {
	t.Parallel()

	house := facadeWithFeatures(-12, 15, 10, [3]float64{-10, -7.4, 3.6}, [3]float64{-0.5, 6.3, 1}, [3]float64{11.5, 14.8, 8.6})
	panels := append(housePanels("house", house), housePanels("neighbour", facadeWithFeatures(15, 24, 12, [3]float64{19.3, 23.9, 4.9}))...)
	source, corner := geo.Point2D{X: -1.7, Y: 2.2}, geo.Point2D{X: 15}

	key := &geo.FacadeKey{BuildingRef: "house", From: corner, To: geo.Point2D{X: 14.8}}
	linked := NormativeScene{Barriers: panels}.forReceiver(ReceiverInput{Point: corner, OwnFacade: key}).Barriers

	s := newPathShielding(linked)
	s.direct(source, corner)

	if !s.findStanding(0, 4) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)
	s.ways(0, 4, BeiblattSpectrum{})

	if len(s.pockets) == 0 {
		t.Fatal("no pocket")
	}

	at := ComputePathBarrierAttenuation(source, corner, 0, 4, linked, BeiblattSpectrum{})
	before := BeiblattSpectrum{}

	for i, y := range []float64{1e-4, 1e-5, 1e-6} {
		front := ComputePathBarrierAttenuation(source, geo.Point2D{X: corner.X, Y: y}, 0, 4, panels, BeiblattSpectrum{})
		assertSpectrum(t, fmt.Sprintf("linked against %g m in front", y), at, front, 0.01)

		if i > 0 {
			assertSpectrum(t, fmt.Sprintf("%g m in front against the step before", y), front, before, 1e-3)
		}

		before = front
	}
}

// BenchmarkPocketPath is a path into the court of a U-shaped house and one
// into a wall coiled round the receiver, where the side ways come from the
// winding classes.
func BenchmarkPocketPath(b *testing.B) {
	coil := polyline("coil", 50,
		geo.Point2D{X: 95, Y: -6}, geo.Point2D{X: 108, Y: -6}, geo.Point2D{X: 108, Y: 8}, geo.Point2D{X: 88, Y: 8}, geo.Point2D{X: 88, Y: -14},
		geo.Point2D{X: 118, Y: -14}, geo.Point2D{X: 118, Y: 18}, geo.Point2D{X: 80, Y: 18}, geo.Point2D{X: 80, Y: -4})

	for _, c := range []struct {
		name     string
		barriers []BarrierSegment
	}{{"court", uShapedHouse()}, {"coil", coil}} {
		b.Run(c.name, func(b *testing.B) {
			// One shielding for every path, as a receiver's paths share one.
			s := newPathShielding(c.barriers)

			for b.Loop() {
				s.direct(geo.Point2D{}, geo.Point2D{X: 100})
				s.attenuation(2, 2, BeiblattSpectrum{})
			}
		})
	}
}
