package geo

import "math"

// nearestEdgeCrossing is nearestEdgeCrossingGo with the edges taken two at a
// time by a NEON kernel, and an odd last edge by rayEdgeT. It answers with the
// same t, to the bit, and the same edge: FuzzNearestEdgeCrossingMatchesReference
// holds it to that.
//
// The kernel keeps one nearest crossing per lane, the even edges in one and
// the odd edges in the other. Merging them takes the smaller t and, on a tie,
// the lower edge, which is the edge nearestEdgeCrossingGo's strict t < bestT
// keeps; the last edge comes after both lanes, so it wins only by being
// strictly nearer.
func nearestEdgeCrossing(x, y, dx, dy []float64, p1 Point2D, dx1, dy1 float64) (float64, int) {
	n := len(x)
	y = y[:n]
	dx = dx[:n]
	dy = dy[:n]

	bestT := math.MaxFloat64
	bestEdge := -1

	if pairs := n &^ 1; pairs > 0 {
		t0, t1, i0, i1 := nearestEdgePairs(&x[0], &y[0], &dx[0], &dy[0], pairs, p1.X, p1.Y, dx1, dy1)

		bestT, bestEdge = t0, i0
		if t1 < t0 || (t1 == t0 && i1 < i0) {
			bestT, bestEdge = t1, i1
		}
	}

	if n&1 == 1 {
		k := n - 1

		t, ok := rayEdgeT(dx1, dy1, dx[k], dy[k], x[k]-p1.X, y[k]-p1.Y)
		if ok && t < bestT {
			bestT = t
			bestEdge = k
		}
	}

	return bestT, bestEdge
}

// nearestEdgePairs runs rayEdgeT over the n edges starting at x, y, dx and dy,
// n even and positive, and answers each lane's nearest crossing: lane 0 over
// the even edges, lane 1 over the odd ones, (math.MaxFloat64, -1) for a lane
// that crosses nothing. It is in screening_arm64.s.
//
//go:noescape
func nearestEdgePairs(x, y, dx, dy *float64, n int, px, py, dx1, dy1 float64) (t0, t1 float64, i0, i1 int)
