package road

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// barrierCrossing records where a barrier intersects the source→receiver
// line in plan view.
type barrierCrossing struct {
	point          geo.Point2D
	distFromSource float64 // 2D plan distance from source
	barrier        *Barrier
}

// barrierEndpointToleranceM is the distance from either end of the
// source→receiver line below which a crossing is a graze rather than a
// barrier standing between the two.
const barrierEndpointToleranceM = 1e-6

// barrierPolyline reads the plan-view geometry off one barrier.
func barrierPolyline(b Barrier) []geo.Point2D { return b.Geometry }

// findBarrierCrossings returns all barriers that intersect the line from
// source to receiver in plan view, sorted by distance from source.
//
// It tests every barrier. The propagation walk no longer calls it — that goes
// through the Scene's index — but a caller holding nothing but a barrier slice
// still needs the unnarrowed answer.
func findBarrierCrossings(source, receiver geo.Point2D, barriers []Barrier) []barrierCrossing {
	return barrierCrossingsAmong(source, receiver, barriers, appendAllIndices(nil, len(barriers)), nil)
}

// barrierCrossingsAmong is findBarrierCrossings restricted to a candidate set.
//
// candidates must be ascending and must be a superset of the barriers the ray
// can cross: geo.AppendRayCrossings sorts stably, so the candidate order is
// what decides which of two equidistant barriers comes first, and that choice
// reaches the selected diffraction edge.
func barrierCrossingsAmong(
	source, receiver geo.Point2D,
	barriers []Barrier,
	candidates []int,
	scratch *pathScratch,
) []barrierCrossing {
	var (
		rays      []geo.RayCrossing
		crossings []barrierCrossing
	)

	if scratch != nil {
		rays = scratch.rayCrossings[:0]
		crossings = scratch.barrierCrossings[:0]
	}

	if scratch != nil && scratch.barrierEdges != nil {
		rays = geo.AppendRayEdgeCrossings(
			rays, source, receiver, scratch.barrierEdges, candidates,
			barrierEndpointToleranceM,
		)
	} else {
		rays = geo.AppendRayCrossings(
			rays, source, receiver, barriers, candidates,
			barrierPolyline, barrierEndpointToleranceM,
		)
	}

	for _, crossing := range rays {
		crossings = append(crossings, barrierCrossing{
			point:          crossing.Point,
			distFromSource: crossing.DistFromSource,
			barrier:        &barriers[crossing.ObstacleIndex],
		})
	}

	if scratch != nil {
		scratch.rayCrossings = rays
		scratch.barrierCrossings = crossings
	}

	return crossings
}

// openOwnFacade takes the crossings with the receiver's own facade out of
// crossings, in place. own may be nil, for a receiver without a facade link.
//
// The Immissionsort is in front of its facade, so its facade cannot stand
// between it and a source. A point that is linked to the facade but lies a
// centimetre behind it, as one in a model saved with seven decimals of a
// degree may, would otherwise have the whole house in front of it.
//
// A building is one obstacle per ring, of which a ray's nearest crossing
// counts. So a ring of the own building is crossed anew, without its walls in
// the facade's plane: the back wall, or a wing beside the facade, shields on.
// Schall 03 does the same with BarrierSegment.transparent.
func openOwnFacade(crossings []barrierCrossing, source, receiver geo.Point2D, own *geo.FacadeKey) []barrierCrossing {
	if own == nil {
		return crossings
	}

	kept := crossings[:0]

	for _, c := range crossings {
		if isOwnRing(c.barrier, own) {
			point, ok := nearestCrossingClearOfEnds(source, receiver, c.barrier.Geometry, own)
			if !ok {
				continue
			}

			c.point, c.distFromSource = point, geo.Distance(source, point)
		}

		kept = append(kept, c)
	}

	sortCrossings(kept)

	return kept
}

// isOwnRing reports whether b is a ring of the building a receiver's facade
// link names. The link may be nil.
func isOwnRing(b *Barrier, own *geo.FacadeKey) bool {
	return own != nil && own.BuildingRef != "" && b.buildingRef == own.BuildingRef
}

// sortCrossings orders crossings by their distance from the source. It is
// stable: which of two equidistant barriers comes first reaches the selected
// diffraction edge.
func sortCrossings(crossings []barrierCrossing) {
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
}

// barrierCandidates narrows the barrier set to those whose bounding box the
// source→receiver ray can reach.
//
// Without an index it answers with every barrier, so the two paths differ in
// the length of the list and in nothing else.
func barrierCandidates(
	source, receiver geo.Point2D,
	barriers []Barrier,
	scratch *pathScratch,
) []int {
	var candidates []int
	if scratch != nil {
		candidates = scratch.barrierCandidates[:0]
	}

	switch fan := scratch.fanFor(receiver, barriers); {
	case fan != nil:
		candidates = fan.appendCandidates(candidates, source)
	case scratch != nil && scratch.barrierCursor.Ready():
		candidates = scratch.barrierCursor.QuerySegment(source, receiver, queryMarginM, candidates)
	default:
		candidates = appendAllIndices(candidates, len(barriers))
	}

	if scratch != nil {
		scratch.barrierCandidates = candidates
	}

	return candidates
}

// diffractionEdge describes one significant diffraction edge selected by the
// Gummibandmethode (rubber band method) per RLS-19 §3.5.5.
type diffractionEdge struct {
	distFromSource float64  // 2D plan distance from source [m]
	heightM        float64  // barrier top height [m]
	barrier        *Barrier // source barrier
}

// selectDiffractionEdges implements the Gummibandmethode to select significant
// diffraction edges from barrier crossings.
//
// The method projects barrier tops into the vertical source→receiver
// cross-section and computes the upper convex hull. Hull vertices (excluding
// source and receiver) that lie above the line of sight are the significant
// edges, returned in order from source to receiver.
//
// crossings must be sorted by distFromSource and pre-filtered to only include
// barriers that actually intersect the source→receiver line.
func selectDiffractionEdges(
	sourceHeightM, receiverHeightM, totalDistM float64,
	crossings []barrierCrossing,
) []diffractionEdge {
	return selectDiffractionEdgesIn(&edgeBuffers{}, sourceHeightM, receiverHeightM, totalDistM, crossings)
}

// edgeBuffers is the working memory of selectDiffractionEdgesIn. A mirrored
// path is shielded like any other, and a building-dense model shields
// thousands of them per Teilstück, so the five slices the selection needs are
// kept on the walk's scratch rather than allocated per path.
type edgeBuffers struct {
	obstructing []barrierCrossing
	screening   []geo.ScreeningPoint
	hull        geo.HullBuffer
	selected    []int
	edges       []diffractionEdge
}

// selectDiffractionEdgesIn is selectDiffractionEdges working in buf. The edges
// it returns live in buf and are only valid until its next call.
func selectDiffractionEdgesIn(
	buf *edgeBuffers,
	sourceHeightM, receiverHeightM, totalDistM float64,
	crossings []barrierCrossing,
) []diffractionEdge {
	if len(crossings) == 0 {
		return nil
	}

	// Filter to obstructing crossings (barrier top above line of sight).
	obstructing := buf.obstructing[:0]

	for _, c := range crossings {
		if geo.ObstructsLineOfSight(c.distFromSource, c.barrier.HeightM, sourceHeightM, receiverHeightM, totalDistM) {
			obstructing = append(obstructing, c)
		}
	}

	buf.obstructing = obstructing

	if len(obstructing) == 0 {
		return nil
	}

	candidates := buf.screening[:0]
	for _, c := range obstructing {
		candidates = append(candidates, geo.ScreeningPoint{
			DistFromSource: c.distFromSource,
			TopHeightM:     c.barrier.HeightM,
		})
	}

	buf.screening = candidates

	selected := geo.AppendDiffractionEdges(buf.selected[:0], &buf.hull, sourceHeightM, receiverHeightM, totalDistM, candidates)

	buf.selected = selected

	if len(selected) == 0 {
		return nil
	}

	edges := buf.edges[:0]

	for _, index := range selected {
		c := obstructing[index]
		edges = append(edges, diffractionEdge{
			distFromSource: c.distFromSource,
			heightM:        c.barrier.HeightM,
			barrier:        c.barrier,
		})
	}

	buf.edges = edges

	return edges
}

// Barrier represents a noise barrier or shielding obstacle (wall, berm, building edge).
// In plan view it is a polyline; the height is uniform along its length.
type Barrier struct {
	ID       string        `json:"id"`
	Geometry []geo.Point2D `json:"geometry"` // polyline in plan view
	HeightM  float64       `json:"height_m"` // top-of-barrier height above ground

	// buildingRef is the model feature of the building this is a ring of, or
	// empty for any other barrier, one that shares a building's ID included.
	// A receiver's facade link is compared with it (isOwnRing).
	buildingRef string
}

// Validate checks a barrier definition.
func (b Barrier) Validate() error {
	if b.ID == "" {
		return errors.New("barrier id is required")
	}

	if len(b.Geometry) < 2 {
		return fmt.Errorf("barrier %q geometry must contain at least 2 points", b.ID)
	}

	for i, pt := range b.Geometry {
		if !pt.IsFinite() {
			return fmt.Errorf("barrier %q geometry point[%d] is not finite", b.ID, i)
		}
	}

	if !isFinite(b.HeightM) || b.HeightM <= 0 {
		return fmt.Errorf("barrier %q height_m must be finite and > 0", b.ID)
	}

	return nil
}

// ShieldingResult holds the result of a shielding calculation for one
// source-receiver path.
type ShieldingResult struct {
	Shielded       bool    // true if a barrier blocks the direct path
	InsertionLoss  float64 // A_bar: barrier insertion loss [dB], >= 0
	PathDifference float64 // delta: path length difference [m]
	BarrierID      string  // ID of the effective barrier (empty if not shielded)
}

// ComputeShielding determines barrier shielding for the path between source
// and receiver per RLS-19 §3.5.5, supporting both single-edge and multi-edge
// diffraction.
//
// The method finds all barrier crossings along the source→receiver line,
// selects significant diffraction edges via the Gummibandmethode (upper convex
// hull in the vertical cross-section, per Probst 2010), and computes the
// insertion loss using Eqs. 15-17 with the C term for multi-edge paths.
//
// For a single barrier, this reduces to the standard z = A + B - s formula
// (C=0), producing identical results to the previous single-edge implementation.
//
// Parameters:
//   - source: source point (2D plan position)
//   - sourceHeightM: source height above ground [m]
//   - receiver: receiver point (2D plan position)
//   - receiverHeightM: receiver height above ground [m]
//   - barriers: list of barriers to check
func ComputeShielding(
	source geo.Point2D, sourceHeightM float64,
	receiver geo.Point2D, receiverHeightM float64,
	barriers []Barrier,
) ShieldingResult {
	return computeShielding(source, sourceHeightM, receiver, receiverHeightM, barriers, nil, nil)
}

// computeShielding is ComputeShielding for a receiver linked to the facade own,
// which does not shield it (openOwnFacade), with the scratch the propagation
// walk carries the spatial index in. Both are optional, and the scratch does
// not change the answer. A mirrored path is shielded along its legs instead
// (legShielding).
func computeShielding(
	source geo.Point2D, sourceHeightM float64,
	receiver geo.Point2D, receiverHeightM float64,
	barriers []Barrier,
	own *geo.FacadeKey,
	scratch *pathScratch,
) ShieldingResult {
	if len(barriers) == 0 {
		return ShieldingResult{}
	}

	directDist := dist2D(source, receiver)
	if directDist < 1e-6 {
		return ShieldingResult{}
	}

	candidates := barrierCandidates(source, receiver, barriers, scratch)
	if len(candidates) == 0 {
		return ShieldingResult{}
	}

	// Step 1: find all barrier crossings sorted by distance from source.
	crossings := barrierCrossingsAmong(source, receiver, barriers, candidates, scratch)

	crossings = openOwnFacade(crossings, source, receiver, own)
	if len(crossings) == 0 {
		return ShieldingResult{}
	}

	return shieldingByCrossings(crossings, sourceHeightM, receiverHeightM, directDist, scratch)
}

// shieldingByCrossings is the shielding of a path by the barriers it crosses,
// sorted by distance from the source along its length directDist.
func shieldingByCrossings(
	crossings []barrierCrossing,
	sourceHeightM, receiverHeightM, directDist float64,
	scratch *pathScratch,
) ShieldingResult {
	// Step 2-3: select significant diffraction edges via Gummibandmethode.
	var edges []diffractionEdge
	if scratch != nil {
		edges = selectDiffractionEdgesIn(&scratch.edges, sourceHeightM, receiverHeightM, directDist, crossings)
	} else {
		edges = selectDiffractionEdges(sourceHeightM, receiverHeightM, directDist, crossings)
	}

	if len(edges) == 0 {
		return ShieldingResult{}
	}

	// Step 4-6: compute z and D_z via Eqs. 15-17 (with C term for multi-edge).
	z, loss := computeMultiEdgeLoss(edges, sourceHeightM, receiverHeightM, directDist)
	if z <= 0 || loss <= 0 {
		return ShieldingResult{}
	}

	// Report the first barrier as the effective one (it defines leg A).
	return ShieldingResult{
		Shielded:       true,
		InsertionLoss:  loss,
		PathDifference: z,
		BarrierID:      edges[0].barrier.ID,
	}
}

// diffractionGeometry holds the 3D path lengths for single-edge diffraction.
// All distances are in metres.
type diffractionGeometry struct {
	Z float64 // path difference: A + B − s  (> 0 means barrier is above line-of-sight)
	A float64 // source → edge top (3D distance)
	B float64 // edge top → receiver (3D distance)
	S float64 // source → receiver direct (3D distance)
}

// computeDiffraction returns the single-edge diffraction geometry for the
// vertical cross-section through source, barrier, and receiver.
//
// Parameters are the plan-view horizontal distances and heights:
//
//	dSB  – plan distance source → barrier crossing
//	hS   – source height (absolute Z or relative, but consistent with hR, hEdge)
//	dBR  – plan distance barrier crossing → receiver
//	hR   – receiver height
//	hEdge – barrier/edge height
//
// Z > 0 indicates the edge is above the source-receiver line-of-sight (shielding).
// Z ≤ 0 means no shielding.
func computeDiffraction(dSB, hS, dBR, hR, hEdge float64) diffractionGeometry {
	dTotal := dSB + dBR
	A := math.Sqrt(dSB*dSB + (hEdge-hS)*(hEdge-hS))
	B := math.Sqrt(dBR*dBR + (hEdge-hR)*(hEdge-hR))
	S := math.Sqrt(dTotal*dTotal + (hR-hS)*(hR-hS))
	Z := A + B - S

	// Negate if edge is below line-of-sight (no shielding).
	hLOS := hS + (hR-hS)*dSB/dTotal
	if hEdge < hLOS {
		Z = -Z
	}

	return diffractionGeometry{Z: Z, A: A, B: B, S: S}
}

// computeMultiEdgeLoss computes the barrier insertion loss D_z for one or more
// diffraction edges per RLS-19 §3.5.5 Eqs. 15-17.
//
// For a single edge (len(edges)==1), this produces identical results to the
// existing computeDiffraction + rls19BarrierLoss path (C=0).
//
// For multiple edges, the C term (inter-edge path length) is included in z,
// and K_w is modified per the standard: C is added to whichever of A or B
// is larger.
//
// Parameters:
//   - edges: significant diffraction edges, sorted by distFromSource
//   - sourceHeightM: source height above ground [m]
//   - receiverHeightM: receiver height above ground [m]
//   - totalDistM: 2D plan distance source → receiver [m]
//
// Returns (z, D_z). z <= 0 means no shielding; D_z is 0 in that case.
func computeMultiEdgeLoss(
	edges []diffractionEdge,
	sourceHeightM, receiverHeightM, totalDistM float64,
) (float64, float64) {
	if len(edges) == 0 {
		return 0, 0
	}

	first := edges[0]
	last := edges[len(edges)-1]

	// A: 3D distance source → first edge.
	dSB := first.distFromSource
	dhA := first.heightM - sourceHeightM
	A := math.Sqrt(dSB*dSB + dhA*dhA)

	// B: 3D distance last edge → receiver.
	dBR := totalDistM - last.distFromSource
	dhB := receiverHeightM - last.heightM
	B := math.Sqrt(dBR*dBR + dhB*dhB)

	// C: sum of 3D distances between consecutive edges.
	C := 0.0

	for i := 1; i < len(edges); i++ {
		dH := edges[i].distFromSource - edges[i-1].distFromSource
		dV := edges[i].heightM - edges[i-1].heightM
		C += math.Sqrt(dH*dH + dV*dV)
	}

	// s: 3D direct distance source → receiver.
	dh := receiverHeightM - sourceHeightM
	s := math.Sqrt(totalDistM*totalDistM + dh*dh)

	// Eq. 16: z = A + B + C - s.
	z := A + B + C - s
	if z <= 0 {
		return z, 0
	}

	// Eq. 17: K_w with multi-diffraction modification.
	// C is added to the larger of A or B.
	Akw, Bkw := A, B
	if A >= B {
		Akw = A + C
	} else {
		Bkw = B + C
	}

	kw := math.Exp(-math.Sqrt(Akw*Bkw*s/(2*z)) / 2000.0)

	// Eq. 15: D_z = 10·lg(3 + 80·z·K_w).
	dz := 10 * math.Log10(3+80*z*kw)

	return z, dz
}

// rls19BarrierLoss computes the barrier insertion loss D_z per RLS-19 Eqs. 15/17.
//
//	D_z  = 10·lg(3 + 80·z·K_w)                           (Eq. 15)
//	K_w  = exp(−1/2000 · sqrt(A·B·s / (2·z)))             (Eq. 17)
//
// K_w is a frequency-distance weighting factor that accounts for the broadband
// nature of A-weighted road traffic noise. Returns 0 when z ≤ 0.
func rls19BarrierLoss(d diffractionGeometry) float64 {
	if d.Z <= 0 {
		return 0
	}

	// Eq. 17: K_w frequency-distance weighting.
	kw := math.Exp(-math.Sqrt(d.A*d.B*d.S/(2*d.Z)) / 2000.0)

	// Eq. 15: barrier insertion loss.
	return 10 * math.Log10(3+80*d.Z*kw)
}
