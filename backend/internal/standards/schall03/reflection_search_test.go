package schall03

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// The reference the reflection search is held to: every wall sequence up to
// the third order, with no pruning at all, each tested by arithmetic the
// search does not use. The receiver is mirrored instead of the source, and the
// path is walked forwards, from the source through its bounces.

// tracedPath is a path as the reference finds it.
type tracedPath struct {
	walls   []int
	bounces []geo.Point2D
	length  float64
	// doubtful marks a path that rounding decides: a bounce at the end of its
	// wall, a leg along a wall, or a wall at the limit of Gl. 27. Random scenes
	// hold next to none, and neither side is held to one.
	doubtful bool
}

const doubtM = 1e-5

func mirroredPoint(p geo.Point2D, w ReflectingWall) geo.Point2D {
	length := w.Length()
	nx, ny := -(w.B.Y-w.A.Y)/length, (w.B.X-w.A.X)/length
	off := (p.X-w.A.X)*nx + (p.Y-w.A.Y)*ny

	return geo.Point2D{X: p.X - 2*off*nx, Y: p.Y - 2*off*ny}
}

// traceByHand walks source → walls → receiver and reports whether that is a
// path. A doubtful one is reported as a path.
func traceByHand(source, receiver geo.Point2D, walls []ReflectingWall, sequence []int) (tracedPath, bool) {
	n := len(sequence)
	path := tracedPath{walls: slices.Clone(sequence), bounces: make([]geo.Point2D, n)}

	// images[k] is the receiver as it is seen from before bounce k.
	images := make([]geo.Point2D, n+1)
	images[n] = receiver

	for k := n - 1; k >= 0; k-- {
		images[k] = mirroredPoint(images[k+1], walls[sequence[k]])
	}

	off := func(p geo.Point2D, w ReflectingWall) float64 {
		return ((w.B.X-w.A.X)*(p.Y-w.A.Y) - (w.B.Y-w.A.Y)*(p.X-w.A.X)) / w.Length()
	}

	at := source

	for k, i := range sequence {
		w := walls[i]
		near, far := off(at, w), off(images[k], w)

		if math.Abs(near) < doubtM || math.Abs(far) < doubtM {
			path.doubtful = true
		}

		if near*far >= 0 {
			return path, path.doubtful
		}

		share := near / (near - far)
		p := geo.Point2D{X: at.X + share*(images[k].X-at.X), Y: at.Y + share*(images[k].Y-at.Y)}

		along := ((p.X-w.A.X)*(w.B.X-w.A.X) + (p.Y-w.A.Y)*(w.B.Y-w.A.Y)) / w.Length()
		if math.Abs(along) < doubtM || math.Abs(along-w.Length()) < doubtM {
			path.doubtful = true
		} else if along < 0 || along > w.Length() {
			return path, path.doubtful
		}

		if (w.InteriorSide == geo.LineSideLeft && near > 0) || (w.InteriorSide == geo.LineSideRight && near < 0) {
			return path, path.doubtful
		}

		path.bounces[k], at = p, p
	}

	route := append(append([]geo.Point2D{source}, path.bounces...), receiver)
	for k := range len(route) - 1 {
		path.length += geo.Distance(route[k], route[k+1])
	}

	travelled := 0.0

	for k, i := range sequence {
		w := walls[i]
		travelled += geo.Distance(route[k], route[k+1])
		cosBeta := math.Abs(off(route[k], w)) / geo.Distance(route[k], route[k+1])
		have := math.Min(w.Length(), w.HeightM) * cosBeta
		need := math.Sqrt(2 * speedOfSound / 63 * travelled * (path.length - travelled) / path.length)

		if math.Abs(have-need) < doubtM {
			path.doubtful = true
		} else if have < need {
			return path, path.doubtful
		}
	}

	return path, true
}

// everySequence calls visit with every wall sequence of order 1 to 3 without
// the same wall twice in a row, in the order the search answers in.
func everySequence(walls int, visit func(sequence []int)) {
	for i := range walls {
		visit([]int{i})
	}

	for i := range walls {
		for j := range walls {
			if j != i {
				visit([]int{i, j})
			}
		}
	}

	for i := range walls {
		for j := range walls {
			for k := range walls {
				if j != i && k != j {
					visit([]int{i, j, k})
				}
			}
		}
	}
}

// randomScene is four rectangular buildings with an interior side and four
// free walls, turned by angle and moved to origin, some of them high enough for
// Gl. 27 at every order.
func randomScene(rng *rand.Rand, angle float64, origin geo.Point2D) ([]ReflectingWall, func(x, y float64) geo.Point2D) {
	sin, cos := math.Sincos(angle)
	place := func(x, y float64) geo.Point2D {
		return geo.Point2D{X: origin.X + cos*x - sin*y, Y: origin.Y + sin*x + cos*y}
	}

	walls := make([]ReflectingWall, 0, 20)

	for range 4 {
		x, y := rng.Float64()*200, rng.Float64()*200
		w, d := 15+rng.Float64()*50, 15+rng.Float64()*50
		ring := []geo.Point2D{place(x, y), place(x+w, y), place(x+w, y+d), place(x, y+d)}
		height := 15 + rng.Float64()*40

		for i, a := range ring {
			walls = append(walls, ReflectingWall{
				A: a, B: ring[(i+1)%len(ring)], HeightM: height, InteriorSide: geo.RingInteriorSide(ring),
			})
		}
	}

	for range 4 {
		x, y := rng.Float64()*200, rng.Float64()*200
		walls = append(walls, ReflectingWall{
			A: place(x, y), B: place(x+rng.Float64()*160-80, y+rng.Float64()*160-80), HeightM: 60,
		})
	}

	return walls, place
}

func TestReflectionSearchFindsWhatEverySequenceHolds(t *testing.T) {
	t.Parallel()

	var byOrder [MaxReflectionOrder + 1]int

	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 1))

		angle, origin := 0.0, geo.Point2D{}
		if seed%3 > 0 {
			angle = rng.Float64() * 2 * math.Pi
		}

		if seed%2 > 0 {
			origin = geo.Point2D{X: 549_944.64, Y: 5_799_975.52}
		}

		walls, place := randomScene(rng, angle, origin)

		for range 4 {
			source := place(rng.Float64()*200, rng.Float64()*200)
			receiver := place(rng.Float64()*200, rng.Float64()*200)

			want := map[string]tracedPath{}
			doubtful := map[string]bool{}

			var order []string

			everySequence(len(walls), func(sequence []int) {
				path, ok := traceByHand(source, receiver, walls, sequence)
				key := fmt.Sprint(sequence)

				switch {
				case path.doubtful:
					doubtful[key] = true
				case ok:
					want[key] = path
					order = append(order, key)
					byOrder[len(sequence)]++
				}
			})

			var got []string

			for _, p := range EnumerateReflectionPaths(source, receiver, walls, MaxReflectionOrder) {
				key := fmt.Sprint(p.Walls)
				if doubtful[key] {
					continue
				}

				got = append(got, key)

				path, ok := want[key]
				if !ok {
					continue
				}

				if math.Abs(p.TotalDist-path.length) > 1e-6 {
					t.Errorf("seed %d, path %s: length %v, want %v", seed, key, p.TotalDist, path.length)
				}

				for k, g := range p.Geometries {
					if geo.Distance(g.ReflectionPoint, path.bounces[k]) > 1e-6 {
						t.Errorf("seed %d, path %s: bounce %d at %v, want %v", seed, key, k, g.ReflectionPoint, path.bounces[k])
					}
				}
			}

			if !slices.Equal(got, order) {
				t.Errorf("seed %d, %v to %v: paths %v, want %v", seed, source, receiver, got, order)
			}
		}
	}

	t.Logf("paths compared, by order: %v", byOrder[1:])

	if byOrder[1] < 100 || byOrder[2] < 100 || byOrder[3] < 100 {
		t.Errorf("%v paths by order: the scenes test too little", byOrder[1:])
	}
}

// On a grid of whole metres, sources and receivers stand on the lines of walls
// and bounces fall on corners. Rounding decides there, so the search is held to
// its own test of a path, over every sequence: skipping walls must lose nothing
// at a tie either.
func TestReflectionSearchLosesNothingAtTies(t *testing.T) {
	t.Parallel()

	var compared, doubled int

	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 2))
		origin := geo.Point2D{}

		if seed%2 > 0 {
			origin = geo.Point2D{X: 549_944.7, Y: 5_799_975.3}
		}

		grid := func() geo.Point2D {
			return geo.Point2D{X: origin.X + 10*float64(rng.IntN(7)), Y: origin.Y + 10*float64(rng.IntN(7))}
		}

		var walls []ReflectingWall

		for len(walls) < 12 {
			a, b := grid(), grid()
			if a == b {
				continue
			}

			mid := geo.Point2D{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
			walls = append(
				walls,
				ReflectingWall{A: a, B: b, HeightM: 80, InteriorSide: geo.LineSide(rng.IntN(3) - 1)},
				ReflectingWall{A: a, B: mid, HeightM: 80},
			)
		}

		for range 6 {
			source, receiver := grid(), grid()
			search := newReflectionSearch(receiver, walls, MaxReflectionOrder)

			var want [][]int

			for order := 1; order <= MaxReflectionOrder; order++ {
				var found []ReflectionPath

				everySequence(len(walls), func(sequence []int) {
					if len(sequence) != order {
						return
					}

					path, ok := search.trace(mirroredSource(source, walls, sequence), sequence[order-1])
					if !ok {
						return
					}

					if order > 1 && slices.ContainsFunc(found, func(p ReflectionPath) bool { return p.sameBounces(&path) }) {
						doubled++

						return
					}

					found = append(found, path)
				})

				for _, p := range found {
					want = append(want, p.Walls)
				}
			}

			got := make([][]int, 0, len(want))
			for _, p := range EnumerateReflectionPaths(source, receiver, walls, MaxReflectionOrder) {
				got = append(got, p.Walls)
			}

			compared += len(want)

			if !slices.EqualFunc(got, want, slices.Equal) {
				t.Errorf("seed %d, %v to %v: paths %v, want %v", seed, source, receiver, got, want)
			}
		}
	}

	t.Logf("%d paths compared, %d repeats left out", compared, doubled)

	if compared < 500 || doubled < 20 {
		t.Errorf("%d paths, %d repeats: the scenes test too little", compared, doubled)
	}
}

// mirroredSource is source mirrored over all but the last wall of a sequence.
func mirroredSource(source geo.Point2D, walls []ReflectingWall, sequence []int) *mirrorImage {
	image := &mirrorImage{}
	image.points[0] = source

	for _, i := range sequence[:len(sequence)-1] {
		next := image.over(i, &walls[i])
		image = &next
	}

	return image
}

// canyonSource and canyonReceiver stand 400 m apart on the axis of the street of
// canyonWalls.
var canyonSource, canyonReceiver = geo.Point2D{}, geo.Point2D{X: 400}

// canyonWalls is a street 200 m wide between a short wall on its north side and
// a long one on its south side. A path north, south, receiver bounces at x = 100 and x = 300; the
// north wall's own reflection, at x = 200.
func canyonWalls(northFrom, northTo float64) []ReflectingWall {
	return []ReflectingWall{
		{A: geo.Point2D{X: northFrom, Y: 100}, B: geo.Point2D{X: northTo, Y: 100}, HeightM: 90},
		{A: geo.Point2D{X: -500, Y: -100}, B: geo.Point2D{X: 900, Y: -100}, HeightM: 90},
	}
}

func hasPath(paths []ReflectionPath, walls ...int) bool {
	return slices.ContainsFunc(paths, func(p ReflectionPath) bool { return slices.Equal(p.Walls, walls) })
}

// The north wall reflects to the receiver, but a path over both walls would
// meet it 50 m beyond its end: there is none (Nr. 6.6, "konstruierbar").
func TestReflectionSearchDropsAPathThatMissesAnEarlierWall(t *testing.T) {
	t.Parallel()

	walls := canyonWalls(150, 250)
	paths := EnumerateReflectionPaths(canyonSource, canyonReceiver, walls, MaxReflectionOrder)

	if !hasPath(paths, 0) || !hasPath(paths, 1) {
		t.Fatalf("paths %v: want one off each wall", pathWallLists(paths))
	}

	if hasPath(paths, 0, 1) {
		t.Errorf("paths %v: the one over both walls misses the north wall", pathWallLists(paths))
	}
}

// The north wall ends before the point of its own reflection, and still has the
// first bounce of the path over both walls on it.
func TestReflectionSearchFindsAPathWhosePrefixIsNone(t *testing.T) {
	t.Parallel()

	walls := canyonWalls(50, 150)
	paths := EnumerateReflectionPaths(canyonSource, canyonReceiver, walls, MaxReflectionOrder)

	if hasPath(paths, 0) {
		t.Fatalf("paths %v: the north wall reflects nothing by itself", pathWallLists(paths))
	}

	i := slices.IndexFunc(paths, func(p ReflectionPath) bool { return slices.Equal(p.Walls, []int{0, 1}) })
	if i < 0 {
		t.Fatalf("paths %v: the one over both walls is missing", pathWallLists(paths))
	}

	// D_Ir looks along the real first leg, to (100, 100) and not to (200, 100).
	first := paths[i].Geometries[0]
	if geo.Distance(first.ReflectionPoint, geo.Point2D{X: 100, Y: 100}) > 1e-9 {
		t.Errorf("first bounce at %v, want (100, 100)", first.ReflectionPoint)
	}

	if _, sinDelta2 := reflectedRayTerms(canyonSource, paths[i], 1, 0, 1); math.Abs(sinDelta2-0.5) > 1e-9 {
		t.Errorf("sin² of the angle to the track %v, want 0.5", sinDelta2)
	}

	// d_so and d_or of Gl. 27 are the path's own lengths before and after it.
	leg := math.Sqrt2 * 100
	if math.Abs(first.DSO-leg) > 1e-9 || math.Abs(first.DOR-3*leg) > 1e-9 {
		t.Errorf("first bounce: d_so %v, d_or %v, want %v and %v", first.DSO, first.DOR, leg, 3*leg)
	}
}

// Gl. 27 holds every wall of a path to its size, the first as the last. A 90 m
// wall passes it at both bounces of the canyon; at 40 m height it does not.
func TestReflectionSearchChecksTheSizeOfEveryWall(t *testing.T) {
	t.Parallel()

	for low := range 2 {
		walls := canyonWalls(50, 150)
		walls[low].HeightM = 40

		if paths := EnumerateReflectionPaths(canyonSource, canyonReceiver, walls, MaxReflectionOrder); hasPath(paths, 0, 1) {
			t.Errorf("wall %d only 40 m high: paths %v still hold the one over both", low, pathWallLists(paths))
		}
	}
}

// A wall that only just passes Gl. 27 is not passed over. With source and
// receiver at one point 20 m in front of it, the shortest way there can be over
// the wall is the way over it, and it must be wider than √(λ · 20 m).
func TestReflectionSearchAtTheLimitOfTheWallSize(t *testing.T) {
	t.Parallel()

	limit := math.Sqrt(speedOfSound / 63 * 20)

	for _, c := range []struct {
		size float64
		want int
	}{{limit * 1.001, 1}, {limit * 0.999, 0}} {
		wall := ReflectingWall{A: geo.Point2D{X: -50}, B: geo.Point2D{X: 50}, HeightM: c.size}

		at := geo.Point2D{Y: 20}
		if paths := EnumerateReflectionPaths(at, at, []ReflectingWall{wall}, 1); len(paths) != c.want {
			t.Errorf("wall %.3f m high, limit %.3f m: paths %v, want %d", c.size, limit, pathWallLists(paths), c.want)
		}
	}
}

// No path bounces off a building wall from within the building, at any bounce.
func TestReflectionSearchBouncesOffOuterSidesOnly(t *testing.T) {
	t.Parallel()

	for inner := range 2 {
		walls := canyonWalls(50, 150)
		// The street lies to the right of the north wall, and to the left of
		// the south wall.
		sides := []geo.LineSide{geo.LineSideRight, geo.LineSideLeft}

		walls[inner].InteriorSide = -sides[inner]
		if paths := EnumerateReflectionPaths(canyonSource, canyonReceiver, walls, MaxReflectionOrder); !hasPath(paths, 0, 1) {
			t.Errorf("wall %d seen from outside: paths %v miss the one over both walls", inner, pathWallLists(paths))
		}

		walls[inner].InteriorSide = sides[inner]
		if paths := EnumerateReflectionPaths(canyonSource, canyonReceiver, walls, MaxReflectionOrder); hasPath(paths, 0, 1) {
			t.Errorf("wall %d seen from inside: paths %v still hold the one over both", inner, pathWallLists(paths))
		}
	}
}

// Two walls that meet at a right angle throw a sound back where it came from,
// and the two bounces run together where source, corner and receiver are in
// line. A leg between two bounces has a length, so that is no path; beside it
// there is exactly one, over one wall first or over the other.
func TestReflectionSearchAtACorner(t *testing.T) {
	t.Parallel()

	corner := []ReflectingWall{
		{A: geo.Point2D{}, B: geo.Point2D{X: 60}, HeightM: 60},
		{A: geo.Point2D{}, B: geo.Point2D{Y: 60}, HeightM: 60},
	}

	for _, c := range []struct {
		receiver geo.Point2D
		want     int
	}{
		{geo.Point2D{X: 40, Y: 40}, 0},
		{geo.Point2D{X: 40, Y: 39}, 1},
		{geo.Point2D{X: 39, Y: 40}, 1},
	} {
		paths := EnumerateReflectionPaths(geo.Point2D{X: 20, Y: 20}, c.receiver, corner, 2)

		second := 0
		for _, p := range paths {
			second += boolCount(p.Order == 2)
		}

		if second != c.want {
			t.Errorf("receiver %v: paths %v, want %d of order 2", c.receiver, pathWallLists(paths), c.want)
		}
	}
}

// A wall split in two is one wall: a path of higher order whose bounce falls on
// the joint counts once. A single bounce on the joint counts for either half.
// The lengths are powers of two, so that the bounces fall exactly on it.
func TestReflectionSearchCountsAJointOnce(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 512}
	split := func(joint float64) []ReflectingWall {
		return []ReflectingWall{
			{A: geo.Point2D{X: joint - 128, Y: 128}, B: geo.Point2D{X: joint, Y: 128}, HeightM: 128},
			{A: geo.Point2D{X: joint, Y: 128}, B: geo.Point2D{X: joint + 128, Y: 128}, HeightM: 128},
			{A: geo.Point2D{X: -512, Y: -128}, B: geo.Point2D{X: 1536, Y: -128}, HeightM: 128},
		}
	}

	// Over both sides of the street, the bounce on the north side is at x = 128.
	if paths := EnumerateReflectionPaths(source, receiver, split(128), 2); !hasPath(paths, 0, 2) || hasPath(paths, 1, 2) {
		t.Errorf("joint at 128 m: paths %v, want the one over it once, off wall 0", pathWallLists(paths))
	}

	// Off the north side alone, at x = 256.
	if paths := EnumerateReflectionPaths(source, receiver, split(256), 1); !hasPath(paths, 0) || !hasPath(paths, 1) {
		t.Errorf("joint at 256 m: paths %v, want one off either half", pathWallLists(paths))
	}
}

// What a path is does not depend on what else stands in the scene: a screen
// that no path meets changes nothing, at a building with a courtyard either.
func TestReflectedLevelIsTheSameWithAScreenFarAway(t *testing.T) {
	t.Parallel()

	walls, _ := yardScene(yardBlockRings())
	track := yardTrack(t, -100, 100, 0)
	away := []BarrierSegment{{A: geo.Point2D{X: 5000, Y: 5000}, B: geo.Point2D{X: 5100, Y: 5000}, TopHeightM: 5}}

	for _, at := range []geo.Point2D{{X: 2, Y: 50}, {X: -50, Y: 15}} {
		without := yardLevel(t, at.X, at.Y, nil, NormativeScene{Segments: track, Walls: walls})
		with := yardLevel(t, at.X, at.Y, nil, NormativeScene{Segments: track, Walls: walls, Barriers: away})

		if !(math.Abs(with-without) < 1e-9) {
			t.Errorf("%v: %.9f dB with a screen far away, %.9f dB without", at, with, without)
		}
	}
}

func pathWallLists(paths []ReflectionPath) [][]int {
	out := make([][]int, len(paths))
	for i, p := range paths {
		out[i] = p.Walls
	}

	return out
}
