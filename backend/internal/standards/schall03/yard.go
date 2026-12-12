package schall03

import (
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// Courtyards: the holes of a building's footprint.
//
// A hole's walls are panels and reflecting walls of the building's obstacle,
// numbered by yard (BarrierSegment.Yard). A building with a yard is an obstacle
// like any other, but for lateral diffraction (Nr. 6.5). The only way between a
// yard and the outside, or another yard, is over the roof, so a path with such
// a leg has no lateral variant: not round this building, nor round any other
// obstacle on any of its legs, because A_bar is one value for the whole path. A
// leg within one yard has none round this building.
//
// Which side of the building a leg leads to is a question of where it runs, so
// it is asked of the leg's own ends, its bounces included, and never of an
// image.

// yardToleranceM is how far outside a yard's walls a point still counts as in
// the yard, so that an Immissionsort (Nr. 2.2.10) or a bounce on a yard wall
// does.
const yardToleranceM = 1e-6

// yardAt is the number of the yard p lies in or on a wall of, 0 for none,
// among the panels of one obstacle.
func yardAt(panels []BarrierSegment, p geo.Point2D) int {
	inside := make(map[int]bool)

	for _, panel := range panels {
		if panel.Yard == 0 {
			continue
		}

		a, b := panel.A, panel.B
		if geo.DistancePointToSegment(p, a, b) <= yardToleranceM {
			return panel.Yard
		}

		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside[panel.Yard] = !inside[panel.Yard]
		}
	}

	// The yards of one building are disjoint, so at most one is true.
	for _, panel := range panels {
		if inside[panel.Yard] {
			return panel.Yard
		}
	}

	return 0
}

func (g obstacleGroup) hasYard() bool {
	return slices.ContainsFunc(g.segments, func(b BarrierSegment) bool { return b.Yard != 0 })
}
