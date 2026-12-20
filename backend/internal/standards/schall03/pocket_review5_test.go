package schall03

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo"
)

// tiedPockets is a path 100 m long with two obstacles that close pockets on
// its left, ways round each as given, in this order along the path.
func tiedPockets(ways [2][]stringCorner, firstCorners [2]geo.Point2D) *pathShielding {
	s := &pathShielding{totalM: 100}
	s.legs = []pathLeg{directLeg(geo.Point2D{}, geo.Point2D{X: 100})}
	s.sides[leftSide].open = true

	for k, corners := range ways {
		s.obstacles = append(s.obstacles, legObstacle{obstacle: &obstacle{vertices: []obstacleVertex{{at: firstCorners[k]}}}})
		s.pockets = append(s.pockets, pocketObstacle{index: k, closes: [2]bool{true, false}, searched: true, ways: [2]pocketWay{{corners: corners}}})
	}

	return s
}

// Two obstacles close pockets on the same side, with ways round them that
// are equally long. Which of them was kept hung on which came first along the
// path, and that turns round with it. Of ways as long, the one that shields
// least is kept, whatever the order: round fewer edges, and of ways equal in
// plan, the one whose corners stand higher; of ways equal in all of that, the
// one round the obstacle that comes first in the scene.
func TestPocketWaysTiedInLengthDoNotDependOnTheirOrder(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		what  string
		ways  [2][]stringCorner
		first [2]geo.Point2D
		want  int
	}{
		{
			// Both 260 m long: 2·130 and 80 + 100 + 80.
			what: "one edge against two",
			ways: [2][]stringCorner{
				{{xM: 0, yM: 80, topM: 10}, {xM: 100, yM: 80, topM: 10}},
				{{xM: 50, yM: 120, topM: 10}},
			},
			first: [2]geo.Point2D{{X: 0, Y: 80}, {X: 50, Y: 120}},
			want:  1,
		},
		{
			what: "mirrored, the one round the higher obstacle",
			ways: [2][]stringCorner{
				{{xM: 10, yM: 20, topM: 3}, {xM: 30, yM: 20, topM: 3}},
				{{xM: 70, yM: 20, topM: 5}, {xM: 90, yM: 20, topM: 5}},
			},
			first: [2]geo.Point2D{{X: 10, Y: 20}, {X: 70, Y: 20}},
			want:  1,
		},
		{
			what: "mirrored and as high, the obstacle first in the scene",
			ways: [2][]stringCorner{
				{{xM: 10, yM: 20, topM: 5}, {xM: 30, yM: 20, topM: 5}},
				{{xM: 70, yM: 20, topM: 5}, {xM: 90, yM: 20, topM: 5}},
			},
			first: [2]geo.Point2D{{X: 410, Y: 20}, {X: 370, Y: 20}},
			want:  1,
		},
	} {
		want := c.ways[c.want]

		for _, order := range [][2]int{{0, 1}, {1, 0}} {
			s := tiedPockets([2][]stringCorner{c.ways[order[0]], c.ways[order[1]]}, [2]geo.Point2D{c.first[order[0]], c.first[order[1]]})
			s.goRoundPockets(leftSide)

			if got := s.sides[leftSide].corners; !slices.Equal(got, want) {
				t.Errorf("%s, in the order %v: kept the way over %v, want %v", c.what, order, got, want)
			}
		}
	}
}

// mirroredCourts are two U-shaped houses, one round each end of a path 30 m
// long and each the other's mirror image: their ways round the closed side are
// equally long. The house round the receiver is the higher one.
func mirroredCourts(topSource, topReceiver float64) []BarrierSegment {
	ring := uShapedRing()
	atReceiver, atSource := make([]geo.Point2D, len(ring)), make([]geo.Point2D, len(ring))

	for i, p := range ring {
		atReceiver[i] = geo.Point2D{X: (p.X + 200) / 10, Y: p.Y / 10}
		atSource[i] = geo.Point2D{X: 30 - atReceiver[i].X, Y: atReceiver[i].Y}
	}

	return append(ringBarriers(atSource, topSource, "at source"), ringBarriers(atReceiver, topReceiver, "at receiver")...)
}

// The two houses close the same side, with ways round them equally long. The
// way round the one first along the path was kept, and that is the other
// house the other way round: its corners are lower, and the receiver high
// enough above them that it holds the way down. The level moved by 2e-5 dB
// with the direction.
func TestMirroredPocketsDoNotDependOnTheDirection(t *testing.T) {
	t.Parallel()

	barriers := mirroredCourts(2, 3)
	source, receiver := geo.Point2D{}, geo.Point2D{X: 30}

	forth := stringsPast(source, receiver, 1, 3.3, barriers)
	back := stringsPast(receiver, source, 3.3, 1, barriers)

	// The closed side is the left forth and the right back: the way round the
	// higher house both ways.
	for what, way := range map[string][]stringCorner{"forth": forth[leftSide], "back": back[rightSide]} {
		if len(way) == 0 || slices.ContainsFunc(way, func(c stringCorner) bool { return c.topM != 3 }) {
			t.Errorf("%s: the way over %v, want it round the higher house", what, way)
		}
	}

	f := ComputePathBarrierAttenuation(source, receiver, 1, 3.3, barriers, BeiblattSpectrum{})
	b := ComputePathBarrierAttenuation(receiver, source, 3.3, 1, barriers, BeiblattSpectrum{})
	assertSpectrum(t, "swapped", b, f, 1e-9)
}

// neighboursHeld is how many neighbours the shapes of a shielding's
// obstacles hold room for.
func neighboursHeld(s *pathShielding) int {
	held, seen := 0, map[*obstacle]bool{}

	for _, o := range s.known {
		if o == nil || o.pocketShape == nil || seen[o] {
			continue
		}

		seen[o] = true

		for _, row := range o.pocketShape.nbrs {
			held += cap(row)
		}
	}

	return held
}

// needleBowl is a wall of n needles standing up from a shallow bowl, the tip
// of each in sight of every other, which closes a pocket round the receiver
// at (100, 5).
func needleBowl(n int) []BarrierSegment {
	points := make([]geo.Point2D, 0, 2*n+5)

	for k := range n {
		x := 20 + 60*float64(k)/float64(n-1)
		y := 10 + 0.01*(x-50)*(x-50)
		points = append(points, geo.Point2D{X: x - 0.01, Y: y}, geo.Point2D{X: x, Y: y + 3})
	}

	points = append(points,
		geo.Point2D{X: 80.01, Y: 19}, geo.Point2D{X: 80.01, Y: -30}, geo.Point2D{X: 120, Y: -30},
		geo.Point2D{X: 120, Y: 40}, geo.Point2D{X: 90, Y: 40})

	return polyline("bowl", 20, points...)
}

// A shape held every row of neighbours a path listed, and kept them from path
// to path: where corners see many others, the square of its corners. A path
// past 100 needles of needleBowl lists 10,874, past 300 of them 92,674. A path
// holds no more than its limit now, and lists a row past it again at each use,
// charged each time; past the limit, the shape lets go of what it kept as the
// next path starts. The paths come out to the bit as each does on its own,
// and as with no limit, and spend the same work as each on its own.
func TestPocketShapeHoldsNoMoreNeighboursThanItsLimit(t *testing.T) {
	t.Parallel()

	const limit = 100

	for _, c := range []struct {
		name     string
		barriers []BarrierSegment
		receiver geo.Point2D
	}{
		{"needles", needleBowl(50), geo.Point2D{X: 100, Y: 5}},
		{"block", jaggedBlock(300), geo.Point2D{X: 100}},
	} {
		shared := newPathShielding(c.barriers)
		shared.search.rowLimit = limit
		listed := 0

		for k := range 6 {
			source := geo.Point2D{X: -50 + 11.3*float64(k), Y: 60 - 15.1*float64(k)}

			shared.direct(source, c.receiver)
			got := shared.attenuation(2, 3, BeiblattSpectrum{})

			alone := newPathShielding(c.barriers)
			alone.search.rowLimit = limit
			alone.direct(source, c.receiver)

			free := newPathShielding(c.barriers)
			free.direct(source, c.receiver)

			if want, unlimited := alone.attenuation(2, 3, BeiblattSpectrum{}), free.attenuation(2, 3, BeiblattSpectrum{}); got != want || got != unlimited {
				t.Fatalf("%s, path %d: A_bar %v after the others, %v alone, %v with no limit", c.name, k, got, want, unlimited)
			}

			for i := range shared.obstacles {
				if a, b := &shared.obstacles[i], &alone.obstacles[i]; a.pocketWork != b.pocketWork {
					t.Fatalf("%s, path %d: work %d after the others, %d alone", c.name, k, a.pocketWork, b.pocketWork)
				}
			}

			// What it kept, and what this path holds, each with room to grow.
			if held := neighboursHeld(shared); held > 3*limit {
				t.Fatalf("%s, path %d: room for %d neighbours, want no more than for twice the limit of %d", c.name, k, held, limit)
			}

			listed = max(listed, neighboursHeld(free))
		}

		if listed <= 3*limit {
			t.Errorf("%s: a path lists at most %d neighbours, which tests no limit of %d", c.name, listed, limit)
		}
	}
}

// bruteRaisedTops raises the corners of the ways on a path as raiseSharedTops
// did, each corner against every corner of every counting obstacle.
func bruteRaisedTops(s *pathShielding) [2][]stringCorner {
	var raised [2][]stringCorner

	for side := range s.sides {
		raised[side] = slices.Clone(s.sides[side].corners)

		for i := range raised[side] {
			c := &raised[side][i]

			for _, k := range s.counting {
				o := &s.obstacles[k]

				for _, v := range o.placed {
					y := v.yM
					if pathSide(side) == rightSide {
						y = -y
					}

					if !v.hidden && geo.Distance(c.point(), geo.Point2D{X: v.xM, Y: y}) <= onLineToleranceM {
						c.topM = max(c.topM, o.topM)
					}
				}
			}
		}
	}

	return raised
}

// raiseSharedTops looks only at the corners near each in x, and raises them
// as looking at all did, to the bit: on corners at the obstacles' corners, and
// a hair inside and outside onLineToleranceM of them.
func TestRaisedTopsAreThoseOfEveryCornerNear(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(5, 21))
	court := uShapedHouse()
	neighbour := ringBarriers([]geo.Point2D{
		{X: 30, Y: -5}, {X: 50, Y: -20}, {X: 50, Y: 10}, {X: 30, Y: 10}, {X: 30, Y: -5},
	}, 900, "neighbour")

	s := newPathShielding(append(court, neighbour...))
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(1, 6) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)

	if len(s.counting) < 2 {
		t.Fatalf("%d obstacles count, want both", len(s.counting))
	}

	offsets := []float64{0, 0.9e-6, -0.9e-6, 1.1e-6, -1.1e-6, 0.7e-6}

	for side := range s.sides {
		s.sides[side].corners = s.sides[side].corners[:0]

		for _, k := range s.counting {
			for _, v := range s.obstacles[k].placed {
				y := v.yM
				if pathSide(side) == rightSide {
					y = -y
				}

				for range 4 {
					dx, dy := offsets[rng.IntN(len(offsets))], offsets[rng.IntN(len(offsets))]
					s.sides[side].corners = append(s.sides[side].corners, stringCorner{xM: v.xM + dx, yM: y + dy, topM: 100 * rng.Float64()})
				}
			}
		}

		rng.Shuffle(len(s.sides[side].corners), func(i, j int) {
			s.sides[side].corners[i], s.sides[side].corners[j] = s.sides[side].corners[j], s.sides[side].corners[i]
		})
	}

	want := bruteRaisedTops(s)
	s.raiseSharedTops()

	raised := 0

	for side := range s.sides {
		for i, c := range s.sides[side].corners {
			if c != want[side][i] {
				t.Fatalf("side %d, corner %d: %v, want %v", side, i, c, want[side][i])
			}

			raised += boolCount(c.topM == 900)
		}
	}

	if raised == 0 {
		t.Error("no corner was raised")
	}
}

// A search round a pocket stops once the walk it serves is cancelled, and is
// no search past the budget then. A walk whose search would run to the budget,
// seconds, returns at once, abandoned: the check between Teilstücke came
// only after it.
func TestPocketSearchStopsWhenItsWalkIsCancelled(t *testing.T) {
	t.Parallel()

	wall := zigzagWall(20000)
	closed := make(chan struct{})
	close(closed)

	fallbacks := 0
	s := newPathShielding(wall)
	s.pocketFallbacks, s.done = &fallbacks, closed
	s.direct(geo.Point2D{}, geo.Point2D{X: 100})

	if !s.findStanding(2, 2) {
		t.Fatal("nothing stands on the path")
	}

	s.countWiderThan(0)
	s.ways(2, 2, BeiblattSpectrum{})

	if o := &s.obstacles[0]; !s.search.cancelled || !o.pocketOver || o.pocketWork > pocketBudget/100 || fallbacks != 0 {
		t.Errorf("cancelled %v, over %v, work %d, fallbacks %d: want the search stopped at once, not counted", s.search.cancelled, o.pocketOver, o.pocketWork, fallbacks)
	}

	op, err := NewTrainOperationFromZugart("ICE-1-Zug", 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	scene := NormativeScene{
		Segments: []TrackSegment{{
			ID:              "track",
			TrackCenterline: []geo.Point2D{{X: -0.5}, {X: 0.5}},
			Fahrbahn:        FahrbahnartSchwellengleis,
			Surface:         SurfaceCondNone,
			StreckeMaxKPH:   250,
			Operations:      []TrainOperation{*op},
		}},
		Barriers: wall,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = computeNormativeReceiverLevels(ctx, ReceiverInput{ID: "r", Point: geo.Point2D{X: 100}, HeightM: 2}, scene.withLowNoiseWalls())

	if elapsed := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || elapsed > 2*time.Second {
		t.Errorf("error %v after %v, want the walk abandoned for its deadline within a second or two", err, elapsed)
	}
}

// BenchmarkPocketBesideADetailedObstacle is a path into a pocket of a ring of
// 2,000 corners, whose way round the closed side touches hundreds of them,
// past a small round obstacle of 20,000 corners on the line: every corner of
// the way was looked at against each of the round one's.
func BenchmarkPocketBesideADetailedObstacle(b *testing.B) {
	ring := make([]geo.Point2D, 0, 2000)

	for k := range 2000 {
		a, r := 2*math.Pi*float64(k)/2000, 60.0
		if k%2 == 1 {
			r = 60.1
		}

		ring = append(ring, geo.Point2D{X: 100 + r*math.Cos(a), Y: r * math.Sin(a)})
	}

	// The gap is at the top, away from the line.
	ring = append(ring[540:], ring[:460]...)

	round := make([]geo.Point2D, 0, 20001)

	for k := range 20000 {
		a, r := 2*math.Pi*float64(k)/20000, 3.0
		if k%2 == 1 {
			r = 3.0005
		}

		round = append(round, geo.Point2D{X: 10 + r*math.Cos(a), Y: r * math.Sin(a)})
	}

	barriers := append(polyline("ring", 20, ring...), ringBarriers(append(round, round[0]), 30, "round")...)
	s := newPathShielding(barriers)
	k := 0

	for b.Loop() {
		s.direct(geo.Point2D{X: -50 + float64(k%40)}, geo.Point2D{X: 100})
		s.attenuation(2, 2, BeiblattSpectrum{})

		k++
	}

	b.ReportMetric(float64(len(s.sides[leftSide].corners)+len(s.sides[rightSide].corners)), "corners")
}
