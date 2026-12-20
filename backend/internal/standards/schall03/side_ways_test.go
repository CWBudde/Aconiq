package schall03

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// Band indices of the octaves the hand calculations are made for.
const (
	band63Hz = 0
	band1kHz = 4
	band8kHz = 7
)

// addedUp is A_bar of several ways by Gl. 29.
func addedUp(ways ...BeiblattSpectrum) BeiblattSpectrum {
	var sum BeiblattSpectrum

	for f := range sum {
		passed := 0.0
		for _, w := range ways {
			passed += math.Pow(10, -w[f]/10)
		}

		sum[f] = math.Max(0, -10*math.Log10(passed))
	}

	return sum
}

// abarRound is Gl. 18, 21 to 24 and 26 for the way round vertical edges, from
// the plan-view lengths of its stretches: source to first edge, between the
// edges, last edge to receiver. The edges are higher than the way.
func abarRound(totalM, sourceH, receiverH float64, stretchesM ...float64) BeiblattSpectrum {
	planM := 0.0
	for _, m := range stretchesM {
		planM += m
	}

	climb := math.Hypot(planM, receiverH-sourceH) / planM // length along the slope of a metre in plan
	ds, dr := stretchesM[0]*climb, stretchesM[len(stretchesM)-1]*climb
	d := math.Hypot(totalM, receiverH-sourceH)
	z := planM*climb - d
	e := planM*climb - ds - dr

	var abar BeiblattSpectrum

	for f, fm := range BeiblattOctaveBandFrequencies {
		lambda, c3 := 340/fm, 1.0
		if len(stretchesM) > 2 {
			r := 5 * lambda / e
			c3 = (1 + r*r) / (1.0/3 + r*r)
		}

		abar[f] = 10 * math.Log10(3+40/lambda*c3*z*math.Exp(-math.Sqrt(ds*dr*d/(2*z))/2000))
	}

	return abar
}

// stringsPast is the corners of the ways round everything that stands on the direct
// path and obstructs it, left and right, nil where there is no way.
func stringsPast(source, receiver geo.Point2D, sourceH, receiverH float64, barriers []BarrierSegment) [2][]stringCorner {
	s := newPathShielding(barriers)
	s.direct(source, receiver)

	var corners [2][]stringCorner

	if !s.findStanding(sourceH, receiverH) {
		return corners
	}

	s.countWiderThan(0)
	s.ways(sourceH, receiverH, BeiblattSpectrum{})

	for i, side := range s.sides {
		if side.open {
			corners[i] = append([]stringCorner{}, side.corners...)
		}
	}

	return corners
}

func assertCorners(t *testing.T, what string, got []stringCorner, want ...geo.Point2D) {
	t.Helper()

	same := len(got) == len(want) && got != nil
	for i := range want {
		same = same && i < len(got) && geo.Distance(got[i].point(), want[i]) < 1e-9
	}

	if !same {
		t.Errorf("%s: string over %v, want %v", what, got, want)
	}
}

func panelX(x, y0, y1, top float64) BarrierSegment {
	return BarrierSegment{A: geo.Point2D{X: x, Y: y0}, B: geo.Point2D{X: x, Y: y1}, TopHeightM: top}
}

// polyline is one open obstacle.
func polyline(id string, top float64, points ...geo.Point2D) []BarrierSegment {
	return ringBarriers(points, top, id)
}

// The three ways past one wall, by hand.
//
// Source (0, 0) and receiver (80, 0) on the ground, so d = 80 m. The wall at
// x = 40 is 9 m high and ends at y = 30 on the left and y = −9 on the right.
// By 9-40-41 and 30-40-50 the lengths are whole numbers:
//
//	over the top   d_s = d_r = 41 m, z = 82 − 80 = 2 m
//	round the left d_s = d_r = 50 m, z = 100 − 80 = 20 m
//	round the right d_s = d_r = 41 m, z = 2 m
//
//	K_met(2 m)  = exp(−√(41·41·80/(2·2))/2000)   = exp(−183.357576/2000) = 0.91239857
//	K_met(20 m) = exp(−√(50·50·80/(2·20))/2000)  = exp(−70.710678/2000)  = 0.96526236
//
// At 1000 Hz, λ = 0.34 m and 40/λ = 117.647059:
//
//	D_z(2 m)  = 10·lg(3 + 117.647059·2·0.91239857)  = 10·lg 217.682016 = 23.3782 dB
//	D_z(20 m) = 10·lg(3 + 117.647059·20·0.96526236) = 10·lg 2274.20555 = 33.5683 dB
//
// The limit of 20 dB holds for the way over the top alone, and that way has
// A_gr = 1.5 dB taken off (Gl. 19): 18.5 dB.
//
//	A_bar = −10·lg(10^−1.85 + 10^−3.35683 + 10^−2.33782)
//	      = −10·lg(0.01412538 + 0.00043971 + 0.00459386) = −10·lg 0.01915895 = 17.1763 dB
//
// At 63 Hz, λ = 340/63 m and 40/λ = 7.41176471. Both ends are further from each
// other than the wavelength, so the wall counts:
//
//	D_z(2 m)  = 10·lg(3 + 7.41176471·2·0.91239857)  = 10·lg 16.5249671 = 12.1814 dB
//	D_z(20 m) = 10·lg(3 + 7.41176471·20·0.96526236) = 10·lg 146.085949 = 21.6461 dB
//
//	A_bar = −10·lg(10^−1.06814 + 10^−2.16461 + 10^−1.21814)
//	      = −10·lg(0.08547911 + 0.00684529 + 0.06051449) = −10·lg 0.15283889 = 8.1577 dB
func TestWaysPastAWallAddUp(t *testing.T) {
	t.Parallel()

	agr := BeiblattSpectrum{1.5, 1.5, 1.5, 1.5, 1.5, 1.5, 1.5, 1.5}
	wall := []BarrierSegment{panelX(40, -9, 30, 9)}
	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 80}, 0, 0, wall, agr)

	for band, want := range map[int]float64{band63Hz: 8.1577, band1kHz: 17.1763} {
		if !(math.Abs(got[band]-want) < 1e-4) {
			t.Errorf("band %d: A_bar %.5f dB, want %.4f dB", band, got[band], want)
		}
	}
}

// A wall 2 km long is passed over the top alone.
func TestAVeryLongWallIsPassedOverTheTop(t *testing.T) {
	t.Parallel()

	wall := []BarrierSegment{panelX(10, -1000, 1000, 4)}
	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 50}, legSourceH, 3.5, wall, BeiblattSpectrum{})
	top := topDiffractionOnly(geo.Point2D{}, geo.Point2D{X: 50}, legSourceH, 3.5, wall)

	assertSpectrum(t, "2 km of wall", got, top, 0.01)

	if got == top {
		t.Error("the ways round the ends let nothing through, want next to nothing")
	}
}

// A 3 m × 3 m shed behind a 1000 m wall does not open a way through the wall: a
// way round it has to go round the wall too.
func TestAShedBehindALongWallDoesNotWeakenIt(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{Y: 50}
	wall := BarrierSegment{A: geo.Point2D{X: -500, Y: 10}, B: geo.Point2D{X: 500, Y: 10}, TopHeightM: 4, ObstacleID: "wall"}
	shed := ringBarriers(rectRing(-1.5, 25, 1.5, 28), 3, "shed")

	alone := ComputePathBarrierAttenuation(source, receiver, 0, 3.5, []BarrierSegment{wall}, BeiblattSpectrum{})
	both := ComputePathBarrierAttenuation(source, receiver, 0, 3.5, append(shed, wall), BeiblattSpectrum{})

	for f := range alone {
		if !(both[f] > alone[f]-0.01) {
			t.Errorf("band %d: %.2f dB with the shed, want no less than the %.2f dB of the wall alone", f, both[f], alone[f])
		}
	}
}

// A string goes round everything on its side together, in order, and touches
// every corner it has to. It does not matter that the corners are of several
// obstacles, or that one lies behind the source or beyond the receiver.
func TestStringsTouchTheRightCorners(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}

	for _, c := range []struct {
		name        string
		barriers    []BarrierSegment
		left, right []geo.Point2D
	}{
		{
			"a house", ringBarriers(rectRing(40, -6, 60, 10), 20, "house"),
			[]geo.Point2D{{X: 40, Y: 10}, {X: 60, Y: 10}},
			[]geo.Point2D{{X: 40, Y: 6}, {X: 60, Y: 6}},
		},
		{
			// The low wall's end lies under the string from the source to the
			// high one's: 2 < 20·20/70.
			"two walls",
			[]BarrierSegment{panelX(20, -9, 2, 20), panelX(70, -3, 20, 20)},
			[]geo.Point2D{{X: 70, Y: 20}},
			[]geo.Point2D{{X: 20, Y: 9}},
		},
		{
			"a wall back past the source",
			polyline("wall", 20, geo.Point2D{X: 10, Y: -5}, geo.Point2D{X: 10, Y: 10}, geo.Point2D{X: -20, Y: 10}),
			[]geo.Point2D{{X: -20, Y: 10}, {X: 10, Y: 10}},
			[]geo.Point2D{{X: 10, Y: 5}},
		},
		{
			"a wall back past the receiver",
			polyline("wall", 20, geo.Point2D{X: 90, Y: 5}, geo.Point2D{X: 90, Y: -10}, geo.Point2D{X: 130, Y: -10}),
			[]geo.Point2D{{X: 90, Y: 5}},
			[]geo.Point2D{{X: 90, Y: 10}, {X: 130, Y: 10}},
		},
		{
			// The corner at (40, 8) joins two panels and is no free end, and the
			// string turns there all the same: it cannot cut through the wall.
			"an L-shaped wall",
			polyline("wall", 20, geo.Point2D{X: 40, Y: -5}, geo.Point2D{X: 40, Y: 8}, geo.Point2D{X: 80, Y: 8}),
			[]geo.Point2D{{X: 40, Y: 8}, {X: 80, Y: 8}},
			[]geo.Point2D{{X: 40, Y: 5}},
		},
		{
			// The line meets the long wall's end, so the way on the left is the
			// line itself.
			"a wall that just touches the line",
			[]BarrierSegment{panelX(40, -9, 0, 20)},
			[]geo.Point2D{},
			[]geo.Point2D{{X: 40, Y: 9}},
		},
	} {
		got := stringsPast(source, receiver, 1, 1, c.barriers)
		assertCorners(t, c.name+", left", got[leftSide], c.left...)
		assertCorners(t, c.name+", right", got[rightSide], c.right...)
	}
}

// A corner within rounding of the string is not touched: C₃ must not hang on
// the last bit. Nor must the last bit decide whether a wall that ends on the
// line leaves a way there.
func TestStringsDoNotHangOnRounding(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}

	for _, off := range []float64{-1e-9, 0, 1e-9, 1e-7} {
		// The middle of the string from the source over (80, 8) is (40, 4).
		walls := []BarrierSegment{panelX(40, -5, 4+off, 20), panelX(80, -5, 8, 20)}
		assertCorners(t, fmt.Sprintf("%g m off the string", off), stringsPast(source, receiver, 1, 1, walls)[leftSide], geo.Point2D{X: 80, Y: 8})
	}

	assertCorners(t, "a centimetre off the string",
		stringsPast(source, receiver, 1, 1, []BarrierSegment{panelX(40, -5, 4.01, 20), panelX(80, -5, 8, 20)})[leftSide],
		geo.Point2D{X: 40, Y: 4.01}, geo.Point2D{X: 80, Y: 8})

	// A house beside the receiver reaches a corner down to the line beyond it,
	// and the receiver stands under it. Whether that closes the side must not
	// hang on the last bit either: the way over the house comes back round that
	// corner.
	for _, off := range []float64{-1e-9, 0, 1e-9} {
		house := ringBarriers([]geo.Point2D{
			{X: 40, Y: -5}, {X: 50, Y: -5}, {X: 50, Y: 20}, {X: 95, Y: 20}, {X: 105, Y: off}, {X: 110, Y: 25}, {X: 40, Y: 25}, {X: 40, Y: -5},
		}, 20, "house")
		assertCorners(t, fmt.Sprintf("a corner %g m off the line beyond the receiver", off),
			stringsPast(source, receiver, 1, 1, house)[leftSide], geo.Point2D{X: 40, Y: 25}, geo.Point2D{X: 110, Y: 25}, geo.Point2D{X: 105, Y: off})
	}

	// The other end of a wall bent round the source lies on the line behind it.
	// There is a way round it as there is when it ends on either side.
	behind := func(end float64) BeiblattSpectrum {
		return ComputePathBarrierAttenuation(source, receiver, 0, 4, polyline("wall", 20,
			geo.Point2D{X: 10, Y: -150}, geo.Point2D{X: 10, Y: 10}, geo.Point2D{X: -5, Y: 10}, geo.Point2D{X: -5, Y: end}), BeiblattSpectrum{})
	}

	for _, end := range []float64{-1e-7, -1e-9, 0, 1e-9, 1e-7} {
		assertSpectrum(t, fmt.Sprintf("wall that ends at %g m behind the source", end), behind(end), behind(-1e-5), 1e-3)
	}

	at := func(end float64) BeiblattSpectrum {
		return ComputePathBarrierAttenuation(source, receiver, 1, 1, []BarrierSegment{panelX(40, -60, end, 20)}, BeiblattSpectrum{})
	}

	// D_z tends to 10·lg 3 = 4.77 dB as the detour vanishes.
	for f, abar := range at(0) {
		if !(abar > 4.5 && abar < 4.78) {
			t.Errorf("band %d: %.3f dB where the wall touches the line, want a little less than 4.77 dB", f, abar)
		}
	}

	for _, end := range []float64{1e-9, 1e-7, 1e-5} {
		assertSpectrum(t, fmt.Sprintf("wall %g m past the line", end), at(end), at(0), 1e-3)
	}
}

// C₃ and the run between the corners belong to a way round two of them, and a
// way round one has neither. The limit of 20 and 25 dB holds for no side way.
func TestSideWayRoundAHouseIsMultipleDiffraction(t *testing.T) {
	t.Parallel()

	// So high that nothing gets over it but the 25 dB of the limit.
	house := ringBarriers(rectRing(30, -40, 70, 30), 500, "house")
	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 2, 2, house, BeiblattSpectrum{})

	left := abarRound(100, 2, 2, math.Hypot(30, 30), 40, math.Hypot(30, 30))
	right := abarRound(100, 2, 2, 50, 40, 50)
	top := BeiblattSpectrum{25, 25, 25, 25, 25, 25, 25, 25}

	assertSpectrum(t, "house", got, addedUp(top, left, right), 1e-9)

	if left[band1kHz] < 35 || left[band1kHz]-left[band63Hz] < 12 {
		t.Errorf("round the left %v: the scene tests neither the limit nor C₃", left)
	}
}

// TestSideWayDoesNotClimbOverTheTop and the next test pin the height at which a
// side way passes a corner.
//
// REGRESSION (PLAN 1.7): the way round a corner was charged the climb to the
// top of the wall, which multiplies z. A way that goes round a vertical
// Seitenkante never crosses the crest.
func TestSideWayDoesNotClimbOverTheTop(t *testing.T) {
	t.Parallel()

	way := sideWay{corners: []stringCorner{{xM: 50, yM: 5, topM: 20}}}
	got := way.geometry(0, 0, 100)
	want := 2*math.Hypot(50, 5) - 100

	if !(math.Abs(got.Z-want) < 1e-12) || got.IsDouble || got.E != 0 {
		t.Errorf("%+v, want z = %.6f m round one corner", got, want)
	}

	// From 1 m up to 7 m, the way climbs evenly along the string: z is that of
	// the string unrolled.
	way = sideWay{corners: []stringCorner{{xM: 30, yM: 30, topM: 20}, {xM: 70, yM: 30, topM: 20}}}
	got = way.geometry(1, 7, 100)
	planM := 40 + 2*math.Hypot(30, 30)
	want = math.Hypot(planM, 6) - math.Hypot(100, 6)

	if !(math.Abs(got.Z-want) < 1e-12) || !got.IsDouble || !(math.Abs(got.E-40*math.Hypot(planM, 6)/planM) < 1e-12) {
		t.Errorf("%+v, want z = %.6f m and e along the slope", got, want)
	}
}

func TestSideWayPassesNoCornerAboveItsTop(t *testing.T) {
	t.Parallel()

	way := sideWay{corners: []stringCorner{{xM: 50, yM: 5, topM: 3}}}
	got := way.geometry(0, 20, 100) // evenly, the way would pass the corner at 10 m

	leg := math.Hypot(50, 5)
	if !(math.Abs(got.Ds-math.Hypot(leg, 3)) < 1e-12) || !(math.Abs(got.Dr-math.Hypot(leg, 17)) < 1e-12) {
		t.Errorf("%+v, want the corner passed at 3 m", got)
	}

	// Where two obstacles share a corner, it is as high as the higher one,
	// whichever comes first.
	low, high := panelX(50, -9, 5, 10), panelX(50, -7, 5, 15)
	for _, scene := range [][]BarrierSegment{{low, high}, {high, low}} {
		corners := stringsPast(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, scene)[leftSide]
		if len(corners) != 1 || corners[0].topM != 15 {
			t.Errorf("corners %v, want (50, 5) at 15 m", corners)
		}
	}
}

// shortestOnTheLeft is the shortest way from source to receiver to the left of
// the line between them that runs through no obstacle, found by trying every
// way from corner to corner.
func shortestOnTheLeft(source, receiver geo.Point2D, rings [][]geo.Point2D) float64 {
	nodes := []geo.Point2D{source, receiver}

	for _, ring := range rings {
		for _, p := range ring[1:] {
			if p.Y > source.Y {
				nodes = append(nodes, p)
			}
		}
	}

	free := func(a, b geo.Point2D) bool {
		mid := geo.Point2D{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}

		for _, ring := range rings {
			if geo.PointInPolygonInterior(mid, [][]geo.Point2D{ring}) {
				return false
			}

			for i := range len(ring) - 1 {
				_, t, ok := geo.SegmentIntersection(a, b, ring[i], ring[i+1])
				_, u, _ := geo.SegmentIntersection(ring[i], ring[i+1], a, b)

				if ok && t > 1e-9 && t < 1-1e-9 && u > 1e-9 && u < 1-1e-9 {
					return false
				}
			}
		}

		return true
	}

	// Dijkstra over every pair that sees each other.
	dist := make([]float64, len(nodes))
	for i := range dist {
		dist[i] = math.Inf(1)
	}

	dist[0] = 0
	done := make([]bool, len(nodes))

	for range nodes {
		at := -1
		for i := range nodes {
			if !done[i] && (at < 0 || dist[i] < dist[at]) {
				at = i
			}
		}

		done[at] = true

		for i := range nodes {
			if !done[i] && free(nodes[at], nodes[i]) {
				dist[i] = min(dist[i], dist[at]+geo.Distance(nodes[at], nodes[i]))
			}
		}
	}

	return dist[1]
}

// Round houses of any shape that stand across the line, L- and U-shaped ones
// and some that reach past its ends among them, the string is the shortest way
// there is. Where an end of the path is in a pocket, there is no string.
func TestStringsAreTheShortestWays(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	shapes := [][]geo.Point2D{
		{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}},                                                                     // block
		{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.4, Y: 1}, {X: 0, Y: 0}},                                                                                 // triangle
		{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 0.3}, {X: 0.3, Y: 0.3}, {X: 0.3, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}},                                 // L
		{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0.8, Y: 1}, {X: 0.8, Y: 0.2}, {X: 0.2, Y: 0.2}, {X: 0.2, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}}, // U
	}

	var strung, several, behind, pockets int

	for seed := range uint64(4000) {
		rng := rand.New(rand.NewPCG(seed, 11))

		var (
			rings    [][]geo.Point2D
			barriers []BarrierSegment
		)

		for i := range 1 + rng.IntN(3) {
			shape := shapes[rng.IntN(len(shapes))]
			sin, cos := math.Sincos(rng.Float64() * 2 * math.Pi)
			w, h := 4+rng.Float64()*50, 4+rng.Float64()*50
			x, y := rng.Float64()*100, rng.Float64()*20-10

			ring := make([]geo.Point2D, 0, len(shape))
			for _, p := range shape {
				px, py := (p.X-0.5)*w, (p.Y-0.5)*h
				ring = append(ring, geo.Point2D{X: x + cos*px - sin*py, Y: y + sin*px + cos*py})
			}

			// Neither end of the path is in a house, and every house counts.
			inside := geo.PointInPolygonInterior(source, [][]geo.Point2D{ring}) || geo.PointInPolygonInterior(receiver, [][]geo.Point2D{ring})
			panels := ringBarriers(ring, 10, fmt.Sprint("house ", i))

			if inside || len(FindBarrierCrossings(source, receiver, panels)) == 0 {
				continue
			}

			rings, barriers = append(rings, ring), append(barriers, panels...)
		}

		if len(rings) == 0 {
			continue
		}

		s := newPathShielding(barriers)
		s.direct(source, receiver)
		s.findStanding(1, 1)
		s.countWiderThan(0)
		s.ways(1, 1, BeiblattSpectrum{})

		for side := range s.sides {
			if s.sides[side].pocket {
				pockets++

				continue
			}

			seen := rings
			if pathSide(side) == rightSide {
				seen = nil

				for _, ring := range rings {
					turned := make([]geo.Point2D, 0, len(ring))
					for _, p := range ring {
						turned = append(turned, geo.Point2D{X: p.X, Y: -p.Y})
					}

					seen = append(seen, turned)
				}
			}

			corners := s.sides[side].corners
			want := shortestOnTheLeft(source, receiver, seen)

			if got := stringLength(100, corners...); !(math.Abs(got-want) < 1e-6) {
				t.Fatalf("seed %d, side %d: string of %.6f m over %v, want the shortest way, %.6f m", seed, side, got, corners, want)
			}

			strung++
			several += boolCount(len(corners) > 1)
			behind += boolCount(slices.ContainsFunc(corners, func(c stringCorner) bool { return c.xM < 0 || c.xM > 100 }))
		}
	}

	t.Logf("%d strings, %d over several corners, %d past an end of the path, %d pockets", strung, several, behind, pockets)

	if strung < 2000 || several < 1000 || behind < 100 || pockets < 100 || pockets > strung/4 {
		t.Error("the scenes test too little")
	}
}

// Left and right, the order of the obstacles and of their panels, and the ends
// a panel is drawn from change nothing.
func TestShieldingDoesNotDependOnHowTheSceneIsDrawn(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{X: 3, Y: 1}, geo.Point2D{X: 120, Y: 9}
	pockets := 0

	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 12))
		barriers := make([]BarrierSegment, 0, 6*8)

		for i := range 6 {
			x, y := rng.Float64()*115, rng.Float64()*30-20
			w, h := 3+rng.Float64()*25, 3+rng.Float64()*40

			ring := []geo.Point2D{
				{X: x, Y: y},
				{X: x + w, Y: y},
				{X: x + w, Y: y + h},
				{X: x + w*0.7, Y: y + h},
				{X: x + w*0.7, Y: y + h*0.3},
				{X: x + w*0.2, Y: y + h*0.3},
				{X: x + w*0.2, Y: y + h},
				{X: x, Y: y + h},
				{X: x, Y: y},
			}
			if i%3 == 0 {
				ring = ring[:5] // an open wall
			}

			barriers = append(barriers, ringBarriers(ring, 2+rng.Float64()*12, strconv.Itoa(i))...)
		}

		want := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, barriers, BeiblattSpectrum{})

		s := newPathShielding(barriers)
		s.direct(source, receiver)

		if s.findStanding(legSourceH, legReceiverH) {
			pockets += boolCount(slices.ContainsFunc(s.obstacles, func(o legObstacle) bool { return o.closed[0] || o.closed[1] }))
		}

		shuffled := slices.Clone(barriers)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

		for i := range shuffled {
			if i%2 > 0 {
				shuffled[i].A, shuffled[i].B = shuffled[i].B, shuffled[i].A
			}
		}

		got := ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, shuffled, BeiblattSpectrum{})
		assertSpectrum(t, fmt.Sprintf("seed %d, shuffled", seed), got, want, 1e-9)

		mirror := func(p geo.Point2D) geo.Point2D { return geo.Point2D{X: p.X, Y: -p.Y} }
		for i := range shuffled {
			shuffled[i].A, shuffled[i].B = mirror(shuffled[i].A), mirror(shuffled[i].B)
		}

		got = ComputePathBarrierAttenuation(mirror(source), mirror(receiver), legSourceH, legReceiverH, shuffled, BeiblattSpectrum{})
		assertSpectrum(t, fmt.Sprintf("seed %d, mirrored", seed), got, want, 1e-9)
	}

	if pockets < 20 {
		t.Errorf("%d pockets: the scenes test too little", pockets)
	}
}

// uShapedHouse has its court, from x = 60 to 120 and y = −20 to 60, open to the
// right of the path along y = 0 and to nowhere else. The receiver stands in it.
func uShapedHouse() []BarrierSegment {
	return ringBarriers(uShapedRing(), 500, "house")
}

func uShapedRing() []geo.Point2D {
	return []geo.Point2D{
		{X: 50, Y: -20},
		{X: 60, Y: -20},
		{X: 60, Y: 60},
		{X: 120, Y: 60},
		{X: 120, Y: -20},
		{X: 130, Y: -20},
		{X: 130, Y: 70},
		{X: 50, Y: 70},
		{X: 50, Y: -20},
	}
}

// pocketRing is a house ring as the reference sees it.
func pocketRing(ring ...geo.Point2D) pocketScene {
	return pocketScene{lengthM: 100, panels: chain(ring), rings: [][]geo.Point2D{ring}}
}

// The receiver stands in the court of a U-shaped house. On the open side the
// string goes round the tip of the wing the path crosses, both corners of it.
// On the closed side the way goes round the house, over the far wing and back
// up into the court round the tip of that wing.
func TestPocketWayRoundAUShapedHouse(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	house := uShapedHouse()
	got := stringsPast(source, receiver, 2, 2, house)

	assertCorners(t, "open side", got[rightSide], geo.Point2D{X: 50, Y: 20}, geo.Point2D{X: 60, Y: 20})
	assertCorners(t, "closed side", got[leftSide],
		geo.Point2D{X: 50, Y: 70}, geo.Point2D{X: 130, Y: 70}, geo.Point2D{X: 130, Y: -20}, geo.Point2D{X: 120, Y: -20})

	assertSpectrum(t, "A_bar",
		ComputePathBarrierAttenuation(source, receiver, 2, 2, house, BeiblattSpectrum{}),
		addedUp(
			BeiblattSpectrum{25, 25, 25, 25, 25, 25, 25, 25},
			abarRound(100, 2, 2, math.Hypot(50, 70), 80, 90, 10, math.Hypot(20, 20)),
			abarRound(100, 2, 2, math.Hypot(50, 20), 10, math.Hypot(40, 20)),
		), 1e-9)

	// The far wing reaches across the open side's way, from beyond the
	// receiver. The way into the court goes round its corner.
	hooked := []geo.Point2D{
		{X: 50, Y: -20},
		{X: 60, Y: -20},
		{X: 60, Y: 60},
		{X: 120, Y: 60},
		{X: 120, Y: -5},
		{X: 80, Y: -5},
		{X: 80, Y: -30},
		{X: 130, Y: -30},
		{X: 130, Y: 70},
		{X: 50, Y: 70},
		{X: 50, Y: -20},
	}

	assertCorners(t, "open side, cut off", stringsPast(source, receiver, 2, 2, ringBarriers(hooked, 500, "house"))[rightSide],
		geo.Point2D{X: 50, Y: 20}, geo.Point2D{X: 60, Y: 20}, geo.Point2D{X: 80, Y: 5})

	for _, c := range []struct {
		what string
		sc   pocketScene
	}{{"U", pocketRing(uShapedRing()...)}, {"hooked", pocketRing(hooked...)}} {
		what, sc := c.what, c.sc
		want, _ := twoShortest(shortestPerWinding(sc))
		lengths, _, _, _ := sideWays(100, sc.barriers())

		for side := range lengths {
			if math.Abs(lengths[side]-want[side]) > 1e-9 {
				t.Errorf("%s, side %d: way of %.9f m, want the shortest of its class, %.9f m", what, side, lengths[side], want[side])
			}
		}
	}
}

// An open wall bent round the source has its two ends on the same side. The way
// on that side goes round the end in front; the way on the other goes round the
// end behind and back over the wall.
func TestPocketOfAnOpenWallHasTwoWaysOut(t *testing.T) {
	t.Parallel()

	wall := polyline("wall", 20,
		geo.Point2D{X: 10, Y: -15}, geo.Point2D{X: 10, Y: 10}, geo.Point2D{X: -5, Y: 10}, geo.Point2D{X: -5, Y: -4})

	got := stringsPast(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, wall)
	assertCorners(t, "the end in front", got[rightSide], geo.Point2D{X: 10, Y: 15})
	assertCorners(t, "the end behind", got[leftSide], geo.Point2D{X: -5, Y: -4}, geo.Point2D{X: -5, Y: 10}, geo.Point2D{X: 10, Y: 10})
}

// A pocket shortens no way that other obstacles make longer.
func TestPocketBehindALongWall(t *testing.T) {
	t.Parallel()

	wall := panelX(20, -300, 300, 20)
	got := stringsPast(geo.Point2D{}, geo.Point2D{X: 100}, 2, 2, append(uShapedHouse(), wall))

	assertCorners(t, "closed side", got[leftSide], geo.Point2D{X: 20, Y: 300})
	assertCorners(t, "open side", got[rightSide], geo.Point2D{X: 20, Y: 300})
}

// Gl. 17: an obstacle counts in a band only if it is wider than the wavelength,
// at right angles to the path, all of it together. In a band where it does not,
// nothing is in the way: not over it, not round it, and not behind another.
func TestAnObstacleCountsWhereItIsWiderThanTheWavelength(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	abar := func(barriers []BarrierSegment) BeiblattSpectrum {
		return ComputePathBarrierAttenuation(source, receiver, 1, 1, barriers, BeiblattSpectrum{})
	}

	long := panelX(60, -300, 300, 5)
	behind := abar([]BarrierSegment{long})

	for f, fm := range BeiblattOctaveBandFrequencies {
		lambda := 340 / fm // 5.3968 m at 63 Hz

		for _, wide := range []bool{false, true} {
			width := lambda * 0.9999
			if wide {
				width = lambda * 1.0001
			}

			// Aslant, so that its length is twice its width, and off centre.
			post := BarrierSegment{
				A: geo.Point2D{X: 30, Y: -0.3 * width}, B: geo.Point2D{X: 30 + width*math.Sqrt(3), Y: 0.7 * width}, TopHeightM: 5,
			}

			if got := abar([]BarrierSegment{post})[f]; (got > 0) != wide {
				t.Errorf("%g Hz, %.4f m wide: A_bar %.3f dB, want shielding %v", fm, width, got, wide)
			}

			if got := abar([]BarrierSegment{post, long})[f]; (got != behind[f]) != wide {
				t.Errorf("%g Hz, %.4f m wide, before a long wall: A_bar %.6f dB, %.6f dB without it", fm, width, got, behind[f])
			}

			// In ten panels of one obstacle, it is as wide as in one.
			panels := make([]geo.Point2D, 0, 11)

			for i := range 11 {
				share := float64(i) / 10
				panels = append(panels, geo.Point2D{X: post.A.X + share*(post.B.X-post.A.X), Y: post.A.Y + share*(post.B.Y-post.A.Y)})
			}

			if got, want := abar(polyline("post", 5, panels...)), abar([]BarrierSegment{post}); !(math.Abs(got[f]-want[f]) < 1e-9) {
				t.Errorf("%g Hz: A_bar %.6f dB in ten panels, %.6f dB in one", fm, got[f], want[f])
			}
		}
	}
}

// The strings are those round what counts in the band. A post 2 m wide behind a
// wall is there from 250 Hz on, and the string on its side touches it only then.
func TestStringsGoRoundWhatCountsInTheBand(t *testing.T) {
	t.Parallel()

	wall, post := panelX(20, -3, 3, 500), panelX(80, -0.1, 1.9, 500)
	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, []BarrierSegment{wall, post}, BeiblattSpectrum{})

	limit := func(dB float64) BeiblattSpectrum { return BeiblattSpectrum{dB, dB, dB, dB, dB, dB, dB, dB} }
	round := abarRound(100, 1, 1, math.Hypot(20, 3), math.Hypot(80, 3))
	roundBoth := abarRound(100, 1, 1, math.Hypot(20, 3), math.Hypot(60, 1.1), math.Hypot(20, 1.9))

	low, want := addedUp(limit(DzCapSingle), round, round), addedUp(limit(DzCapDouble), roundBoth, round)
	want[0], want[1] = low[0], low[1]

	assertSpectrum(t, "wall and post", got, want, 1e-9)
}

// On a reflected path, the width is that across the leg the obstacle stands on.
func TestWidthIsMeasuredAcrossTheRealLeg(t *testing.T) {
	t.Parallel()

	wall := ReflectingWall{A: geo.Point2D{X: -100, Y: 40}, B: geo.Point2D{X: 200, Y: 40}, HeightM: 60}
	source, receiver := geo.Point2D{}, geo.Point2D{X: 60}
	p := onePath(t, source, receiver, []ReflectingWall{wall}, 0) // off (30, 40): the first leg points along (3, 4)/5

	// 6 m long and along (4, 3)/5, it stands 6·(4·4 − 3·3)/25 = 1.68 m across
	// the first leg. Across the last image's straight line, seen unturned, it
	// would be all its 6 m.
	screen := BarrierSegment{A: geo.Point2D{X: 15 - 2.4, Y: 20 - 1.8}, B: geo.Point2D{X: 15 + 2.4, Y: 20 + 1.8}, TopHeightM: 20}

	got := shieldingAlong(source, receiver, p, []ReflectingWall{wall}, []BarrierSegment{screen})
	if !(got[1] == 0 && got[2] > 1.5) { // 125 Hz: 2.72 m, 250 Hz: 1.36 m
		t.Errorf("A_bar %.3v, want nothing up to 125 Hz and shielding from 250 Hz on", got)
	}
}

// An obstacle makes no path louder than it is without one, though each of the
// ways round a low wall's ends lets a third through and Gl. 19 may let all of
// it over the top.
func TestShieldingIsNeverNegative(t *testing.T) {
	t.Parallel()

	agr := BeiblattSpectrum{15, 15, 15, 15, 15, 15, 15, 15}
	wall := []BarrierSegment{panelX(50, -3, 3, 1.1)}

	got := ComputePathBarrierAttenuation(geo.Point2D{}, geo.Point2D{X: 100}, 1, 1, wall, agr)
	if got != (BeiblattSpectrum{}) {
		t.Errorf("A_bar %v, want 0 dB", got)
	}
}

// A receiver on its own facade, with the source behind the house, has the way
// round the house: the back corner and the facade's. That it stands a little
// way before or behind the facade, or drawn as just on either side of it,
// changes next to nothing.
func TestSideWaysToAReceiverOnItsFacade(t *testing.T) {
	t.Parallel()

	_, panels, key := ownFacadeTestHouse()
	source := geo.Point2D{X: 0, Y: 60}

	at := func(y float64) (BeiblattSpectrum, [2][]stringCorner) {
		receiver := geo.Point2D{X: 0, Y: y}
		scene := NormativeScene{Barriers: panels}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: key})

		return ComputePathBarrierAttenuation(source, receiver, legSourceH, legReceiverH, scene.Barriers, BeiblattSpectrum{}),
			stringsPast(source, receiver, legSourceH, legReceiverH, scene.Barriers)
	}

	want, corners := at(20)
	for _, way := range corners {
		assertCorners(t, "on the facade", way, geo.Point2D{X: 30, Y: 5}, geo.Point2D{X: 40, Y: 5})
	}

	for _, off := range []float64{-0.04, -1e-9, 1e-9, 0.04} {
		got, _ := at(20 + off)
		assertSpectrum(t, fmt.Sprintf("%g m behind the facade", off), got, want, 0.02)
	}
}

// facadeWithFeatures is the outline of a house whose street facade lies on y = 0
// from x0 to x1, its body behind it, down to y = −depth. What stands out in front
// of the facade is given from left to right: from, to and how far.
func facadeWithFeatures(x0, x1, depth float64, features ...[3]float64) []geo.Point2D {
	ring := []geo.Point2D{{X: x0, Y: 0}, {X: x0, Y: -depth}, {X: x1, Y: -depth}, {X: x1, Y: 0}}

	for _, f := range slices.Backward(features) {
		ring = append(ring, geo.Point2D{X: f[1]}, geo.Point2D{X: f[1], Y: f[2]}, geo.Point2D{X: f[0], Y: f[2]}, geo.Point2D{X: f[0]})
	}

	return append(ring, ring[0])
}

// housePanels is the outline as the panels of a building.
func housePanels(ref string, ring []geo.Point2D) []BarrierSegment {
	panels := ringBarriers(ring, 12, ref)
	for i := range panels {
		panels[i].BuildingRef = ref
	}

	return panels
}

// A receiver on a facade hears a source in front of it as a receiver just in
// front does, whatever of the house stands out between them. The way round an
// oriel ends at the facade, and that the house goes on behind the receiver
// closes no side, whether the receiver is 5 cm in front, on the facade or a little
// way behind it.
func TestSideWaysToAFacadeFromTheFront(t *testing.T) {
	t.Parallel()

	oriel, deep, wing := [3]float64{2, 5, 1}, [3]float64{2, 5, 6}, [3]float64{5, 15, 15}

	for _, c := range []struct {
		name             string
		house, neighbour []geo.Point2D
		source           geo.Point2D
		x                float64
		corners          int // that the string in front of the facade touches
	}{
		{"an oriel", facadeWithFeatures(-15, 15, 10, oriel), nil, geo.Point2D{X: 60, Y: 15}, 0, 1},
		{"oriels on both sides", facadeWithFeatures(-15, 15, 10, [3]float64{-6, -3, 1.5}, oriel), nil, geo.Point2D{X: 60, Y: 15}, 0, 1},
		{"a wing", facadeWithFeatures(-15, 15, 10, wing), nil, geo.Point2D{X: 60, Y: 40}, -5, 1},
		{"a wing, near it", facadeWithFeatures(-15, 15, 10, wing), nil, geo.Point2D{X: 60, Y: 5}, 4, 2},
		{"at the corner", facadeWithFeatures(-15, 15, 10, deep), nil, geo.Point2D{X: 60, Y: 15}, -15, 1},
		{"at the party wall", facadeWithFeatures(-15, 15, 10, deep), facadeWithFeatures(-40, -15, 10), geo.Point2D{X: 60, Y: 15}, -15, 1},
		{
			"at the party wall, with the neighbour's oriel",
			facadeWithFeatures(-15, 15, 10), facadeWithFeatures(15, 40, 10, [3]float64{20, 25, 2}),
			geo.Point2D{X: 60, Y: 15},
			15, 1,
		},
	} {
		panels := housePanels("house", c.house)
		if c.neighbour != nil {
			panels = append(panels, housePanels("neighbour", c.neighbour)...)
		}

		key := &geo.FacadeKey{BuildingRef: "house", From: geo.Point2D{X: -15}, To: geo.Point2D{X: 15}}

		for _, y := range []float64{0.05, 1e-9, 0, -1e-9, -0.03} {
			tolerance := 1e-3
			if y == -0.03 {
				tolerance = 0.5 // 3 cm deeper behind the oriel

				if c.x == 15 {
					continue // the path enters the neighbour 9 cm before the party wall
				}
			}

			// As near as a receiver can be that does not touch the facade.
			front := ComputePathBarrierAttenuation(c.source, geo.Point2D{X: c.x, Y: max(y, 1e-5)}, 0, 4, panels, BeiblattSpectrum{})

			receiver := geo.Point2D{X: c.x, Y: y}
			linked := NormativeScene{Barriers: panels}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: key}).Barriers

			if open := stringsPast(c.source, receiver, 0, 4, linked)[rightSide]; len(open) != c.corners {
				t.Errorf("%s, %g m in front: string over %v, want %d corners", c.name, y, open, c.corners)
			}

			assertSpectrum(t, fmt.Sprintf("%s, linked, %g m in front", c.name, y),
				ComputePathBarrierAttenuation(c.source, receiver, 0, 4, linked, BeiblattSpectrum{}), front, tolerance)
		}
	}
}

// facadeComparison is what a random scene tells of the shielding at a receiver on
// a facade.
type facadeComparison struct {
	at, want  float64 // the levels that A_bar stands for, at equal band levels
	shielded  bool
	describes string
}

// transmitted is the level that gets past, over bands of equal level.
func transmitted(abar BeiblattSpectrum) float64 {
	sum := 0.0
	for _, a := range abar {
		sum += math.Pow(10, -a/10)
	}

	return 10 * math.Log10(sum/float64(len(abar)))
}

// The same over random houses with oriels and wings, some in a row with another
// such house, seen from random points in front of the facade, over the direct
// path and over the one off a wall across the street: linked on the facade and
// before it, the receiver hears what an unlinked one just in front does.
func TestLinkedReceiversHearWhatStandsInFrontOfTheirFacade(t *testing.T) {
	t.Parallel()

	var direct, reflected, atEnd int

	worst := map[float64]facadeComparison{}

	for seed := range uint64(3000) {
		rng := rand.New(rand.NewPCG(seed, 14))

		// Features along the facade, at least a metre apart.
		street := func(x0, x1 float64) []geo.Point2D {
			var features [][3]float64

			for x := x0 + 1 + rng.Float64()*8; x < x1-2; x += 1 + rng.Float64()*8 {
				to := min(x+0.5+rng.Float64()*10, x1-rng.Float64())
				features = append(features, [3]float64{x, to, 0.3 + rng.Float64()*rng.Float64()*15})
				x = to
			}

			return facadeWithFeatures(x0, x1, 4+rng.Float64()*12, features...)
		}

		x0, x1 := -5-rng.Float64()*20, 5+rng.Float64()*20
		house := street(x0, x1)
		rings := [][]geo.Point2D{house}

		if seed%3 == 0 {
			rings = append(rings, street(x1, x1+5+rng.Float64()*20))
		}

		// On a stretch of the facade, or at its end.
		edges := make([]int, 0, len(house))
		for i := 3; i < len(house)-1; i++ {
			if house[i].Y == 0 && house[i+1].Y == 0 && house[i].X > house[i+1].X {
				edges = append(edges, i)
			}
		}

		if len(edges) == 0 {
			continue
		}

		edge := edges[rng.IntN(len(edges))]
		share := 0.02 + 0.96*rng.Float64()

		if seed%5 == 0 {
			edge, share = edges[0], 0 // at (x1, 0), where a neighbour's party wall may be

			atEnd++
		}

		x := house[edge].X + share*(house[edge+1].X-house[edge].X)
		source := geo.Point2D{X: rng.Float64()*200 - 100, Y: 0.5 + rng.Float64()*28}

		if slices.ContainsFunc(rings, func(ring []geo.Point2D) bool {
			return geo.PointInPolygonInterior(source, [][]geo.Point2D{ring})
		}) {
			continue
		}

		angle, origin := rng.Float64()*2*math.Pi, geo.Point2D{X: 549_944.64, Y: 5_799_975.52}
		sin, cos := math.Sincos(angle)
		place := func(p geo.Point2D) geo.Point2D {
			return geo.Point2D{X: origin.X + cos*p.X - sin*p.Y, Y: origin.Y + sin*p.X + cos*p.Y}
		}

		var panels []BarrierSegment

		for i, ring := range rings {
			placed := make([]geo.Point2D, 0, len(ring))
			for _, p := range ring {
				placed = append(placed, place(p))
			}

			panels = append(panels, housePanels([]string{"house", "neighbour"}[i], placed)...)
		}

		across := ReflectingWall{A: place(geo.Point2D{X: -300, Y: 30}), B: place(geo.Point2D{X: 300, Y: 30}), HeightM: 200}
		key := &geo.FacadeKey{BuildingRef: "house", From: place(house[edge]), To: place(house[edge+1])}

		// abar is the attenuation on the direct path, or on the one off the wall.
		abar := func(y float64, link *geo.FacadeKey, mirrored bool) (BeiblattSpectrum, bool) {
			receiver := place(geo.Point2D{X: x, Y: y})
			scene := NormativeScene{Barriers: panels, Walls: []ReflectingWall{across}}.forReceiver(ReceiverInput{Point: receiver, OwnFacade: link})

			s := newPathShielding(scene.Barriers)
			if !mirrored {
				s.direct(place(source), receiver)
			} else {
				paths := EnumerateReflectionPaths(place(source), receiver, scene.Walls, 1)
				if len(paths) == 0 {
					return BeiblattSpectrum{}, false
				}

				s.along(place(source), receiver, &paths[0], scene.Walls)
			}

			return s.attenuation(0, 4, BeiblattSpectrum{}), true
		}

		for _, mirrored := range []bool{false, true} {
			for _, y := range []float64{0.05, 0} {
				want, ok := abar(max(y, 1e-5), nil, mirrored)
				got, linkedOK := abar(y, key, mirrored)

				if !ok || !linkedOK {
					continue
				}

				if want != (BeiblattSpectrum{}) && mirrored {
					reflected++
				} else if want != (BeiblattSpectrum{}) {
					direct++
				}

				c := facadeComparison{
					at: transmitted(got), want: transmitted(want), shielded: want != (BeiblattSpectrum{}),
					describes: fmt.Sprintf("seed %d, x = %.3f, source %v, mirrored %v: A_bar %.3f, in front %.3f", seed, x, source, mirrored, got, want),
				}

				if math.Abs(c.at-c.want) >= math.Abs(worst[y].at-worst[y].want) {
					worst[y] = c
				}
			}
		}
	}

	t.Logf("%d direct and %d reflected paths shielded, %d receivers at the end of the facade", direct, reflected, atEnd)

	for _, y := range []float64{0.05, 0} {
		c := worst[y]
		t.Logf("%g m in front: at most %+.4f dB: %s", y, c.at-c.want, c.describes)

		if math.Abs(c.at-c.want) > 0.01 {
			t.Errorf("%g m in front, linked: %.3f dB, want the %.3f dB of an unlinked receiver just in front", y, c.at, c.want)
		}
	}

	if direct < 2000 || reflected < 80 || atEnd < 300 {
		t.Error("the scenes test too little")
	}
}

// Without a link, a facade the receiver stands on exactly is met by the path at
// its end. It touches the sight line there and stands on neither side of it, so
// the sound gets past as it does past an edge on the line, and need not go round
// the house.
func TestUnlinkedReceiverExactlyOnAFacade(t *testing.T) {
	t.Parallel()

	panels := housePanels("house", facadeWithFeatures(-15, 15, 10))

	for _, y := range []float64{1e-9, 0, -1e-9} {
		for side, corners := range stringsPast(geo.Point2D{X: 60, Y: 15}, geo.Point2D{Y: y}, 0, 4, panels) {
			if len(corners) > 0 {
				t.Errorf("%g m in front, side %d: string over %v, want it on the line", y, side, corners)
			}
		}
	}

	// Nor is it behind a wall it stands on.
	wall := []BarrierSegment{{A: geo.Point2D{X: -15}, B: geo.Point2D{X: 15}, TopHeightM: 12}}
	for side, corners := range stringsPast(geo.Point2D{X: 60, Y: 15}, geo.Point2D{}, 0, 4, wall) {
		if len(corners) > 0 {
			t.Errorf("on a wall, side %d: string over %v, want it on the line", side, corners)
		}
	}

	// From behind, the sound does come through the house and goes round it.
	for side, corners := range stringsPast(geo.Point2D{X: 2, Y: -60}, geo.Point2D{}, 0, 4, panels) {
		if len(corners) != 2 {
			t.Errorf("from behind, side %d: string over %v, want two corners", side, corners)
		}
	}
}

// An obstacle in a band it counts in never lets more sound past the others: the
// strings only get longer, and so does the rubber band.
func TestAFurtherObstacleDoesNotWeakenTheSideWays(t *testing.T) {
	t.Parallel()

	source, receiver := geo.Point2D{}, geo.Point2D{X: 100}
	longer := 0

	for seed := range uint64(500) {
		rng := rand.New(rand.NewPCG(seed, 13))
		barriers := make([]BarrierSegment, 0, 5*4)
		last := [2]float64{100, 100}

		for i := range 5 {
			x, y := 5+rng.Float64()*80, rng.Float64()*-30
			barriers = append(barriers, ringBarriers(rectRing(x, y, x+3+rng.Float64()*10, y+30), 10, strconv.Itoa(i))...)

			for side, corners := range stringsPast(source, receiver, 1, 1, barriers) {
				if length := stringLength(100, corners...); length < last[side]-1e-9 {
					t.Fatalf("seed %d, %d houses, side %d: string of %.6f m, %.6f m with one less", seed, i+1, side, length, last[side])
				} else if length > last[side]+0.1 {
					longer++
					last[side] = length
				}
			}
		}
	}

	if longer < 500 {
		t.Errorf("%d strings got longer: the scenes test too little", longer)
	}
}
