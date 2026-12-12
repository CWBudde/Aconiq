package road

import "github.com/aconiq/backend/internal/geo"

// The legs of a mirrored path.
//
// RLS-19 Nr. 3.5 lets the source of a propagation calculation be a
// Spiegelschallquelle, and the Anmerkung to Nr. 3.5.5 runs the
// Gummibandmethode over the whole unfolded path. In the unfolded frame each
// leg before the last is mirrored across the walls after it, and so is every
// obstacle that stands across that leg. Finding the crossings on the real legs
// and laying them end to end, at their distance along the path, is the same
// thing without mirroring a single barrier: the Gummibandmethode only reads
// the distance and the height of each crossing.
//
// The walls a path bounces off are barriers like any other here, the other
// walls of the building it bounced off included. A leg begins or ends on the
// wall of its bounce, and that touch is no crossing (nearestLegCrossing).
// A bounce on a wall's inner side is a path through the building, and there is
// none (pathLegs).

// legEndToleranceM is how near a leg's end a wall crossing is the bounce
// itself, or the leg's start on the wall it left.
const legEndToleranceM = 1e-6

// mirroredShielding is D_z of one mirrored path, found along its legs. It
// reports false for a path that does not exist: one with a bounce on the inner
// side of a building's wall.
func (f *reflectorField) mirroredShielding(
	rp *reflectedPath,
	source geo.Point2D, sourceHeightM float64,
	receiver geo.Point2D, receiverHeightM float64,
	barriers []Barrier,
	own *geo.FacadeKey,
	scratch *pathScratch,
) (float64, bool) {
	route, ok := f.pathLegs(rp, source, receiver)
	if !ok {
		return 0, false
	}

	return legShielding(route[:rp.bounces+2], sourceHeightM, receiverHeightM, barriers, own, scratch).InsertionLoss, true
}

// pathLegs is the route of a mirrored path: the source, its bounce points and
// the receiver, as the first bounces+2 of the array. It reports false for a
// path with a bounce on the inner side of a building's wall, which runs
// through the building.
func (f *reflectorField) pathLegs(rp *reflectedPath, source, receiver geo.Point2D) ([4]geo.Point2D, bool) {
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

// legShielding is computeShielding along a route of several legs. The own
// facade is open on the last leg, the one that ends at the receiver; an earlier
// leg through it runs through the house.
func legShielding(
	route []geo.Point2D,
	sourceHeightM, receiverHeightM float64,
	barriers []Barrier,
	own *geo.FacadeKey,
	scratch *pathScratch,
) ShieldingResult {
	var (
		crossings []barrierCrossing
		travelled float64
	)

	if scratch != nil {
		crossings = scratch.barrierCrossings[:0]
	}

	var edges *geo.RayEdges
	if scratch != nil {
		edges = scratch.barrierEdges
	}

	last := len(route) - 2

	for i := range len(route) - 1 {
		from, to := route[i], route[i+1]

		for _, index := range legCandidates(from, to, i == last, barriers, scratch) {
			point, ok := nearestLegCrossing(from, to, barriers, index, edges)
			if ok && i == last && isOwnRing(&barriers[index], own) {
				point, ok = nearestCrossingClearOfEnds(from, to, barriers[index].Geometry, own)
			}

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

	sortCrossings(crossings)

	if scratch != nil {
		scratch.barrierCrossings = crossings
	}

	if len(crossings) == 0 {
		return ShieldingResult{}
	}

	return shieldingByCrossings(crossings, sourceHeightM, receiverHeightM, travelled, scratch)
}

// legCandidates is the barriers a leg can cross, ascending. The last leg ends
// at the receiver, so the receiver's barrier fan answers for it as it does for
// a direct path (barrierCandidates); an earlier leg asks the grid.
func legCandidates(from, to geo.Point2D, last bool, barriers []Barrier, scratch *pathScratch) []int {
	if scratch == nil {
		return appendAllIndices(nil, len(barriers))
	}

	candidates := scratch.barrierCandidates[:0]

	var fan *barrierFan
	if last {
		fan = scratch.fanFor(to, barriers)
	}

	switch {
	case fan != nil:
		candidates = fan.appendCandidates(candidates, from)
	case scratch.barrierCursor.Ready():
		candidates = scratch.barrierCursor.QuerySegment(from, to, queryMarginM, candidates)
	default:
		candidates = appendAllIndices(candidates, len(barriers))
	}

	scratch.barrierCandidates = candidates

	return candidates
}

// nearestLegCrossing is the crossing of a leg with barriers[index] that is
// nearest to the leg's start, as the straight ray's is, but for those at
// either end: a leg begins or ends on the wall it bounces off, and that must
// not hide another wall of the same ring.
//
// The nearest crossing of all comes from the scene's edge layout when there is
// one, the kernel the direct path runs. Where it lies clear of both ends it is
// the answer; where it lies at an end, the ring is walked edge by edge for the
// nearest crossing that does not.
func nearestLegCrossing(from, to geo.Point2D, barriers []Barrier, index int, edges *geo.RayEdges) (geo.Point2D, bool) {
	var (
		point geo.Point2D
		ok    bool
	)

	if edges != nil {
		point, _, ok = edges.NearestCrossing(index, from, to)
	} else {
		point, _, ok = geo.LineStringIntersectsSegment(barriers[index].Geometry, from, to)
	}

	if !ok {
		return geo.Point2D{}, false
	}

	if geo.Distance(from, point) >= legEndToleranceM && geo.Distance(point, to) >= legEndToleranceM {
		return point, true
	}

	return nearestCrossingClearOfEnds(from, to, barriers[index].Geometry, nil)
}

// nearestCrossingClearOfEnds is the nearest crossing of the leg with line that
// lies at neither end of it, and on no edge in the plane of the facade own,
// which may be nil.
func nearestCrossingClearOfEnds(from, to geo.Point2D, line []geo.Point2D, own *geo.FacadeKey) (geo.Point2D, bool) {
	var (
		best  geo.Point2D
		bestT float64
		found bool
	)

	for i := range len(line) - 1 {
		point, t, ok := geo.SegmentIntersection(from, to, line[i], line[i+1])
		if !ok || (found && t >= bestT) ||
			geo.Distance(from, point) < legEndToleranceM || geo.Distance(point, to) < legEndToleranceM ||
			(own != nil && own.Coplanar(line[i], line[i+1])) {
			continue
		}

		best, bestT, found = point, t, true
	}

	return best, found
}
