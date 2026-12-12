package schall03

import (
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// Courtyards: the holes of a building's footprint.
//
// A hole's walls are panels and reflecting walls of the building's obstacle,
// numbered by yard (BarrierSegment.Yard). Two things treat a building with a
// yard differently from a solid one:
//
//   - Lateral diffraction (Nr. 6.5). The only way between a yard and the
//     outside, or another yard, is over the roof, so a path between them has
//     no lateral variant, round this building or any other. Within one yard
//     there is none round this building.
//   - Reflection. A mirrored path's barrier check drops every panel of the
//     buildings it bounced off and runs from the image source. Both are fair
//     approximations at a house seen from outside, and wrong in its yard:
//     sound that crosses the front wing and bounces off the far yard wall
//     would cross that wing for free. So a yard path — one that bounces off a
//     building with yards, and bounces off a yard wall of it or begins or
//     ends in its yard — is held to its real geometry instead: no bounce may
//     be on a wall's inner side, and the barrier check runs along its legs,
//     track to bounce to receiver, against every panel.
//
// A scene without a yard is computed as it was before yards existed.

// yardToleranceM is how far outside a yard's walls a point still counts as in
// the yard, so that an Immissionsort on a yard wall (Nr. 2.2.10) does; and
// how near a bounce a panel crossing is the bounce itself.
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

// lateralObstacles is the obstacles a lateral path from source to receiver
// may round, of those that obstruct it.
func lateralObstacles(groups []obstacleGroup, source, receiver geo.Point2D) []obstacleGroup {
	if !slices.ContainsFunc(groups, obstacleGroup.hasYard) {
		return groups
	}

	open := make([]obstacleGroup, 0, len(groups))

	for _, group := range groups {
		from, to := yardAt(group.segments, source), yardAt(group.segments, receiver)

		switch {
		case from != to:
			return nil
		case from == 0:
			open = append(open, group)
		}
	}

	return open
}

func (g obstacleGroup) hasYard() bool {
	return slices.ContainsFunc(g.segments, func(b BarrierSegment) bool { return b.Yard != 0 })
}

// yardPanels is the yard walls of every obstacle that has any, by
// ObstacleID, or nil when none does.
func yardPanels(barriers []BarrierSegment) map[string][]BarrierSegment {
	var yards map[string][]BarrierSegment

	for _, b := range barriers {
		if b.Yard == 0 {
			continue
		}

		if yards == nil {
			yards = make(map[string][]BarrierSegment)
		}

		yards[b.ObstacleID] = append(yards[b.ObstacleID], b)
	}

	return yards
}

// isYardPath reports whether rp is a yard path.
func isYardPath(rp ReflectionPath, walls []ReflectingWall, yards map[string][]BarrierSegment, source, receiver geo.Point2D) bool {
	if len(yards) == 0 {
		return false
	}

	return slices.ContainsFunc(rp.Walls, func(i int) bool {
		panels, ok := yards[walls[i].ObstacleID]
		if !ok {
			return false
		}

		return walls[i].Yard != 0 || yardAt(panels, receiver) != 0 || yardAt(panels, source) != 0
	})
}

// yardPathRoute is the route of a yard path: the source, its bounce points
// and the receiver. It reports false for a path that is none: one the
// enumeration accepted though a bounce point is not on its wall, or one with
// a bounce on the inner side of a building's wall.
func yardPathRoute(rp ReflectionPath, walls []ReflectingWall, source, receiver geo.Point2D) ([]geo.Point2D, bool) {
	n := len(rp.Walls)
	route := make([]geo.Point2D, n+2)
	route[0], route[n+1] = source, receiver

	for i := n; i >= 1; i-- {
		w := walls[rp.Walls[i-1]]
		next := route[i+1]

		if w.InteriorSide != geo.LineSideNone && geo.SideOfLine(w.A, w.B, next) == w.InteriorSide {
			return nil, false
		}

		bounce, ok := geo.SegmentCrossingWithin(
			w.A, w.B, rp.Geometries[i-1].ImageSource, next, yardToleranceM,
		)
		if !ok {
			return nil, false
		}

		route[i] = bounce
	}

	return route, true
}

// routeCrossings is FindBarrierCrossings along a route of several legs,
// without the crossings that are its bounces.
func routeCrossings(route []geo.Point2D, barriers []BarrierSegment) ([]BarrierCrossing, float64) {
	var (
		crossings []BarrierCrossing
		travelled float64
	)

	for i := range len(route) - 1 {
		from, to := route[i], route[i+1]

		for _, c := range FindBarrierCrossings(from, to, barriers) {
			if (i > 0 && geo.Distance(from, c.Point) < yardToleranceM) ||
				(i+2 < len(route) && geo.Distance(c.Point, to) < yardToleranceM) {
				continue
			}

			c.DistFromSource += travelled
			crossings = append(crossings, c)
		}

		travelled += geo.Distance(from, to)
	}

	return crossings, travelled
}

// routeBarrierAttenuation is ComputePathBarrierAttenuation along a route of
// several legs. It knows no lateral path.
func routeBarrierAttenuation(
	route []geo.Point2D,
	sourceHeightM, receiverHeightM float64,
	barriers []BarrierSegment,
	agrBandValues BeiblattSpectrum,
) BeiblattSpectrum {
	crossings, total := routeCrossings(route, barriers)

	obstructing := slices.DeleteFunc(crossings, func(c BarrierCrossing) bool {
		return !IsObstructing(c, sourceHeightM, receiverHeightM, total)
	})

	edges := SelectDiffractionEdges(sourceHeightM, receiverHeightM, total, obstructing)
	if len(edges) == 0 {
		return BeiblattSpectrum{}
	}

	return ComputeAbar(ComputeBarrierGeometryFromEdges(edges, sourceHeightM, receiverHeightM, total), agrBandValues)
}
