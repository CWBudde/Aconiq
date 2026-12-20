package schall03

import (
	"fmt"
	"math"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

// jaggedBlock is the U-shaped house of uShapedRing with every wall broken
// into a sawtooth of small steps, about n corners in all: a block merged from
// many houses, as CityGML and OSM give them.
func jaggedBlock(n int) []BarrierSegment {
	return jagged(uShapedRing(), n)
}

// jaggedCourt is a U-shaped block with a court of about a square kilometre,
// the receiver in its corner by the entrance, its walls broken into a sawtooth
// of about n corners: the grid's cells are mostly empty, and a way across the
// court passes through hundreds of them.
func jaggedCourt(n int) []BarrierSegment {
	return jagged([]geo.Point2D{
		{X: 50, Y: -20},
		{X: 60, Y: -20},
		{X: 60, Y: 1000},
		{X: 1000, Y: 1000},
		{X: 1000, Y: -20},
		{X: 1010, Y: -20},
		{X: 1010, Y: 1010},
		{X: 50, Y: 1010},
		{X: 50, Y: -20},
	}, n)
}

// jagged is a ring with every wall broken into a sawtooth of small steps,
// about n corners in all.
func jagged(ring []geo.Point2D, n int) []BarrierSegment {
	perimeter := 0.0
	for i := range len(ring) - 1 {
		perimeter += geo.Distance(ring[i], ring[i+1])
	}

	stepM := perimeter / float64(n)
	jagged := make([]geo.Point2D, 0, n+len(ring))

	for i := range len(ring) - 1 {
		a, b := ring[i], ring[i+1]
		length := geo.Distance(a, b)
		ux, uy := (b.X-a.X)/length, (b.Y-a.Y)/length
		steps := max(1, int(math.Round(length/stepM)))

		for k := range steps {
			t := float64(k) / float64(steps) * length

			// A tooth out of every other step, none at a wall's ends, and none
			// deeper than a step, so that the walls of a corner do not meet.
			off := 0.0
			if k%2 == 1 && k < steps-1 {
				off = min(0.2, 0.3*stepM) // outwards on a counterclockwise ring is to the right
			}

			jagged = append(jagged, geo.Point2D{X: a.X + ux*t + uy*off, Y: a.Y + uy*t - ux*off})
		}
	}

	return ringBarriers(append(jagged, jagged[0]), 20, "block")
}

// BenchmarkPocketBlock is a path into the court of a block of many corners:
// the search round the pocket runs on every path. Along a track, a source's
// paths to a receiver share one shielding, and what the block's corners see
// of each other is kept from one to the next (warm); the first pays for it
// (cold).
func BenchmarkPocketBlock(b *testing.B) {
	for _, n := range []int{300, 1000, 20000} {
		barriers := jaggedBlock(n)
		receiver := geo.Point2D{X: 100}

		b.Run(fmt.Sprint("corners=", n, "/warm"), func(b *testing.B) {
			s := newPathShielding(barriers)
			k := 0

			for b.Loop() {
				// A Teilstück every metre along a track from (-50, 0) to (30, 0).
				s.direct(geo.Point2D{X: -50 + float64(k%80)}, receiver)
				s.attenuation(2, 2, BeiblattSpectrum{})

				k++
			}
		})

		b.Run(fmt.Sprint("corners=", n, "/cold"), func(b *testing.B) {
			for b.Loop() {
				s := newPathShielding(barriers)
				s.direct(geo.Point2D{}, receiver)
				s.attenuation(2, 2, BeiblattSpectrum{})
			}
		})
	}
}

// zigzagWall is a wall of n corners that zigzags along the path from behind
// the source to beyond the receiver, crossing the line between them at almost
// every corner.
func zigzagWall(n int) []BarrierSegment {
	points := make([]geo.Point2D, 0, n)
	for k := range n {
		y := 1.0
		if k%2 == 1 {
			y = -1
		}

		points = append(points, geo.Point2D{X: -10 + 120*float64(k)/float64(n-1), Y: y})
	}

	return polyline("zigzag", 20, points...)
}

// BenchmarkPocketZigzag is one path along a wall that crosses it at almost
// every corner: as many windings as crossings, of which the search keeps those
// it reaches.
func BenchmarkPocketZigzag(b *testing.B) {
	for _, n := range []int{2000, 20000} {
		barriers := zigzagWall(n)

		b.Run(fmt.Sprint("corners=", n), func(b *testing.B) {
			for b.Loop() {
				s := newPathShielding(barriers)
				s.direct(geo.Point2D{}, geo.Point2D{X: 100})
				s.attenuation(2, 2, BeiblattSpectrum{})
			}
		})
	}
}
