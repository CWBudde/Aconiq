package schall03

import (
	"errors"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/geo"
)

// BarrierSegment describes one noise barrier as a 2D line segment with
// height, thickness, and absorption properties.  This is the scene-level
// input type; the existing BarrierGeometry struct holds the pre-computed
// per-path diffraction geometry derived from BarrierSegment during
// propagation.
type BarrierSegment struct {
	// A is the first endpoint of the barrier in plan view.
	A geo.Point2D `json:"a"`
	// B is the second endpoint of the barrier in plan view.
	B geo.Point2D `json:"b"`
	// TopHeightM is the barrier top height above ground [m], as built. The
	// scene's entry points compute a low noise wall at a lower one (Nr. 6.5,
	// NormativeScene.withLowNoiseWalls).
	TopHeightM float64 `json:"top_height_m"`
	// BaseHeightM is the height h_abs of the absorbing base (Sockel) above
	// rail level [m].  Used for D_refl (Gl. 20), and only read when
	// Reflective is true.  0 means the reflective wall has no absorbing base.
	BaseHeightM float64 `json:"base_height_m"`
	// Reflective marks the barrier face towards the track as acoustically
	// reflective.  Gl. 20 defines D_refl only for "reflektierende
	// Schallschutzwände ... mit absorbierendem Sockel"; absorbing walls keep
	// their full insertion loss.  Defaults to false (absorbing), so an
	// unannotated barrier is not penalised.
	Reflective bool `json:"reflective,omitempty"`
	// ThicknessM is the barrier thickness (distance between two diffraction
	// edges) [m].  0 for a thin single-edge barrier; >0 for a wide barrier
	// with double diffraction (Gl. 22, C₃ factor).
	ThicknessM float64 `json:"thickness_m,omitempty"`
	// IsParallel indicates whether the barrier's two diffraction edges are
	// parallel (for Gl. 25 path difference).  Only relevant when
	// ThicknessM > 0.
	IsParallel bool `json:"is_parallel,omitempty"`
	// ObstacleID names the physical obstacle this panel belongs to.  Panels
	// that share an ObstacleID are one building footprint or one barrier
	// polyline. The ways round it (Nr. 6.5, side_ways.go) pass all of it, never
	// a vertex between two of its panels, which would lead straight through the
	// obstacle, and its width for Gl. 17 is that of all its panels together.
	//
	// An empty ObstacleID means "this panel is an obstacle of its own": both of
	// its endpoints are free ends.
	ObstacleID string `json:"obstacle_id,omitempty"`
	// BuildingRef is the building feature this panel is part of, as a receiver's
	// facade link names it (geo.FacadeKey.BuildingRef), and empty on anything
	// that is not a building. ObstacleID cannot serve: it is one part of one
	// feature, and internal.
	//
	// It is also what tells a building from a wall for Nr. 6.5: a panel with no
	// BuildingRef is a wall, and lowered if it is a low noise wall near the
	// track (NormativeScene.withLowNoiseWalls). The CLI sets it on every panel
	// of a building feature; a caller building a scene by hand must set it on
	// a building's panels too.
	BuildingRef string `json:"building_ref,omitempty"`

	// Yard numbers the courtyard the panel is a wall of, among the holes of one
	// obstacle and from 1, and is 0 on everything else. See yard.go.
	Yard int `json:"yard,omitempty"`

	// transparent marks a panel of the receiver's own facade: part of its
	// obstacle, but a ray that crosses it is not obstructed. Set per receiver
	// by NormativeScene.forReceiver.
	transparent bool

	// touchesReceiver marks a panel that passes through a linked receiver's
	// point, as a flank does at a corner: a ray's touch at that point is no
	// crossing. Set per receiver by NormativeScene.forReceiver.
	touchesReceiver bool

	// asBuiltTopM is TopHeightM as the caller gave it, on a low noise wall
	// whose TopHeightM the scene's entry points have lowered, and 0 on every
	// other panel. See NormativeScene.withLowNoiseWalls.
	asBuiltTopM float64
}

// receiverTouchToleranceM is how close to a linked receiver a panel's touch
// counts as at the receiver: a rounding error, not a position.
const receiverTouchToleranceM = 1e-6

// Validate checks the barrier segment for geometric and physical validity.
//
// It checks the panel as built: a low noise wall's top as the caller gave it,
// not the one Nr. 6.5 computes it at, which may lie under its base.
func (b BarrierSegment) Validate() error {
	if !b.A.IsFinite() || !b.B.IsFinite() {
		return errors.New("BarrierSegment: endpoints must be finite")
	}

	if geo.Distance(b.A, b.B) < 1e-9 {
		return errors.New("BarrierSegment: barrier has zero length")
	}

	top := b.TopHeightM
	if b.asBuiltTopM != 0 {
		top = b.asBuiltTopM
	}

	if math.IsNaN(top) || math.IsInf(top, 0) || top <= 0 {
		return errors.New("BarrierSegment: TopHeightM must be finite and > 0")
	}

	if math.IsNaN(b.BaseHeightM) || math.IsInf(b.BaseHeightM, 0) || b.BaseHeightM < 0 {
		return errors.New("BarrierSegment: BaseHeightM must be finite and >= 0")
	}

	if b.BaseHeightM >= top {
		return errors.New("BarrierSegment: BaseHeightM must be less than TopHeightM")
	}

	if math.IsNaN(b.ThicknessM) || math.IsInf(b.ThicknessM, 0) || b.ThicknessM < 0 {
		return errors.New("BarrierSegment: ThicknessM must be finite and >= 0")
	}

	return nil
}

// Length returns the barrier segment length in metres.
func (b BarrierSegment) Length() float64 {
	return geo.Distance(b.A, b.B)
}

// BarrierCrossing records where a source→receiver ray crosses a barrier
// segment in plan view.
type BarrierCrossing struct {
	// Point is the intersection point in plan view.
	Point geo.Point2D
	// BarrierIdx is the index into the barriers slice.
	BarrierIdx int
	// DistFromSource is the 2D distance from the source to the crossing point.
	DistFromSource float64
	// Barrier is a reference to the crossed barrier.
	Barrier BarrierSegment
}

// coincidentCrossingToleranceM is the distance below which two crossings of
// the same obstacle are taken to be the same point.  geo.SegmentIntersection
// tests t,u ∈ [0,1] closed, so a ray that grazes a footprint corner intersects
// both adjoining edges at that corner and returns the vertex twice.
const coincidentCrossingToleranceM = 1e-9

// FindBarrierCrossings returns all barrier segments that the line from source
// to receiver crosses in plan view, sorted by distance from source (nearest
// first).
//
// Two crossings of the *same* obstacle at the same point are one crossing: a
// ray through a footprint corner would otherwise produce two hull points at
// identical distance and height, which multiEdgeGeometry reads as double
// diffraction with e = 0 and which silently raises the D_z cap from
// DzCapSingle to DzCapDouble.  Panels with an empty ObstacleID are obstacles
// of their own and are never merged.
//
// A panel of the receiver's own facade is not crossed at all. It is left out
// here, before the merge, so that at a corner it shares with the next wall the
// crossing that is kept is the next wall's. Nor is a panel that passes through
// a linked receiver crossed where the ray ends on it.
func FindBarrierCrossings(source, receiver geo.Point2D, barriers []BarrierSegment) []BarrierCrossing {
	leg := directLeg(source, receiver)

	return leg.appendCrossings(nil, barriers)
}

// appendCrossings appends the panels that stand across the leg to crossings,
// which must be empty, sorted by their distance along the path. The panels of
// the receiver's own facade are open to the leg that ends at the receiver and
// to no other: an earlier one runs through the house. A panel through the
// receiver itself is met at the end of the ray, where only that leg runs; and
// where it goes on behind the receiver, it is met nowhere else (goesOnBehind).
func (l *pathLeg) appendCrossings(crossings []BarrierCrossing, barriers []BarrierSegment) []BarrierCrossing {
	for i := range barriers {
		b := &barriers[i]
		if b.transparent && l.endsPath() {
			continue
		}

		pt, _, ok := geo.SegmentIntersection(l.source, l.receiver, b.A, b.B)
		if !ok || b.touchesReceiver && (geo.Distance(pt, l.receiver) <= receiverTouchToleranceM || l.endsPath() && l.goesOnBehind(b)) {
			continue
		}

		distM := geo.Distance(l.source, pt)
		if distM <= l.fromM+bounceTouchM || distM >= l.toM-bounceTouchM {
			continue
		}

		crossings = append(crossings, BarrierCrossing{
			Point:          pt,
			BarrierIdx:     i,
			DistFromSource: distM,
			Barrier:        *b,
		})
	}

	// Sort by distance from source. The sort is stable, so panels crossed at
	// the same point stay in barriers order and dedupeCoincidentCrossings
	// below sees them adjacent, which is what it requires.
	slices.SortStableFunc(crossings, func(a, b BarrierCrossing) int {
		switch {
		case a.DistFromSource < b.DistFromSource:
			return -1
		case a.DistFromSource > b.DistFromSource:
			return 1
		default:
			return 0
		}
	})

	return dedupeCoincidentCrossings(crossings)
}

// goesOnBehind reports whether panel b, which passes through the receiver
// (touchesReceiver), lies wholly at or beyond it as the leg runs: both its ends
// no more than receiverTouchToleranceM short of the receiver along the leg. The
// leg must end at the receiver: an earlier one runs to the receiver's image,
// which the panel does not pass through.
//
// Such a panel meets the leg only at its end. Every point of the leg is short
// of the receiver along it by as far as it is from it, and every point of the
// panel is at most receiverTouchToleranceM short of it, so a point of both lies
// within that of the receiver: the touch, which is no crossing. A panel that
// reaches back towards the source is not one of these, and is crossed where the
// leg meets it.
//
// Solved in floating point, the touch can still come out further off, where the
// leg runs along the panel: at a party-wall corner, from a source straight in
// front, along the party wall into the receiver, the two lines are all but
// parallel and the solve lands up to 1.5e-5 m short of the receiver. That
// crossing is a rounding error, and by it the party wall behind the receiver
// shielded it from the loudest sources (PLAN.md Priority 2). No tolerance is
// widened for it: a panel that reaches back towards the source is crossed
// wherever the solve puts the crossing, as before.
func (l *pathLeg) goesOnBehind(b *BarrierSegment) bool {
	lengthM := geo.Distance(l.source, l.receiver)
	if !(lengthM > 0) {
		return false
	}

	dx, dy := (l.receiver.X-l.source.X)/lengthM, (l.receiver.Y-l.source.Y)/lengthM
	beyond := func(p geo.Point2D) bool {
		// Each product is rounded on its own, so that every architecture
		// answers alike.
		return float64((p.X-l.receiver.X)*dx)+float64((p.Y-l.receiver.Y)*dy) >= -receiverTouchToleranceM
	}

	return beyond(b.A) && beyond(b.B)
}

// dedupeCoincidentCrossings drops a crossing that repeats an already-kept
// crossing of the same named obstacle at the same plan-view point.  crossings
// must be sorted by DistFromSource, so coincident points are adjacent.
//
// Of the two, the one with the higher top is kept, and the earlier one where
// the tops are equal. The panels of one obstacle used to be of one height;
// since Nr. 6.5 lowers a low noise wall piece by piece, two panels can meet at a
// vertex with different tops, and the vertex is as high as the higher one, as a
// corner where two houses meet is (pullString).
func dedupeCoincidentCrossings(crossings []BarrierCrossing) []BarrierCrossing {
	if len(crossings) < 2 {
		return crossings
	}

	kept := crossings[:1]

	for _, c := range crossings[1:] {
		previous := &kept[len(kept)-1]

		duplicate := c.Barrier.ObstacleID != "" &&
			c.Barrier.ObstacleID == previous.Barrier.ObstacleID &&
			geo.Distance(c.Point, previous.Point) <= coincidentCrossingToleranceM

		if duplicate {
			if c.Barrier.TopHeightM > previous.Barrier.TopHeightM {
				*previous = c
			}

			continue
		}

		kept = append(kept, c)
	}

	return kept
}

// DiffractionEdge describes one significant diffraction edge selected by the
// rubber band method (Gummibandmethode).
type DiffractionEdge struct {
	// Point is the plan-view position of the edge.
	Point geo.Point2D
	// HeightM is the barrier top height at this edge [m].
	HeightM float64
	// DistFromSource is the 2D distance from the source [m].
	DistFromSource float64
	// BarrierIdx is the index into the original barriers slice.
	BarrierIdx int
	// Barrier is a reference to the barrier segment.
	Barrier BarrierSegment
}

// SelectDiffractionEdges implements the Gummibandmethode (rubber band method)
// to select the significant diffraction edges from a set of obstructing barrier
// crossings.
//
// The method projects barrier tops onto the vertical source→receiver
// cross-section plane and computes the upper convex hull.  Hull vertices
// (excluding source and receiver) are the significant edges, returned in order
// from source to receiver.
//
// crossings must be sorted by DistFromSource (as returned by
// FindBarrierCrossings) and pre-filtered to only include obstructing crossings.
func SelectDiffractionEdges(
	sourceHeightM, receiverHeightM, totalDistM float64,
	crossings []BarrierCrossing,
) []DiffractionEdge {
	if len(crossings) == 0 {
		return nil
	}

	candidates := make([]geo.ScreeningPoint, 0, len(crossings))
	for _, c := range crossings {
		candidates = append(candidates, geo.ScreeningPoint{
			DistFromSource: c.DistFromSource,
			TopHeightM:     c.Barrier.TopHeightM,
		})
	}

	var edges []DiffractionEdge

	for _, index := range geo.SelectDiffractionEdges(sourceHeightM, receiverHeightM, totalDistM, candidates) {
		c := crossings[index]
		edges = append(edges, DiffractionEdge{
			Point:          c.Point,
			HeightM:        c.Barrier.TopHeightM,
			DistFromSource: c.DistFromSource,
			BarrierIdx:     c.BarrierIdx,
			Barrier:        c.Barrier,
		})
	}

	return edges
}

// ComputeBarrierGeometryFromEdges builds a BarrierGeometry from the diffraction
// edges selected by the rubber band method.
//
// For 1 edge: single diffraction (IsDouble=false, E=0).
// For >= 2 edges: multiple diffraction (IsDouble=true).  d_s runs from the
// source to the first edge and d_r from the last edge to the receiver; e is the
// travel path length between the first and the last Schirmkante, i.e. the sum
// e = e₁ + e₂ + e₃ … over every consecutive pair of selected edges (Bild 6/7,
// Gl. 25/26: "e  Laufweglänge zwischen erster und letzter Schirmkante").
// Taking the straight chord from the first to the last edge instead would
// under-estimate e and therefore z.
//
// sourceHeightM and receiverHeightM are heights above ground [m].
// totalHorizDistM is the horizontal source→receiver distance [m].
func ComputeBarrierGeometryFromEdges(
	edges []DiffractionEdge,
	sourceHeightM, receiverHeightM, totalHorizDistM float64,
) BarrierGeometry {
	if len(edges) == 0 {
		return BarrierGeometry{}
	}

	// Direct 3D distance source→receiver.
	dh := receiverHeightM - sourceHeightM
	d := math.Sqrt(totalHorizDistM*totalHorizDistM + dh*dh)

	if len(edges) == 1 {
		return singleEdgeGeometry(edges[0], sourceHeightM, receiverHeightM, totalHorizDistM, d)
	}

	return multiEdgeGeometry(edges, sourceHeightM, receiverHeightM, totalHorizDistM, d)
}

// diffractedEdgeRunLength returns e, the travel path length along the
// diffracted ray between the first and the last selected Schirmkante
// (Bild 6: e = e₁ + e₂ + e₃ …).
func diffractedEdgeRunLength(edges []DiffractionEdge) float64 {
	var e float64

	for i := 1; i < len(edges); i++ {
		horiz := edges[i].DistFromSource - edges[i-1].DistFromSource
		vert := edges[i].HeightM - edges[i-1].HeightM
		e += math.Sqrt(horiz*horiz + vert*vert)
	}

	return e
}

// singleEdgeGeometry computes BarrierGeometry for a single diffraction edge.
func singleEdgeGeometry(
	edge DiffractionEdge,
	sourceH, receiverH, totalHorizDist, directDist float64,
) BarrierGeometry {
	// 3D distance source→edge top.
	dhS := edge.HeightM - sourceH
	ds := math.Sqrt(edge.DistFromSource*edge.DistFromSource + dhS*dhS)

	// 3D distance edge top→receiver.
	horizDR := totalHorizDist - edge.DistFromSource
	dhR := receiverH - edge.HeightM
	dr := math.Sqrt(horizDR*horizDR + dhR*dhR)

	// Path difference z per Gl. 26 (non-parallel, no lateral offset for top diffraction).
	z := ds + dr - directDist

	return BarrierGeometry{
		Ds:             ds,
		Dr:             dr,
		D:              directDist,
		Z:              z,
		E:              0,
		Habs:           edge.Barrier.BaseHeightM,
		ReflectiveWall: edge.Barrier.Reflective,
		IsDouble:       false,
		TopDiffraction: true,
	}
}

// multiEdgeGeometry computes BarrierGeometry for multiple diffraction over two
// or more selected edges.
func multiEdgeGeometry(
	edges []DiffractionEdge,
	sourceH, receiverH, totalHorizDist, directDist float64,
) BarrierGeometry {
	first := edges[0]
	last := edges[len(edges)-1]

	// 3D distance source→first edge top.
	dhS := first.HeightM - sourceH
	ds := math.Sqrt(first.DistFromSource*first.DistFromSource + dhS*dhS)

	// 3D distance last edge top→receiver.
	horizDR := totalHorizDist - last.DistFromSource
	dhR := receiverH - last.HeightM
	dr := math.Sqrt(horizDR*horizDR + dhR*dhR)

	// e = e₁ + e₂ + e₃ … along the diffracted path (Bild 6), not the chord.
	e := diffractedEdgeRunLength(edges)

	// Path difference z per Gl. 26 (non-parallel top diffraction).
	z := pathDifferenceNonParallel(ds, dr, e, directDist)

	// D_refl (Gl. 20) is governed by the source-side wall: it is the wall at
	// distance d_s that reflects between itself and the wagon body.
	habs := first.Barrier.BaseHeightM
	reflective := first.Barrier.Reflective

	// Gl. 25 applies only when every selected Beugungskante is parallel.
	isParallel := true

	for _, edge := range edges {
		if !edge.Barrier.IsParallel {
			isParallel = false

			break
		}
	}

	if isParallel {
		// Gl. 25: z = sqrt((ds+dr+e)² + dPar²) - d.
		// For top diffraction between parallel barriers, dPar = 0.
		z = pathDifferenceParallel(ds, dr, e, 0, directDist)
	}

	return BarrierGeometry{
		Ds:             ds,
		Dr:             dr,
		D:              directDist,
		Z:              z,
		E:              e,
		Habs:           habs,
		ReflectiveWall: reflective,
		IsDouble:       true,
		TopDiffraction: true,
	}
}

// ComputePathBarrierAttenuation computes the barrier attenuation A_bar for a
// single straight source→receiver path, considering all barriers in the scene.
// Returns a per-band BeiblattSpectrum of attenuation values (dB, ≥ 0).
// Returns a zero spectrum if no barriers obstruct the path.
func ComputePathBarrierAttenuation(
	source, receiver geo.Point2D,
	sourceHeightM, receiverHeightM float64,
	barriers []BarrierSegment,
	agrBandValues BeiblattSpectrum,
) BeiblattSpectrum {
	shielding := newPathShielding(barriers)
	shielding.direct(source, receiver)

	return shielding.attenuation(sourceHeightM, receiverHeightM, agrBandValues)
}

// IsObstructing reports whether a barrier crossing actually obstructs the
// line of sight between source and receiver.  The barrier obstructs when its
// top height exceeds the line-of-sight height at the crossing point.
//
// The line-of-sight height is linearly interpolated between sourceHeightM and
// receiverHeightM based on the crossing's fractional position along the path.
func IsObstructing(crossing BarrierCrossing, sourceHeightM, receiverHeightM, totalDistM float64) bool {
	if totalDistM <= 0 {
		return false
	}

	return geo.ObstructsLineOfSight(
		crossing.DistFromSource, crossing.Barrier.TopHeightM,
		sourceHeightM, receiverHeightM, totalDistM,
	)
}
