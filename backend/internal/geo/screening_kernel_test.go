package geo

import (
	"math"
	"math/rand/v2"
	"testing"
)

// edgeSet is one obstacle's edges in the RayEdges layout.
type edgeSet struct {
	x, y, dx, dy []float64
}

func (e *edgeSet) add(x, y, dx, dy float64) {
	e.x = append(e.x, x)
	e.y = append(e.y, y)
	e.dx = append(e.dx, dx)
	e.dy = append(e.dy, dy)
}

// assertSameNearestEdgeCrossing holds nearestEdgeCrossing, which is a NEON
// kernel on arm64, to the pure-Go loop: the same edge, and t to the bit.
func assertSameNearestEdgeCrossing(t *testing.T, e edgeSet, p1 Point2D, dx1, dy1 float64) {
	t.Helper()

	gotT, gotEdge := nearestEdgeCrossing(e.x, e.y, e.dx, e.dy, p1, dx1, dy1)
	wantT, wantEdge := nearestEdgeCrossingGo(e.x, e.y, e.dx, e.dy, p1, dx1, dy1)

	if gotEdge != wantEdge || math.Float64bits(gotT) != math.Float64bits(wantT) {
		t.Fatalf("edges %+v, ray from %v along (%v, %v): got (%v [%#x], %d), reference (%v [%#x], %d)",
			e, p1, dx1, dy1, gotT, math.Float64bits(gotT), gotEdge, wantT, math.Float64bits(wantT), wantEdge)
	}
}

// crossingEdge is a vertical edge from (x, -1) to (x, 1): the ray from the
// origin along +x crosses it at t = x/10 when the ray runs to (10, 0).
func crossingEdge(e *edgeSet, x float64) { e.add(x, -1, 0, 2) }

// missingEdge is a vertical edge above the ray, which it never crosses.
func missingEdge(e *edgeSet, x float64) { e.add(x, 1, 0, 2) }

func TestNearestEdgeCrossingNoEdges(t *testing.T) {
	t.Parallel()

	for _, e := range []edgeSet{{}, {x: []float64{}, y: []float64{}, dx: []float64{}, dy: []float64{}}} {
		gotT, gotEdge := nearestEdgeCrossing(e.x, e.y, e.dx, e.dy, Point2D{}, 10, 0)
		if gotEdge != -1 || gotT != math.MaxFloat64 {
			t.Fatalf("no edges: got (%v, %d), want (MaxFloat64, -1)", gotT, gotEdge)
		}
	}
}

// TestNearestEdgeCrossingMatchesReferenceTable runs every length from 0 to 9
// with the crossing placed on every edge, two crossings tied between the two
// lanes and across iterations, and the inputs where the bound tests sit on
// their limits or are not numbers at all.
func TestNearestEdgeCrossingMatchesReferenceTable(t *testing.T) {
	t.Parallel()

	origin := Point2D{}

	for n := range 10 {
		// No crossing at all.
		var none edgeSet
		for k := range n {
			missingEdge(&none, float64(k+1))
		}

		assertSameNearestEdgeCrossing(t, none, origin, 10, 0)

		for hit := range n {
			// One crossing, on edge hit.
			var one edgeSet

			for k := range n {
				if k == hit {
					crossingEdge(&one, float64(k+1))
				} else {
					missingEdge(&one, float64(k+1))
				}
			}

			assertSameNearestEdgeCrossing(t, one, origin, 10, 0)

			// Every edge crosses, the nearest is edge hit.
			var all edgeSet

			for k := range n {
				x := 9.0 - float64(k)*0.25
				if k == hit {
					x = 0.5
				}

				crossingEdge(&all, x)
			}

			assertSameNearestEdgeCrossing(t, all, origin, 10, 0)

			// Edge hit ties with every later edge: the lowest index has to win,
			// within a lane, between the lanes and across iterations.
			var tied edgeSet

			for k := range n {
				if k < hit {
					missingEdge(&tied, 3)
				} else {
					crossingEdge(&tied, 3)
				}
			}

			assertSameNearestEdgeCrossing(t, tied, origin, 10, 0)
		}

		// Every pair of edges tied, everything else further away.
		for a := range n {
			for b := a + 1; b < n; b++ {
				var pair edgeSet

				for k := range n {
					if k == a || k == b {
						crossingEdge(&pair, 4)
					} else {
						crossingEdge(&pair, 6+float64(k)*0.1)
					}
				}

				assertSameNearestEdgeCrossing(t, pair, origin, 10, 0)
			}
		}
	}

	nan := math.NaN()
	inf := math.Inf(1)
	tiny := math.SmallestNonzeroFloat64
	negZero := math.Copysign(0, -1)

	// Single edges against the ray from the origin to (10, 0), each in every
	// position of a run of up to five, among edges that cross further away.
	special := map[string][4]float64{
		"crossing at t = 0":               {0, -1, 0, 2},
		"crossing at t = 1":               {10, -1, 0, 2},
		"crossing at u = 0":               {5, 0, 0, 1},
		"crossing at u = 1":               {5, -1, 0, 1},
		"just past t = 1":                 {math.Nextafter(10, 11), -1, 0, 2},
		"just before t = 0":               {math.Nextafter(0, -1), -1, 0, 2},
		"parallel":                        {0, 1, 10, 0},
		"collinear":                       {2, 0, 6, 0},
		"degenerate":                      {5, 0, 0, 0},
		"cross product at the cut":        {5, -1, 0, 1e-13},
		"cross product just above":        {5, -1, 0, 1.0000001e-13},
		"NaN start":                       {nan, -1, 0, 2},
		"NaN direction":                   {5, -1, nan, 2},
		"infinite start":                  {inf, -1, 0, 2},
		"infinite direction":              {5, -1, 0, inf},
		"negative infinite direction":     {5, 1, 0, -inf},
		"denormal direction":              {5, -tiny, 0, 2 * tiny},
		"denormal offset":                 {tiny, -1, 0, 2},
		"overflowing cross products":      {5, -1e300, 1e300, 1e300},
		"u NaN from overflowing products": {1e308, 1e308, 1e308, -1e308},
		"negative zero t":                 {negZero, -1, negZero, 2},
	}

	for name, edge := range special {
		for n := 1; n <= 5; n++ {
			for at := range n {
				var e edgeSet

				for k := range n {
					if k == at {
						e.add(edge[0], edge[1], edge[2], edge[3])
					} else {
						crossingEdge(&e, 7+float64(k)*0.5)
					}
				}

				t.Run(name, func(t *testing.T) {
					t.Parallel()
					assertSameNearestEdgeCrossing(t, e, origin, 10, 0)
				})
			}
		}
	}

	// Rays that are not numbers, infinite or denormal themselves.
	var four edgeSet
	for k := range 4 {
		crossingEdge(&four, float64(k+2))
	}

	for _, ray := range [][2]float64{{nan, 0}, {10, nan}, {inf, 0}, {-inf, 0}, {tiny, 0}, {0, 0}, {10, tiny}} {
		assertSameNearestEdgeCrossing(t, four, origin, ray[0], ray[1])
	}

	// t of +0 and -0 tie: the lower edge wins, and keeps its sign.
	var negative edgeSet
	negative.add(negZero, -1, negZero, 2)

	if got, _ := nearestEdgeCrossingGo(negative.x, negative.y, negative.dx, negative.dy, origin, 10, 0); !math.Signbit(got) {
		t.Fatalf("the negative-zero edge crosses at t = %v, want -0", got)
	}

	for _, order := range [][2]bool{{false, true}, {true, false}} {
		var zeros edgeSet

		for _, neg := range order {
			if neg {
				zeros.add(negZero, -1, negZero, 2)
			} else {
				zeros.add(0, -1, 0, 2)
			}
		}

		assertSameNearestEdgeCrossing(t, zeros, origin, 10, 0)

		// In the second lane of a pair and in the tail as well.
		var shifted edgeSet
		crossingEdge(&shifted, 9)
		shifted.add(zeros.x[0], zeros.y[0], zeros.dx[0], zeros.dy[0])
		shifted.add(zeros.x[1], zeros.y[1], zeros.dx[1], zeros.dy[1])
		assertSameNearestEdgeCrossing(t, shifted, origin, 10, 0)
	}
}

// TestNearestEdgeCrossingMatchesReferenceOnCityRings runs building rings at
// UTM magnitudes, where the cross products cancel as they do in a scene, and
// half the rays end on a vertex.
func TestNearestEdgeCrossingMatchesReferenceOnCityRings(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(5, 2026))

	const baseX, baseY = 550_000.0, 5_800_000.0

	for range 100_000 {
		cx := baseX + rng.Float64()*200
		cy := baseY + rng.Float64()*200
		n := rng.IntN(16)

		var e edgeSet

		ring := make([]Point2D, 0, n+1)

		for k := range n {
			a := 2 * math.Pi * float64(k) / float64(n)
			r := 5 + rng.Float64()*15
			ring = append(ring, Point2D{X: cx + r*math.Cos(a), Y: cy + r*math.Sin(a)})
		}

		if n > 0 {
			ring = append(ring, ring[0])
		}

		for k := 1; k < len(ring); k++ {
			e.add(ring[k-1].X, ring[k-1].Y, ring[k].X-ring[k-1].X, ring[k].Y-ring[k-1].Y)
		}

		p1 := Point2D{X: baseX + rng.Float64()*200, Y: baseY + rng.Float64()*200}
		p2 := Point2D{X: baseX + rng.Float64()*200, Y: baseY + rng.Float64()*200}

		if n > 0 && rng.IntN(2) == 0 {
			p2 = ring[rng.IntN(n)]
		}

		assertSameNearestEdgeCrossing(t, e, p1, p2.X-p1.X, p2.Y-p1.Y)
	}
}

// FuzzNearestEdgeCrossingMatchesReference fuzzes the kernel against the
// pure-Go loop over five edges — two full pairs of lanes and a tail — with
// the edge count cut by n, so every length from 0 to 5 is reached.
func FuzzNearestEdgeCrossingMatchesReference(f *testing.F) {
	f.Add(uint8(5), 0.0, 0.0, 10.0, 0.0,
		5.0, -1.0, 0.0, 2.0, 3.0, -1.0, 0.0, 2.0, 3.0, 1.0, 0.0, -2.0, 8.0, -1.0, 0.0, 2.0, 0.0, -1.0, 0.0, 2.0)
	f.Add(uint8(4), 550_000.0, 5_800_000.0, 100.0, 50.0,
		550_050.0, 5_800_000.0, 0.0, 100.0, 550_060.0, 5_800_000.0, 0.0, 100.0,
		550_050.0, 5_800_100.0, 10.0, 0.0, 550_040.0, 5_800_020.0, 30.0, 0.0, 0.0, 0.0, 0.0, 0.0)
	f.Add(uint8(3), 0.0, 0.0, 1e-160, 1e-160,
		0.0, 1e-160, 1e-160, -1e-160, 0.0, 0.0, 0.0, 0.0, 1e300, 1e300, -1e300, 1e300, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0)
	f.Add(uint8(2), 0.0, 0.0, 1e300, 1e300,
		0.0, 1e300, 1e300, -1e300, 1e308, 1e308, 1e308, -1e308, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0)

	f.Fuzz(func(t *testing.T, n uint8, px, py, dx1, dy1,
		x0, y0, dx0, dy0, x1, y1, dxa, dya, x2, y2, dx2, dy2, x3, y3, dx3, dy3, x4, y4, dx4, dy4 float64,
	) {
		e := edgeSet{
			x:  []float64{x0, x1, x2, x3, x4},
			y:  []float64{y0, y1, y2, y3, y4},
			dx: []float64{dx0, dxa, dx2, dx3, dx4},
			dy: []float64{dy0, dya, dy2, dy3, dy4},
		}
		k := int(n % 6)
		e.x, e.y, e.dx, e.dy = e.x[:k], e.y[:k], e.dx[:k], e.dy[:k]

		assertSameNearestEdgeCrossing(t, e, Point2D{X: px, Y: py}, dx1, dy1)
	})
}

// unfusedCross is a*b - c*d with each product rounded on its own, which is
// what every architecture computes once the products are converted
// explicitly: a fused multiply-subtract keeps one product exact.
func unfusedCross(a, b, c, d float64) float64 { return float64(a*b) - float64(c*d) }

// TestRayCrossingsRoundEachProduct pins the crossing tests to unfused
// arithmetic. An arm64 compiler fuses a*b - c*d into one multiply-subtract
// unless told not to, which moves t's last bits away from amd64's and from a
// NEON kernel that does not fuse. At UTM magnitudes nearly every ray shows the
// difference, so a missing conversion fails here on arm64.
func TestRayCrossingsRoundEachProduct(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(11, 2026))

	const baseX, baseY = 550_000.0, 5_800_000.0

	checked := 0

	for range 20_000 {
		p1 := Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}
		p2 := Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}
		a := Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}
		b := Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}

		dx1, dy1 := p2.X-p1.X, p2.Y-p1.Y
		dx2, dy2 := b.X-a.X, b.Y-a.Y
		dx3, dy3 := a.X-p1.X, a.Y-p1.Y

		denom := unfusedCross(dx1, dy2, dy1, dx2)
		wantT := unfusedCross(dx3, dy2, dy3, dx2) / denom

		gotT, _ := rayEdgeT(dx1, dy1, dx2, dy2, dx3, dy3)
		if math.Float64bits(gotT) != math.Float64bits(wantT) {
			t.Fatalf("rayEdgeT: t = %v, unfused %v", gotT, wantT)
		}

		if _, segT, ok := SegmentIntersection(p1, p2, a, b); ok {
			checked++

			if math.Float64bits(segT) != math.Float64bits(wantT) {
				t.Fatalf("SegmentIntersection: t = %v, unfused %v", segT, wantT)
			}

			// SegmentCrossingWithin answers the same point when it accepts.
			pt, ok := SegmentCrossingWithin(a, b, p1, p2, 0)
			wantPt, _, _ := SegmentIntersection(p1, p2, a, b)

			if !ok || math.Float64bits(pt.X) != math.Float64bits(wantPt.X) ||
				math.Float64bits(pt.Y) != math.Float64bits(wantPt.Y) {
				t.Fatalf("SegmentCrossingWithin: (%v, %v), SegmentIntersection %v", pt, ok, wantPt)
			}
		}
	}

	if checked < 1_000 {
		t.Fatalf("only %d crossings checked", checked)
	}
}
