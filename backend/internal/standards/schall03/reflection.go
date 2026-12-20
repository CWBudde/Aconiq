package schall03

import (
	"errors"
	"fmt"
	"math"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
)

// WallSurfaceType identifies the acoustic surface category of a reflecting
// wall per Table 18.
type WallSurfaceType int

const (
	// WallSurfaceHard is "Ebene und harte Wände" — D_ρ = 0 dB.
	WallSurfaceHard WallSurfaceType = iota
	// WallSurfaceBuilding is "Gebäudewände mit Fenstern und kleinen Anbauten" — D_ρ = −1 dB.
	WallSurfaceBuilding
	// WallSurfaceAbsorbing is "Absorbierende Schallschutzwände" — D_ρ = −4 dB.
	WallSurfaceAbsorbing
	// WallSurfaceHighlyAbsorbing is "Hoch absorbierende Schallschutzwände" — D_ρ = −8 dB.
	WallSurfaceHighlyAbsorbing
)

// table18 maps WallSurfaceType to D_ρ absorption loss in dB (Table 18).
var table18 = [4]float64{0, -1, -4, -8}

// Table18AbsorptionLoss returns D_ρ in dB for the given wall surface type.
func Table18AbsorptionLoss(surface WallSurfaceType) float64 {
	if surface < 0 || int(surface) >= len(table18) {
		return 0
	}

	return table18[surface]
}

// ReflectingWall describes one reflecting surface as a 2D line segment
// with a height and acoustic surface type.
type ReflectingWall struct {
	A       geo.Point2D     `json:"a"`        // first endpoint
	B       geo.Point2D     `json:"b"`        // second endpoint
	HeightM float64         `json:"height_m"` // wall height above ground [m], as built; see BarrierSegment.TopHeightM
	Surface WallSurfaceType `json:"surface"`  // acoustic surface category (Table 18)
	// ObstacleID names the physical obstacle this facade belongs to, in the
	// same namespace as BarrierSegment.ObstacleID.  A building is reflector
	// and obstacle at once: it shields the paths it reflects like any other,
	// but a corner of it behind the reflecting facade is no way round it for
	// the sound in front (pathLeg.hides).
	//
	// An empty ObstacleID means "this wall belongs to no named obstacle", and
	// then every corner counts.
	ObstacleID string `json:"obstacle_id,omitempty"`
	// BuildingRef is the building feature this wall is part of, as a receiver's
	// facade link names it (geo.FacadeKey.BuildingRef), and empty on anything
	// that is not a building. ObstacleID cannot serve: it is one part of one
	// feature, and internal. As on BarrierSegment, it is what tells a building
	// from a wall for Nr. 6.5: a wall with none may be lowered as a low noise
	// wall.
	BuildingRef string `json:"building_ref,omitempty"`
	// InteriorSide is the side of A→B the building's interior lies on, and
	// none for a free-standing wall or an unstated one.
	InteriorSide geo.LineSide `json:"interior_side,omitempty"`

	// Yard is BarrierSegment.Yard for a wall.
	Yard int `json:"yard,omitempty"`

	// ownHouse is the receiver's own building, which no path's last leg may run
	// through. It is set per receiver by NormativeScene.forReceiver; see
	// endsPathAt.
	ownHouse *ownHouse

	// asBuiltHeightM is BarrierSegment.asBuiltTopM for a wall.
	asBuiltHeightM float64
}

// Validate checks the wall for geometric and physical validity, as built; see
// BarrierSegment.Validate.
func (w ReflectingWall) Validate() error {
	if !w.A.IsFinite() || !w.B.IsFinite() {
		return errors.New("ReflectingWall: endpoints must be finite")
	}

	if geo.Distance(w.A, w.B) < 1e-9 {
		return errors.New("ReflectingWall: wall has zero length")
	}

	height := w.HeightM
	if w.asBuiltHeightM != 0 {
		height = w.asBuiltHeightM
	}

	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return errors.New("ReflectingWall: HeightM must be finite and > 0")
	}

	if w.Surface < WallSurfaceHard || w.Surface > WallSurfaceHighlyAbsorbing {
		return fmt.Errorf("ReflectingWall: unknown surface type %d", w.Surface)
	}

	return nil
}

// Length returns the wall segment length in metres.
func (w ReflectingWall) Length() float64 {
	return geo.Distance(w.A, w.B)
}

// bouncesInside reports whether a bounce between two points is on the inner side
// of a building's wall. The points are on one side of the wall, but one of them
// may stand on its very line, as a receiver at a facade does, and then the other
// says where the sound is.
func (w ReflectingWall) bouncesInside(from, to geo.Point2D) bool {
	return w.InteriorSide != geo.LineSideNone &&
		(geo.SideOfLine(w.A, w.B, from) == w.InteriorSide || geo.SideOfLine(w.A, w.B, to) == w.InteriorSide)
}

// endsPathAt reports whether a reflection path may end on w with its last
// bounce at point.
func (w ReflectingWall) endsPathAt(point geo.Point2D) bool {
	return w.ownHouse == nil || w.ownHouse.endsPath(point)
}

// MirrorSource computes the image (mirror) source position by reflecting
// the source point across the infinite line defined by the wall segment.
// Returns (imagePoint, true) on success.
// Returns (zero, false) if the wall is degenerate (zero length).
func MirrorSource(source geo.Point2D, wall ReflectingWall) (geo.Point2D, bool) {
	// Wall direction vector.
	dx := wall.B.X - wall.A.X
	dy := wall.B.Y - wall.A.Y
	lenSq := dx*dx + dy*dy

	if lenSq < 1e-18 {
		return geo.Point2D{}, false
	}

	// Project source onto the wall line: parameter t along A→B.
	t := ((source.X-wall.A.X)*dx + (source.Y-wall.A.Y)*dy) / lenSq

	// Foot of perpendicular from source onto the wall line.
	footX := wall.A.X + t*dx
	footY := wall.A.Y + t*dy

	// Mirror = source + 2*(foot - source) = 2*foot - source.
	return geo.Point2D{
		X: 2*footX - source.X,
		Y: 2*footY - source.Y,
	}, true
}

// ReflectionGeometry holds the computed geometry for one specular reflection.
type ReflectionGeometry struct {
	ReflectionPoint geo.Point2D // point on wall where reflection occurs
	ImageSource     geo.Point2D // mirror source position
	DSO             float64     // distance travelled from the source to the reflection point [m]
	DOR             float64     // distance yet to travel from there to the receiver [m]
	Beta            float64     // angle between reflected path and wall normal [rad]
	LMin            float64     // smallest wall dimension (min of length, height) [m]
}

// ComputeReflectionGeometry determines the specular reflection geometry for a
// source, receiver, and wall.  Returns (geometry, true) if a valid reflection
// point exists on the wall segment and both source and receiver are on the same
// side of the wall.  Returns (zero, false) otherwise.
func ComputeReflectionGeometry(source, receiver geo.Point2D, wall ReflectingWall) (ReflectionGeometry, bool) {
	return reflectionGeometry(source, receiver, &wall)
}

func reflectionGeometry(source, receiver geo.Point2D, wall *ReflectingWall) (ReflectionGeometry, bool) {
	// 1. Check source and receiver are on the same side of the wall.
	if !sameSide(source, receiver, wall) {
		return ReflectionGeometry{}, false
	}

	// 2. Mirror the source across the wall line.
	imageSource, ok := MirrorSource(source, *wall)
	if !ok {
		return ReflectionGeometry{}, false
	}

	// 3. Find where the line from imageSource to receiver intersects the wall
	//    segment.  This is the reflection point.
	reflPoint, ok := segmentLineIntersection(imageSource, receiver, wall.A, wall.B)
	if !ok {
		return ReflectionGeometry{}, false
	}

	// 4. Compute distances and angle.
	dSO := geo.Distance(source, reflPoint)
	dOR := geo.Distance(reflPoint, receiver)

	// Wall normal (perpendicular to wall direction, either orientation).
	dx := wall.B.X - wall.A.X
	dy := wall.B.Y - wall.A.Y
	wallLen := math.Sqrt(dx*dx + dy*dy)
	// Normal: (-dy, dx) normalized.
	nx := -dy / wallLen
	ny := dx / wallLen

	// β = angle between the reflected path direction at the reflection point
	// and the wall normal.
	toRecvX := receiver.X - reflPoint.X
	toRecvY := receiver.Y - reflPoint.Y
	toRecvLen := math.Sqrt(toRecvX*toRecvX + toRecvY*toRecvY)

	beta := 0.0

	if toRecvLen > 1e-9 {
		cosB := math.Abs(toRecvX*nx+toRecvY*ny) / toRecvLen
		cosB = math.Min(cosB, 1.0)
		beta = math.Acos(cosB)
	}

	lMin := math.Min(wallLen, wall.HeightM)

	return ReflectionGeometry{
		ReflectionPoint: reflPoint,
		ImageSource:     imageSource,
		DSO:             dSO,
		DOR:             dOR,
		Beta:            beta,
		LMin:            lMin,
	}, true
}

// sameSide returns true if points p and q are on the same side of the line
// defined by the wall segment (or if either is exactly on the line).
func sameSide(p, q geo.Point2D, wall *ReflectingWall) bool {
	dx := wall.B.X - wall.A.X
	dy := wall.B.Y - wall.A.Y
	crossP := dx*(p.Y-wall.A.Y) - dy*(p.X-wall.A.X)
	crossQ := dx*(q.Y-wall.A.Y) - dy*(q.X-wall.A.X)

	return crossP*crossQ >= 0
}

// segmentLineIntersection finds the point where the line through p1→p2
// intersects the segment s1→s2.  Returns (point, true) if the intersection
// lies within the segment (0 ≤ t ≤ 1).
func segmentLineIntersection(p1, p2, s1, s2 geo.Point2D) (geo.Point2D, bool) {
	dx := p2.X - p1.X
	dy := p2.Y - p1.Y
	sx := s2.X - s1.X
	sy := s2.Y - s1.Y

	denom := sx*dy - sy*dx
	if math.Abs(denom) < 1e-12 {
		return geo.Point2D{}, false // parallel
	}

	// Parameter along the segment s1→s2.
	t := ((p1.X-s1.X)*dy - (p1.Y-s1.Y)*dx) / denom

	if t < 0 || t > 1 {
		return geo.Point2D{}, false // outside segment
	}

	return geo.Point2D{
		X: s1.X + t*sx,
		Y: s1.Y + t*sy,
	}, true
}

// ReflectedSubsegmentContrib computes the linear acoustic power contribution
// from one track subsegment to a receiver along a reflected path.
//
// It runs the same kernel as normativeSubsegmentContrib (subsegmentContrib in
// compute.go, Gl. 6, 8-16) but:
//   - Uses the reflected path distance instead of the direct distance
//   - Applies the cumulative absorption loss D_ρ from wall reflections (Gl. 28)
//   - No barrier diffraction
//
// dp:              horizontal reflected path distance [m]
// stepLen:         subsegment length [m]
// sinDelta2:       sin²(δ) directivity for the reflected path direction
// waterFractionW:  fraction of reflected path over water [0, 1]
// dRho:            cumulative absorption loss from reflections [dB] (negative or zero).
func ReflectedSubsegmentContrib(
	emission *StreckeEmissionResult,
	elevationM float64,
	receiver ReceiverInput,
	dp, stepLen, sinDelta2, waterFractionW float64,
	dRho, groundOffsetM float64,
) float64 {
	// Gl. 28: the image source level includes D_ρ; the rest of the chain is the
	// direct-path kernel, here without barriers.
	src := streckeWalked(emission, nil, elevationM, waterFractionW)

	return subsegmentContrib(&src, receiver, dp, stepLen, sinDelta2, dRho, groundOffsetM, nil)
}

// MaxReflectionOrder is the maximum number of bounces per Schall 03.
const MaxReflectionOrder = 3

// ReflectionPath describes one validated multi-order reflection path, with the
// points it bounces at.
type ReflectionPath struct {
	Order      int                  // reflection order (1 = single bounce, 2 = double, etc.)
	Walls      []int                // indices into the walls slice, one per bounce
	Geometries []ReflectionGeometry // geometry per bounce
	TotalDist  float64              // total reflected path length [m]
	DRho       float64              // cumulative absorption loss D_ρ [dB]
}

// EffectiveSource is the fully unfolded origin of the path — the image source of
// the *last* bounce, the source mirrored over every wall of the path in order.
// The straight line from there to the receiver is the path unfolded: TotalDist
// long, and the one its last leg lies on.
//
// A path has at least one bounce, but the method is exported, so an empty path
// returns the zero point rather than panicking.
func (p ReflectionPath) EffectiveSource() geo.Point2D {
	if len(p.Geometries) == 0 {
		return geo.Point2D{}
	}

	return p.Geometries[len(p.Geometries)-1].ImageSource
}

// sameBounces reports whether two paths of one order bounce at the same points.
func (p ReflectionPath) sameBounces(q *ReflectionPath) bool {
	for i := range p.Geometries {
		if geo.Distance(p.Geometries[i].ReflectionPoint, q.Geometries[i].ReflectionPoint) > coincidentBounceM {
			return false
		}
	}

	return true
}

// EnumerateReflectionPaths finds all reflection paths from source to receiver
// via the given walls, up to maxOrder bounces, by order and within one order by
// their wall indices. reflection_search.go says what a path is.
func EnumerateReflectionPaths(source, receiver geo.Point2D, walls []ReflectingWall, maxOrder int) []ReflectionPath {
	return newReflectionSearch(receiver, walls, maxOrder).from(source)
}

// ComputeReflectedLineSourceLpAeq integrates reflected path contributions along
// a track centerline for one emission result, returning the total reflected
// contribution in dB.
func ComputeReflectedLineSourceLpAeq(
	emission *StreckeEmissionResult,
	centerline []geo.Point2D,
	elevationM float64,
	receiver ReceiverInput,
	waterFractionW float64,
	walls []ReflectingWall,
) float64 {
	src := streckeWalked(emission, centerline, elevationM, waterFractionW)

	return reflectedLineSourceLpAeqWithBarriers(&src, receiver, walls, nil, nil, nil)
}

// reflectedPathGroundOffset resolves the ground under a *mirrored* path.
//
// It is measured along the real subsegment→receiver line, not along the
// unfolded image-source ray.  The unfolded ray's origin is a construction, not
// a place: it can land inside a hillside, on the far side of a valley, or
// outside the DTM entirely, and the terrain it would cross is terrain the sound
// never travels over.  The sound does travel from this subsegment to this
// receiver — by a detour — and the ground along that corridor is the only
// physical ground the path has.
//
// RLS-19 draws the same line at rls19/road/propagation.go (hmRefl): declared
// terrain edges are left off the mirrored leg, and h_m is taken from the ground
// each real end stands on.  Schall 03 additionally keeps the rise along that
// real corridor, because here the DTM is the only ground description there is
// and dropping it would put a reflected path back on the flat plane while the
// direct path from the same subsegment stands on the hill.
func reflectedPathGroundOffset(dtm terrain.Model, source geo.Point2D, receiver ReceiverInput) float64 {
	return resolvePathGroundOffset(dtm, source, receiver)
}

// reflectedRayTerms returns the propagation distance and sin²(δ) for one
// enumerated reflection path leaving the subsegment midpoint pt.
//
// The distance is the total reflected path length, clamped to the 1 m
// near-field floor.
//
// The directivity uses a different ray: Gl. 28's D_Ir is the directivity of the
// point source "in der Richtung des Spiegelschallempfängers" — the direction
// from the source towards the mirrored receiver, which is the same ray as
// source → first reflection point (Bild 8: R lies on Q–IO_i).  The
// source→own-image direction is perpendicular to the wall by construction and
// does not depend on the receiver at all.
func reflectedRayTerms(pt geo.Point2D, rp ReflectionPath, tvX, tvY, tvLen float64) (float64, float64) {
	firstGeom := rp.Geometries[0]
	rvX := firstGeom.ReflectionPoint.X - pt.X
	rvY := firstGeom.ReflectionPoint.Y - pt.Y
	dp := math.Sqrt(rvX*rvX + rvY*rvY)

	if dp < 1 {
		dp = 1
	}

	sinDelta2 := normativeSinDelta2(rvX, rvY, dp, tvX, tvY, tvLen)

	reflDist := rp.TotalDist
	if reflDist < 1 {
		reflDist = 1
	}

	return reflDist, sinDelta2
}

// ComputeReflectedLineSourceLpAeqWithBarriers is like
// ComputeReflectedLineSourceLpAeq but includes barrier attenuation on reflected
// paths, found on each path's real legs; see legs.go.
func ComputeReflectedLineSourceLpAeqWithBarriers(
	emission *StreckeEmissionResult,
	centerline []geo.Point2D,
	elevationM float64,
	receiver ReceiverInput,
	waterFractionW float64,
	walls []ReflectingWall,
	barriers []BarrierSegment,
) float64 {
	src := streckeWalked(emission, centerline, elevationM, waterFractionW)

	return reflectedLineSourceLpAeqWithBarriers(&src, receiver, walls, barriers, nil, nil)
}

// reflectedLineSourceLpAeqWithBarriers is
// ComputeReflectedLineSourceLpAeqWithBarriers with the run's terrain model in
// hand.  See reflectedPathGroundOffset for which ground a mirrored path is
// measured against, and eachSubsegment for done.  Both barriers and dtm may be
// nil.  src is a track's emission along its centerline or a yard source; its
// class says whether the mirror source has a D_Ir and which C₂ the shielding
// of its paths takes.
func reflectedLineSourceLpAeqWithBarriers(
	src *walkedSource,
	receiver ReceiverInput,
	walls []ReflectingWall,
	barriers []BarrierSegment,
	dtm terrain.Model,
	done <-chan struct{},
) float64 {
	if len(walls) == 0 {
		return math.Inf(-1)
	}

	search := newReflectionSearch(receiver.Point, walls, MaxReflectionOrder)

	var shielding *pathShielding
	if len(barriers) > 0 {
		shielding = newClassPathShielding(barriers, src.class)
		shielding.pocketFallbacks, shielding.pocketBudget, shielding.done = src.pocketFallbacks, src.pocketBudget, done
	}

	var total numeric.CompensatedSum

	eachTeilstueck(done, src.geometry, src.point, func(pt geo.Point2D, stepLen, tvX, tvY, tvLen float64) {
		paths := search.from(pt)
		if len(paths) == 0 {
			return
		}

		groundOffsetM := reflectedPathGroundOffset(dtm, pt, receiver)

		for i := range paths {
			rp := &paths[i]
			reflDist, sd2 := reflectedRayTerms(pt, *rp, tvX, tvY, tvLen)

			if shielding != nil {
				shielding.along(pt, receiver.Point, rp, walls)
			}

			total.Add(subsegmentContrib(
				src, receiver, reflDist, stepLen, sd2, rp.DRho, groundOffsetM, shielding,
			))
		}
	})

	return lineSourceLevel(total.Sum())
}

// FresnelCheck implements Gl. 27 to determine whether a reflecting surface is
// large enough for a valid specular reflection.  The check uses the lowest
// octave band frequency (63 Hz, λ ≈ 5.397 m) as the most restrictive case.
// If the wall passes at 63 Hz it passes for all higher-frequency bands.
//
//	l_min · cos(β) > √(2λ / (1/d_so + 1/d_or))
//
// lMin:  smallest dimension of the reflector [m] (typically wall length or height)
// beta:  angle between source→receiver line and reflector normal [rad]
// dSO:   source-to-reflector distance [m]
// dOR:   reflector-to-receiver distance [m].
func FresnelCheck(lMin, beta, dSO, dOR float64) bool {
	const lambda63 = speedOfSound / 63.0 // ≈ 5.397 m

	if dSO <= 0 || dOR <= 0 {
		return false
	}

	lhs := lMin * math.Cos(beta)
	rhs := math.Sqrt(2.0 * lambda63 / (1.0/dSO + 1.0/dOR))

	return lhs > rhs
}
