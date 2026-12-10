package geo

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// BenchmarkSortRayCrossings is what picks rayCrossingInsertionMax. It runs the
// insertion sort and slices.SortStableFunc over the same inputs, at the ray
// crossing counts a propagation walk actually produces (a handful) and well
// past them, and at three tie densities, because a stable sort's cost depends
// on how many equal keys it has to keep in order.
//
// Each iteration copies the template back over the working slice, since both
// sorts work in place. That copy is timed, and identically in both arms, so
// the comparison stands; the copy-only arm is there to be subtracted when the
// absolute number matters.
func BenchmarkSortRayCrossings(b *testing.B) {
	ties := []struct {
		name    string
		buckets func(length int) int
	}{
		// Every crossing at the same distance: the stable sort's worst case
		// for tie handling, and the insertion sort's best, since nothing moves.
		{name: "ties=all", buckets: func(int) int { return 1 }},
		// Roughly two crossings per distance.
		{name: "ties=half", buckets: func(length int) int { return max(1, length/2) }},
		// Ties rare enough to be incidental, which is the realistic case.
		{name: "ties=none", buckets: func(length int) int { return max(1, 8*length) }},
	}

	impls := []struct {
		name string
		sort func([]RayCrossing)
	}{
		{name: "impl=insertion", sort: insertionSortRayCrossings},
		{name: "impl=stable", sort: sortStableRayCrossings},
		{name: "impl=dispatch", sort: sortRayCrossings},
		{name: "impl=copy-only", sort: func([]RayCrossing) {}},
	}

	for _, length := range []int{2, 4, 8, 16, 32, 64, 256} {
		for _, tie := range ties {
			rng := rand.New(rand.NewPCG(uint64(length), 4242))
			template := randomCrossings(rng, length, tie.buckets(length))
			working := make([]RayCrossing, length)

			for _, impl := range impls {
				b.Run(fmt.Sprintf("len=%d/%s/%s", length, tie.name, impl.name), func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()

					for range b.N {
						copy(working, template)
						impl.sort(working)
					}

					// Keep the sorted slice observable so nothing above is
					// eliminated as dead.
					if !slices.IsSortedFunc(working, func(x, y RayCrossing) int {
						switch {
						case x.DistFromSource < y.DistFromSource:
							return -1
						case x.DistFromSource > y.DistFromSource:
							return 1
						default:
							return 0
						}
					}) && impl.name != "impl=copy-only" {
						b.Fatal("benchmark left an unsorted slice")
					}
				})
			}
		}
	}
}

// BenchmarkNearestEdgeCrossing runs nearestEdgeCrossing, the NEON kernel on
// arm64, and nearestEdgeCrossingGo over the same building rings at UTM
// magnitudes, at edge counts around a perimeter-block building's: an odd
// count runs the scalar tail as well. Each iteration tests one ray against
// one ring, cycling through 1 024 of each so that neither arm sees one
// branch-predictable input.
func BenchmarkNearestEdgeCrossing(b *testing.B) {
	impls := []struct {
		name string
		run  func(x, y, dx, dy []float64, p1 Point2D, dx1, dy1 float64) (float64, int)
	}{
		{name: "impl=dispatch", run: nearestEdgeCrossing},
		{name: "impl=go", run: nearestEdgeCrossingGo},
	}

	const (
		baseX, baseY = 550_000.0, 5_800_000.0
		inputs       = 1024
	)

	for _, edges := range []int{4, 5, 8, 12, 16, 33} {
		rng := rand.New(rand.NewPCG(uint64(edges), 2026))
		rings := make([]edgeSet, inputs)
		starts := make([]Point2D, inputs)
		dirs := make([]Point2D, inputs)

		for i := range inputs {
			cx := baseX + rng.Float64()*100
			cy := baseY + rng.Float64()*100

			for k := range edges {
				a0 := 2 * math.Pi * float64(k) / float64(edges)
				a1 := 2 * math.Pi * float64(k+1) / float64(edges)
				r := 10 + rng.Float64()*5
				x, y := cx+r*math.Cos(a0), cy+r*math.Sin(a0)
				rings[i].add(x, y, cx+r*math.Cos(a1)-x, cy+r*math.Sin(a1)-y)
			}

			starts[i] = Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}
			end := Point2D{X: baseX + rng.Float64()*100, Y: baseY + rng.Float64()*100}
			dirs[i] = Point2D{X: end.X - starts[i].X, Y: end.Y - starts[i].Y}
		}

		for _, impl := range impls {
			b.Run(fmt.Sprintf("edges=%d/%s", edges, impl.name), func(b *testing.B) {
				var sink int

				i := 0
				for b.Loop() {
					e := &rings[i]
					_, edge := impl.run(e.x, e.y, e.dx, e.dy, starts[i], dirs[i].X, dirs[i].Y)
					sink += edge
					i = (i + 1) % inputs
				}

				if sink == math.MinInt {
					b.Log(sink)
				}
			})
		}
	}
}
