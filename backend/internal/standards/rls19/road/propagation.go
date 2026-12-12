package road

import (
	"errors"
	"fmt"
	"math"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
)

// PropagationConfig defines parameters for the RLS-19 propagation model.
type PropagationConfig struct {
	// SegmentLengthM is the target sub-segment length for the Teilstueckverfahren.
	// Shorter values give more accurate results at higher computation cost.
	SegmentLengthM float64

	// SegmentLengthMode decides whether SegmentLengthM is used everywhere or
	// only where the receiver is close enough to need it. The zero value is
	// SegmentLengthFixed, which is the behaviour every caller had before the
	// field existed.
	SegmentLengthMode SegmentLengthMode

	// MinDistanceM is the minimum propagation distance (clamped).
	MinDistanceM float64

	// ReceiverHeightM is the receiver height above ground [m].
	ReceiverHeightM float64

	// OwnFacade is the facade the receiver stands at, or nil. Like
	// ReceiverHeightM it is each receiver's own, so a walk over a receiver
	// list takes it from geo.PointReceiver.OwnFacade and ignores what is set
	// here. It is excluded from JSON so that a request cannot set it for all
	// its receivers.
	OwnFacade *geo.FacadeKey `json:"-"`

	// ReceiverTerrainZ is the absolute terrain elevation at receiver positions.
	// Default 0 (ground at Z = 0 relative to the source datum).
	// Receiver absolute Z = ReceiverTerrainZ + ReceiverHeightM.
	ReceiverTerrainZ float64

	// Terrain describes topographic features (cuts, embankments) near the road.
	// Used for terrain-edge shielding (Böschungskante) and the h_m calculation.
	Terrain []TerrainProfile

	// TerrainModel is the imported DTM, already in the CRS the run computes
	// in. It is the ground h_m is measured above wherever no slope edge is
	// declared. Optional: a run without a DTM falls back to the ground
	// elevations the model itself carries, never to sea level.
	//
	// It is excluded from JSON: a terrain model is an interface over a raster
	// the project stores as a file, not a value a request carries.
	TerrainModel terrain.Model `json:"-"`

	// Reflectors are building facades or other vertical surfaces that reflect
	// sound to the receiver via additional propagation paths (up to 2 bounces).
	Reflectors []Reflector

	// Buildings act as both barriers (shielding the direct path) and reflectors
	// (adding reflected paths via the image-source method). They enable
	// house-front, perpendicular, and courtyard ("Hinterhof") scenarios.
	Buildings []Building

	// ParkingSources are RLS-19 §3.4 parking-area sources. Each lot is
	// approximated as a point source at its Center and contributes to the
	// receiver level via the standard point-source propagation chain.
	ParkingSources []ParkingSource
}

// DefaultPropagationConfig returns baseline propagation parameters.
func DefaultPropagationConfig() PropagationConfig {
	return PropagationConfig{
		SegmentLengthM:  1.0,
		MinDistanceM:    3.0,
		ReceiverHeightM: 4.0,
	}
}

// Validate checks propagation configuration.
func (cfg PropagationConfig) Validate() error {
	if !isFinite(cfg.SegmentLengthM) || cfg.SegmentLengthM <= 0 {
		return errors.New("segment_length_m must be finite and > 0")
	}

	switch cfg.SegmentLengthMode {
	case "", SegmentLengthFixed, SegmentLengthDistanceScaled:
	default:
		return fmt.Errorf("segment_length_mode must be %q or %q, got %q",
			SegmentLengthFixed, SegmentLengthDistanceScaled, cfg.SegmentLengthMode)
	}

	if !isFinite(cfg.MinDistanceM) || cfg.MinDistanceM <= 0 {
		return errors.New("min_distance_m must be finite and > 0")
	}

	if !isFinite(cfg.ReceiverHeightM) || cfg.ReceiverHeightM < 0 {
		return errors.New("receiver_height_m must be finite and >= 0")
	}

	if !isFinite(cfg.ReceiverTerrainZ) {
		return errors.New("receiver_terrain_z must be finite")
	}

	return nil
}

// forReceiver is cfg with the fields a receiver overrides set from r.
func (cfg PropagationConfig) forReceiver(r geo.PointReceiver) PropagationConfig {
	cfg.ReceiverHeightM = r.HeightM
	cfg.OwnFacade = r.OwnFacade

	return cfg
}

// referenceLengthM is the RLS-19 reference length l_0 = 1 m used to convert the
// length-related emission level L_m,E [dB(A)/m] into the sound power level of a
// sub-segment of length l_i: L_W,i = L_m,E + 10·lg(l_i / l_0).
const referenceLengthM = 1.0

// pointSourceHeightM is the height of the substitute point source above the
// ground it stands on. RLS-19 Nr. 3.2 sets it for both source shapes in one
// sentence: "In der Mitte jedes Teilstücks, bzw. im Flächenschwerpunkt jeder
// Teilfläche ist in einer Höhe von 0,5 m über dem Boden eine Punktschallquelle
// anzusetzen" (Nr. 3.2).
const pointSourceHeightM = 0.5

// Segment represents one sub-segment of a source line for the
// Teilstueckverfahren (partial segment method).
type Segment struct {
	MidPoint geo.Point2D // midpoint of this sub-segment (plan view)
	MidZ     float64     // absolute elevation of the midpoint [m]
	LengthM  float64     // length of this sub-segment [m]
}

// SplitLineIntoSegments deterministically splits a polyline into
// equal-length sub-segments for the Teilstueckverfahren.
// elevations provides per-vertex absolute Z (same length as line); if nil or
// mismatched, MidZ = 0 for all segments (flat road at Z = 0).
// The splitting is stable: same input always produces the same segments.
func SplitLineIntoSegments(line []geo.Point2D, elevations []float64, targetLengthM float64) []Segment {
	if len(line) < 2 || targetLengthM <= 0 {
		return nil
	}

	// Validate elevations.
	haveElevations := len(elevations) == len(line)

	// Calculate total line length.
	totalLength := polylineLength(line)
	if totalLength <= 0 {
		return nil
	}

	// Determine number of sub-segments (at least 1).
	n := max(int(math.Ceil(totalLength/targetLengthM)), 1)

	segLen := totalLength / float64(n)

	segments := make([]Segment, 0, n)

	for i := range n {
		// Find midpoint of the i-th sub-segment along the polyline.
		startDist := float64(i) * segLen
		endDist := startDist + segLen
		midDist := (startDist + endDist) / 2.0

		midPt := interpolateAlongPolyline(line, midDist)

		midZ := 0.0
		if haveElevations {
			midZ = interpolateZAlongPolyline(line, elevations, midDist)
		}

		segments = append(segments, Segment{
			MidPoint: midPt,
			MidZ:     midZ,
			LengthM:  segLen,
		})
	}

	return segments
}

// polylineLength computes the total length of a polyline.
//
// The reduction is compensated because the vertex count scales with the model,
// per docs/policies/determinism.md §3.
func polylineLength(line []geo.Point2D) float64 {
	var total numeric.CompensatedSum

	for i := 1; i < len(line); i++ {
		total.Add(dist2D(line[i-1], line[i]))
	}

	return total.Sum()
}

// interpolateAlongPolyline finds the point at a given distance along a polyline.
func interpolateAlongPolyline(line []geo.Point2D, distance float64) geo.Point2D {
	if distance <= 0 {
		return line[0]
	}

	cumDist := 0.0

	for i := 1; i < len(line); i++ {
		segLen := dist2D(line[i-1], line[i])
		if cumDist+segLen >= distance {
			// Interpolate within this edge.
			t := (distance - cumDist) / segLen
			if t < 0 {
				t = 0
			}

			if t > 1 {
				t = 1
			}

			return geo.Point2D{
				X: line[i-1].X + t*(line[i].X-line[i-1].X),
				Y: line[i-1].Y + t*(line[i].Y-line[i-1].Y),
			}
		}

		cumDist += segLen
	}

	return line[len(line)-1]
}

// interpolateZAlongPolyline linearly interpolates elevation at a given
// cumulative distance along a polyline with per-vertex elevations.
func interpolateZAlongPolyline(line []geo.Point2D, elevations []float64, distance float64) float64 {
	if distance <= 0 {
		return elevations[0]
	}

	cumDist := 0.0

	for i := 1; i < len(line); i++ {
		segLen := dist2D(line[i-1], line[i])
		if cumDist+segLen >= distance {
			t := (distance - cumDist) / segLen
			if t < 0 {
				t = 0
			}

			if t > 1 {
				t = 1
			}

			return elevations[i-1] + t*(elevations[i]-elevations[i-1])
		}

		cumDist += segLen
	}

	return elevations[len(elevations)-1]
}

func dist2D(a, b geo.Point2D) float64 {
	dx := b.X - a.X
	dy := b.Y - a.Y

	return math.Sqrt(dx*dx + dy*dy)
}

// AttenuationComponents holds the individual attenuation terms for one
// source-receiver path (for diagnostics/reporting).
type AttenuationComponents struct {
	GeometricDivergence  float64 // D_div: geometric spreading [dB]
	AirAbsorption        float64 // D_atm: atmospheric absorption [dB]
	GroundMeteorological float64 // D_gr: ground + meteorological [dB]
	BarrierShielding     float64 // D_z: barrier/terrain-edge insertion loss [dB]
	Total                float64 // total attenuation [dB]
}

// computeAttenuation computes free-field propagation attenuation.
//
// RLS-19 propagation terms (Eqs. 12–14):
//
//	D_div = 20·lg(s) + 10·lg(2π)  geometric spreading, hemispherical [3D slant s]
//	D_atm = α · s / 1000           air absorption [3D slant distance s]
//	D_gr  = ground correction      [plan distance s_gr, mean height h_m]
//
// RLS-19 Eq. 11: total = D_div + D_atm + max(D_gr; D_z)
// When a barrier or terrain edge shields the path, D_z ≥ D_gr in typical cases;
// the caller applies max(D_gr, D_z) rather than summing both.
func computeAttenuation(planDistM, slantDistM, hm float64, cfg PropagationConfig) AttenuationComponents {
	s := acoustics.ClampDistance(slantDistM, cfg.MinDistanceM)
	sgr := acoustics.ClampDistance(planDistM, cfg.MinDistanceM)

	// Geometric divergence (point source, hemispherical radiation into ground half-space).
	// RLS-19 Eq. 12: D_div = 20·lg(s) + 10·lg(2π) ≈ 20·lg(s) + 7.98 dB
	// The 2π factor (not 4π) accounts for the ground-reflection assumption.
	aDiv := 20*math.Log10(s) + 10*math.Log10(2*math.Pi)

	// Air absorption (3D slant distance).
	aAtm := acoustics.AirAbsorption(PropagationConstants.AirAbsorptionCoeff, s)

	// Ground + meteorological correction.
	aGround := computeGroundCorrection(sgr, hm)

	total := aDiv + aAtm + aGround

	return AttenuationComponents{
		GeometricDivergence:  aDiv,
		AirAbsorption:        aAtm,
		GroundMeteorological: aGround,
		Total:                total,
	}
}

// computeGroundCorrection returns the combined ground and meteorological
// attenuation term D_gr (RLS-19 / DIN ISO 9613-2):
//
//	D_gr = 4.8 − (2·h_m / s_gr) · (17 + 300/s_gr),   minimum 0
//
// h_m is the mean path height above terrain; s_gr is the plan-view distance.
func computeGroundCorrection(planDistM, hm float64) float64 {
	if planDistM <= 0 {
		return 0
	}

	dgr := 4.8 - (2*hm/planDistM)*(17+300/planDistM)
	if dgr < 0 {
		return 0
	}

	return dgr
}

// ComputeReceiverLevels computes LrDay/LrNight at one receiver from all sources
// using the Teilstueckverfahren (partial segment method).
// Barriers are optional; pass nil for free-field calculation.
//
// It prepares a Scene for this one receiver, which is what the whole call costs
// for a single point. A caller with a receiver list must not use it in a loop:
// PrepareScene once and Scene.ComputeReceivers derive the sources, the
// Teilstücke and the building-derived barrier and reflector sets exactly once
// for the whole grid.
func ComputeReceiverLevels(receiver geo.Point2D, sources []RoadSource, barriers []Barrier, cfg PropagationConfig) (PeriodLevels, error) {
	// Both checks stay ahead of the scene so that an invalid configuration and
	// an unusable receiver are still reported before anything the sources may
	// be wrong about, as they were when this function did the work itself.
	err := cfg.Validate()
	if err != nil {
		return PeriodLevels{}, err
	}

	if !receiver.IsFinite() {
		return PeriodLevels{}, errors.New("receiver is not finite")
	}

	scene, err := prepareScene(sources, barriers, cfg)
	if err != nil {
		return PeriodLevels{}, err
	}

	return scene.receiverLevels(receiver, cfg)
}

// appendSegmentContributions adds one Teilstück's direct contribution and every
// mirrored contribution it produces.
//
// baseDayDB and baseNightDB are the sound power levels the Teilstück starts
// from: its length-related emission level L_m,E plus 10·lg(l_i/l_0), already
// composed by prepareSource because both halves are receiver-independent (see
// preparedSource). This is the same shape appendReflectedContribs takes, and
// for the same reason — the source shape settles the starting power, and
// everything below is the §3.5 chain, which does not care how it was reached.
func appendSegmentContributions(
	sums *periodSums,
	baseDayDB, baseNightDB float64,
	seg Segment,
	receiver geo.Point2D,
	receiverZ float64,
	sourceHeightM float64,
	effectiveBarriers []Barrier,
	reflectors *reflectorField,
	effectiveCfg PropagationConfig,
	terrain []TerrainProfile,
	scratch *pathScratch,
) {
	// Absolute source Z (road surface + 0.5 m source height).
	sourceZ := seg.MidZ + sourceHeightM

	// Plan-view and 3D slant distances.
	planDist := dist2D(seg.MidPoint, receiver)
	dz := receiverZ - sourceZ
	slantDist := math.Sqrt(planDist*planDist + dz*dz)

	// Mean height above the ground for the ground correction. The ground under
	// the source is the road surface the substitute point source stands 0.5 m
	// above; under the receiver it is the terrain elevation the receiver height
	// is measured from.
	hm := computeMeanHeight(groundPath{
		source:          seg.MidPoint,
		receiver:        receiver,
		sourceZ:         sourceZ,
		receiverZ:       receiverZ,
		sourceGroundZ:   seg.MidZ,
		receiverGroundZ: effectiveCfg.ReceiverTerrainZ,
		profiles:        effectiveCfg.Terrain,
		dtm:             effectiveCfg.TerrainModel,
	})

	// Free-field attenuation (D_div + D_atm + D_gr).
	att := computeAttenuation(planDist, slantDist, hm, effectiveCfg)

	// Barrier shielding (relative heights, existing approach).
	barrierLoss := 0.0

	if len(effectiveBarriers) > 0 {
		shielding := computeShielding(
			seg.MidPoint, sourceHeightM,
			receiver, effectiveCfg.ReceiverHeightM,
			effectiveBarriers, reflectorExclusion{}, scratch,
		)
		barrierLoss = shielding.InsertionLoss
	}

	// Terrain-edge shielding (absolute Z).
	terrainLoss := 0.0

	if len(terrain) > 0 {
		terrainShield := computeTerrainEdgeShielding(
			seg.MidPoint, sourceZ,
			receiver, receiverZ,
			terrain,
		)
		terrainLoss = terrainShield.InsertionLoss
	}

	att = applyShielding(att, math.Max(barrierLoss, terrainLoss))

	sums.add(baseDayDB-att.Total, baseNightDB-att.Total)

	// Reflected paths: each adds an independent energy contribution via
	// the image-source method. Ground correction uses mean height along
	// the reflected path (flat terrain approximation for reflected legs).
	appendReflectedContribs(
		sums,
		baseDayDB, baseNightDB,
		seg.MidPoint, sourceHeightM, sourceZ, receiver, receiverZ,
		effectiveBarriers, reflectors, effectiveCfg, scratch,
	)
}

// applyShielding folds an insertion loss into a free-field attenuation per
// RLS-19 Eq. 11: total = D_div + D_atm + max(D_gr; D_z). Ground effect and
// shielding are not additive — only the larger of the two applies.
//
// Both the road Teilstück path and the Parkplatz path go through here, so they
// cannot combine the same two terms differently.
func applyShielding(att AttenuationComponents, insertionLoss float64) AttenuationComponents {
	if insertionLoss <= 0 {
		return att
	}

	att.BarrierShielding = insertionLoss
	att.Total = att.GeometricDivergence + att.AirAbsorption +
		math.Max(att.GroundMeteorological, insertionLoss)

	return att
}

// buildingBarriers returns the combined list of explicit barriers and barriers
// derived from buildings (each ring of a building acts as a shielding barrier).
func buildingBarriers(explicit []Barrier, buildings []Building) []Barrier {
	if len(buildings) == 0 {
		return explicit
	}

	merged := make([]Barrier, 0, len(explicit)+len(buildings))
	merged = append(merged, explicit...)

	for _, b := range buildings {
		merged = append(merged, b.asBarriers()...)
	}

	return merged
}

// buildingReflectors returns the combined list of explicit reflectors and
// reflectors derived from buildings (each ring of a building acts as a
// reflecting surface).
func buildingReflectors(explicit []Reflector, buildings []Building) []Reflector {
	if len(buildings) == 0 {
		return explicit
	}

	merged := make([]Reflector, 0, len(explicit)+len(buildings))
	merged = append(merged, explicit...)

	for _, b := range buildings {
		merged = append(merged, b.asReflectors()...)
	}

	return merged
}

// appendReflectedContribs appends reflected-path energy contributions to the
// day and night contribution slices. Each reflected path is treated as an
// additional point source at the image-source position; ground correction uses
// the mean height of the direct path (flat terrain approximation for the
// reflected legs, which is adequate for first-order use).
//
// Active Teilstück (Bild 14): only the sub-segment whose reflected ray
// geometrically intersects the reflector contributes as a mirror source. This
// is enforced inside computeReflectedPaths via the segment-intersection check —
// sub-segments with no valid crossing return no reflected paths and therefore
// add no energy.
// appendReflectedContribs adds one contribution per valid mirrored path.
//
// baseDayDB and baseNightDB are the sound power levels the path starts from,
// already composed for the source shape: a road Teilstück passes its
// length-related emission plus 10*lg(l_i/l_0), a Parkplatzteilflaeche its total
// power. That is the only thing that differs between the two source shapes, so
// it is the only thing the caller supplies — everything below is the §3.5
// chain, which Nr. 3.5 applies to a Spiegelschallquelle exactly as to an
// original source.
func appendReflectedContribs(
	sums *periodSums,
	baseDayDB, baseNightDB float64,
	source geo.Point2D, sourceHeightM, sourceZ float64,
	receiver geo.Point2D, receiverZ float64,
	effectiveBarriers []Barrier,
	reflectors *reflectorField,
	cfg PropagationConfig,
	scratch *pathScratch,
) {
	if reflectors == nil || len(reflectors.walls) == 0 {
		return
	}

	var reflPaths []reflectedPath
	if scratch != nil {
		reflPaths = scratch.reflectedPaths[:0]
	}

	reflPaths = reflectors.appendPaths(reflPaths, source, sourceZ, receiver, receiverZ, scratch)

	if scratch != nil {
		scratch.reflectedPaths = reflPaths
	}

	own := reflectors.ownFacade(cfg.OwnFacade)

	for k := range reflPaths {
		rp := &reflPaths[k]

		if reflectors.endsOnOwnFacade(rp, receiver, own) {
			continue
		}

		// Ground correction uses the mean height along the reflected path
		// (flat-terrain approximation for reflected legs). Terrain edges are
		// left off the mirrored leg for the same reason: the image path does
		// not lie over the sampled ground profile.
		//
		// The height is measured above the ground each end stands on — the road
		// surface or parking surface under the source, the receiver's own
		// terrain elevation under the receiver — and not above the datum. The
		// mean of the two absolute Z values would make a site 400 m up read as
		// a path 400 m in the air and lose D_gr entirely.
		hmRefl := (sourceHeightM + (receiverZ - cfg.ReceiverTerrainZ)) / 2.0
		attRefl := computeAttenuation(rp.planDistM, rp.slantDistM, hmRefl, cfg)

		var shielding float64

		if reflectors.isYardPath(rp, source, receiver) {
			route, ok := reflectors.yardPathLegs(rp, source, receiver)
			if !ok {
				continue
			}

			shielding = routeShielding(
				route[:rp.bounces+2], sourceHeightM, cfg.ReceiverHeightM, effectiveBarriers, scratch,
			).InsertionLoss
		} else {
			shielding = reflectedPathShielding(rp, sourceHeightM, receiver, effectiveBarriers, reflectors, cfg, scratch)
		}

		attRefl = applyShielding(attRefl, shielding)

		// D_RV is a separate additive term of Eq. 2 / Eq. 3, not a candidate in
		// Eq. 11's max{D_gr; D_z}. It is therefore added after applyShielding
		// has settled that maximum, never folded into it.
		attRefl.Total += rp.lossDB

		sums.add(baseDayDB-attRefl.Total, baseNightDB-attRefl.Total)
	}
}

// reflectedPathShielding returns D_z for one mirrored path, measured from the
// image source, per RLS-19 Nr. 3.5: "Bei der Schallquelle kann es sich auch um
// eine Spiegelschallquelle handeln" (Nr. 3.5).
// The barriers a mirrored path bounced off are dropped from the calculation —
// see dropExcludedBarriers. A reflected ray crosses its own reflector by
// construction, which is what the reflection search tests for, so counting
// that crossing as a diffraction edge would invent a shielding loss exactly
// where the standard sees a reflection. Buildings are barrier and reflector at
// once under one ID (Building.asBarrier and Building.asReflector), which is
// why the identity travels with the path.
//
// The exclusion is per reflector, not per facade: another wall of the *same*
// building does not shield that building's own mirrored path. That direction
// over-predicts the level and is declared in the conformance document. At a
// receiver linked to a facade, endsOnOwnFacade has already left out the paths
// that would reach it through its own building that way.
func reflectedPathShielding(
	rp *reflectedPath,
	sourceHeightM float64,
	receiver geo.Point2D,
	effectiveBarriers []Barrier,
	reflectors *reflectorField,
	cfg PropagationConfig,
	scratch *pathScratch,
) float64 {
	return computeShielding(
		rp.imagePoint, sourceHeightM,
		receiver, cfg.ReceiverHeightM,
		effectiveBarriers, reflectors.exclusion(rp), scratch,
	).InsertionLoss
}
