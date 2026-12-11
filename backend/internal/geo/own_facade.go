package geo

import "math"

// FacadeCoplanarToleranceM is how far both ends of a wall may lie off the line
// of a facade and still belong to it. Imported footprints split one facade at
// vertices that are not exactly collinear; a wall further off than this is a
// projection or a recess with a plane of its own.
const FacadeCoplanarToleranceM = 0.05

// Coplanar reports whether the wall from a to b lies in the plane of the
// facade, the line through the key's endpoints extended both ways. It says
// nothing about which building the wall belongs to: the caller compares
// BuildingRef first, because a neighbour's facade across a party wall is
// coplanar without being the receiver's own.
func (k *FacadeKey) Coplanar(a, b Point2D) bool {
	dx, dy := k.To.X-k.From.X, k.To.Y-k.From.Y

	length := math.Hypot(dx, dy)
	if !(length > 0) {
		return false
	}

	offLine := func(p Point2D) float64 {
		return math.Abs(dx*(p.Y-k.From.Y)-dy*(p.X-k.From.X)) / length
	}

	return offLine(a) <= FacadeCoplanarToleranceM && offLine(b) <= FacadeCoplanarToleranceM
}

// LineSide is the side of a directed line a point or an area lies on.
type LineSide int8

const (
	LineSideRight LineSide = -1
	// LineSideNone is a point on the line, or an area that has no side.
	LineSideNone LineSide = 0
	LineSideLeft LineSide = 1
)

// SideOfLine is the side of the line from a to b that p lies on.
func SideOfLine(a, b, p Point2D) LineSide {
	return lineSideOf((b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X))
}

// RingInteriorSide is the side of every edge of a simple ring, walked in the
// order its vertices are written, that the ring's interior lies on. The ring
// may be closed or open; a degenerate one has no side.
//
// The area is summed relative to the first vertex, because projected
// coordinates are millions of metres and their products would swamp a small
// footprint's.
func RingInteriorSide(ring []Point2D) LineSide {
	if len(ring) < 3 {
		return LineSideNone
	}

	origin := ring[0]

	var doubled float64

	for i := 1; i+1 < len(ring); i++ {
		ax, ay := ring[i].X-origin.X, ring[i].Y-origin.Y
		bx, by := ring[i+1].X-origin.X, ring[i+1].Y-origin.Y
		doubled += ax*by - ay*bx
	}

	return lineSideOf(doubled)
}

func lineSideOf(cross float64) LineSide {
	switch {
	case cross > 0:
		return LineSideLeft
	case cross < 0:
		return LineSideRight
	default:
		return LineSideNone
	}
}
