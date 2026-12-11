package road

import (
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// Courtyards: the holes of a Building.
//
// A hole is one more ring of walls under the building's ID, a barrier and a
// reflector as the footprint is. That is all the direct path needs. A mirrored
// path needs more, because its shielding drops every wall of the building it
// bounced off and runs from the image source (reflectedPathShielding). Both
// are fair approximations at a house seen from outside, and wrong in its
// courtyard: sound that crosses the front wing and bounces off the far yard
// wall would cross that wing for free.
//
// So a yard path — one that bounces off a building with holes, and bounces off
// a yard wall of it or begins or ends in its yard — is held to its real
// geometry instead. No bounce may be on a wall's inner side, and its shielding
// is found along its legs, source to bounce to receiver, against every wall.
// Every other path, and so every scene without a hole, is computed as before.

// yardToleranceM is how far outside a yard's walls a point still counts as in
// the yard, so that one on a wall does whichever way its coordinates rounded;
// and how near a bounce a wall crossing is the bounce itself.
const yardToleranceM = 1e-6

// yardRings are the courtyards of one building.
type yardRings struct {
	rings [][]geo.Point2D
}

// contains reports whether p is in, or on a wall of, one of the yards.
func (y *yardRings) contains(p geo.Point2D) bool {
	return slices.ContainsFunc(y.rings, func(ring []geo.Point2D) bool {
		return geo.PointInOrNearRing(p, ring, yardToleranceM)
	})
}

// asBarriers is the building's rings as barriers, the footprint first.
func (b Building) asBarriers() []Barrier {
	out := make([]Barrier, 0, 1+len(b.Holes))
	out = append(out, b.asBarrier())

	for _, hole := range b.Holes {
		out = append(out, Barrier{ID: b.ID, Geometry: closedPolygon(hole), HeightM: b.HeightM})
	}

	return out
}

// asReflectors is the building's rings as reflectors, the footprint first.
func (b Building) asReflectors() []Reflector {
	footprint := b.asReflector()
	if len(b.Holes) == 0 {
		return []Reflector{footprint}
	}

	yards := &yardRings{rings: make([][]geo.Point2D, 0, len(b.Holes))}
	for _, hole := range b.Holes {
		yards.rings = append(yards.rings, closedPolygon(hole))
	}

	footprint.yards = yards
	out := []Reflector{footprint}

	for i, hole := range b.Holes {
		ring := footprint
		ring.Geometry = yards.rings[i]
		ring.yardWall = true
		// The building is outside the hole.
		ring.interior = -geo.RingInteriorSide(hole)
		out = append(out, ring)
	}

	return out
}

// isYardPath reports whether rp is a yard path.
func (f *reflectorField) isYardPath(rp *reflectedPath, source, receiver geo.Point2D) bool {
	if !f.hasYards {
		return false
	}

	for _, index := range rp.walls[:rp.bounces] {
		w := &f.walls[index]
		if w.yards == nil {
			continue
		}

		if w.yardWall || w.yards.contains(receiver) || w.yards.contains(source) {
			return true
		}
	}

	return false
}

// yardPathLegs is the route of a yard path: the source, its bounce points and
// the receiver, as the first bounces+2 of the array. It reports false for a
// path with a bounce on the inner side of a building's wall, which runs
// through the building.
func (f *reflectorField) yardPathLegs(rp *reflectedPath, source, receiver geo.Point2D) ([4]geo.Point2D, bool) {
	var route [4]geo.Point2D

	// The images as the search built them, so the bounces it accepted are
	// accepted again.
	images := [3]geo.Point2D{source}

	for i, index := range rp.walls[:rp.bounces] {
		w := &f.walls[index]
		images[i+1] = mirrorPoint(images[i], w.a, w.b)
	}

	route[0], route[rp.bounces+1] = source, receiver

	for i := rp.bounces; i >= 1; i-- {
		w := &f.walls[rp.walls[i-1]]
		next := route[i+1]

		// The search's own argument order: it ran the last leg from the
		// image and the one before it from the bounce.
		bounce, ok := w.crossing(images[i], next)
		if i < rp.bounces {
			bounce, ok = w.crossing(next, images[i])
		}

		if !ok {
			return route, false
		}

		if w.interior != geo.LineSideNone && geo.SideOfLine(w.a, w.b, next) == w.interior {
			return route, false
		}

		route[i] = bounce
	}

	return route, true
}

// routeShielding is computeShielding along a route of several legs.
func routeShielding(
	route []geo.Point2D,
	sourceHeightM, receiverHeightM float64,
	barriers []Barrier,
	scratch *pathScratch,
) ShieldingResult {
	var (
		crossings []barrierCrossing
		travelled float64
	)

	if scratch != nil {
		crossings = scratch.barrierCrossings[:0]
	}

	for i := range len(route) - 1 {
		from, to := route[i], route[i+1]

		for _, index := range legCandidates(from, to, barriers, scratch) {
			point, ok := nearestLegCrossing(from, to, barriers[index].Geometry)
			if !ok {
				continue
			}

			crossings = append(crossings, barrierCrossing{
				point:          point,
				distFromSource: travelled + geo.Distance(from, point),
				barrier:        &barriers[index],
			})
		}

		travelled += geo.Distance(from, to)
	}

	slices.SortStableFunc(crossings, func(a, b barrierCrossing) int {
		switch {
		case a.distFromSource < b.distFromSource:
			return -1
		case a.distFromSource > b.distFromSource:
			return 1
		default:
			return 0
		}
	})

	if scratch != nil {
		scratch.barrierCrossings = crossings
	}

	return shieldingByCrossings(crossings, sourceHeightM, receiverHeightM, travelled, scratch)
}

// legCandidates is the barriers a leg can cross. barrierCandidates cannot
// answer: its fan serves rays that end at the receiver.
func legCandidates(from, to geo.Point2D, barriers []Barrier, scratch *pathScratch) []int {
	if scratch == nil {
		return appendAllIndices(nil, len(barriers))
	}

	candidates := scratch.barrierCandidates[:0]
	if scratch.barrierCursor.Ready() {
		candidates = scratch.barrierCursor.QuerySegment(from, to, queryMarginM, candidates)
	} else {
		candidates = appendAllIndices(candidates, len(barriers))
	}

	scratch.barrierCandidates = candidates

	return candidates
}

// nearestLegCrossing is the crossing of a leg with a barrier that is nearest
// to the leg's start, as the straight ray's is, but for those at either end: a
// leg begins or ends on the wall it bounces off, and that must not hide
// another wall of the same ring.
func nearestLegCrossing(from, to geo.Point2D, line []geo.Point2D) (geo.Point2D, bool) {
	var (
		best  geo.Point2D
		bestT float64
		found bool
	)

	for i := range len(line) - 1 {
		point, t, ok := geo.SegmentIntersection(from, to, line[i], line[i+1])
		if !ok || (found && t >= bestT) ||
			geo.Distance(from, point) < yardToleranceM || geo.Distance(point, to) < yardToleranceM {
			continue
		}

		best, bestT, found = point, t, true
	}

	return best, found
}
