package schall03

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/aconiq/backend/internal/acoustics"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
	"github.com/aconiq/backend/internal/workpool"
)

// heightAboveSO maps Teilquelle height index h to metres above Schienenoberkante.
// h=1 → 0 m (rail level), h=2 → 4 m (pantograph), h=3 → 5 m (above pantograph).
var heightAboveSO = map[int]float64{1: 0, 2: 4, 3: 5}

// teilquelleHeightIndices lists the Teilquelle height indices in a fixed order.
//
// Emission spectra are stored in a map[int]BeiblattSpectrum.  Ranging over that
// map and accumulating floats would make the summation order depend on Go's
// randomised map iteration, which docs/policies/determinism.md forbids ("Map
// iteration order must never influence numeric results").  Every accumulation
// over PerHeight therefore walks this slice instead.
var teilquelleHeightIndices = [3]int{1, 2, 3}

// buildVehicleInputs converts a TrainOperation into VehicleInput records for
// one planning period using the provided trains-per-hour value.
//
// It takes a speedZonePart rather than a bare TrackSegment so that a stretch
// lying between two Nr. 5.3.2 zones carries its substitution suppression into
// the emission computation.
func buildVehicleInputs(part speedZonePart, op TrainOperation, trainsPerHour float64) StreckeEmissionInput {
	seg := part.segment

	// The mode is derived from the first Fz of the composition, the same
	// convention ComputeStreckeEmission uses to pick between Tabelle 7 and
	// Tabelle 15.  It decides which speed rule applies: Nr. 4.3 for
	// Eisenbahnen, Nr. 5.3.2 for Straßenbahnen.
	isStrassenbahn := len(op.FzComposition) > 0 && IsStrassenbahnFz(op.FzComposition[0].Fz)
	effectiveSpeed := resolveEffectiveSpeed(seg.StreckeMaxKPH, op.SpeedKPH, seg.IsStation, isStrassenbahn)

	scope := scopeStrecke
	if seg.Rangier {
		// Festlegungen zu Tabelle 10: 70 km/h in every part of the yard.
		effectiveSpeed, scope = RangierMovementSpeedKPH, scopeRangierMovement
	}

	vehicles := make([]VehicleInput, 0, len(op.FzComposition))
	for _, fc := range op.FzComposition {
		vehicles = append(vehicles, VehicleInput{
			Fz:       fc.Fz,
			NPerHour: trainsPerHour * float64(fc.Count),
		})
	}

	return StreckeEmissionInput{
		Vehicles:        vehicles,
		SpeedKPH:        effectiveSpeed,
		Fahrbahn:        seg.Fahrbahn,
		SFahrbahn:       seg.SFahrbahn,
		Surface:         seg.Surface,
		BridgeType:      seg.BridgeType,
		BridgeMitig:     seg.BridgeMitig,
		CurveRadiusM:    seg.CurveRadiusM,
		PermanentlySlow: seg.PermanentlySlow,

		SubstitutionSuppressed: part.substitutionSuppressed,

		scope: scope,
	}
}

// prepareSpeedZoneParts validates every segment against its own index and then
// expands it into the homogeneous stretches the Nr. 5.3.2 speed substitution
// needs.  Validation runs over the caller's list so error messages keep naming
// the segment the caller passed, not the part it was cut into.
func prepareSpeedZoneParts(segments []TrackSegment) ([]speedZonePart, error) {
	for si := range segments {
		err := segments[si].Validate()
		if err != nil {
			return nil, fmt.Errorf("segment[%d]: %w", si, err)
		}
	}

	return splitSegmentsForSpeedZones(segments)
}

// normativeSinDelta2 computes sin²(δ) where δ is the angle between the
// source→receiver vector and the track axis (for Gl. 8 directivity).
func normativeSinDelta2(rvX, rvY, dp, tvX, tvY, tvLen float64) float64 {
	if tvLen <= 0 {
		return 1 // degenerate segment: treat as perpendicular
	}

	cosTheta := (rvX*tvX + rvY*tvY) / (dp * tvLen)
	cosTheta = math.Max(-1, math.Min(1, cosTheta))

	return math.Max(0, 1-cosTheta*cosTheta)
}

// sourceClass is what the propagation chain computes differently for a source
// in a Rangier- oder Umschlagbahnhof than for a Strecke. Anlage 2 makes exactly
// two differences:
//
//   - c2 is C₂ of Gl. 21: 40 "für Bahnstrecken mit Schallquellenarten nach den
//     Tabellen 5 und 13", 20 "für flächenhafte Bahnanlagen mit
//     Schallquellenarten nach Tabelle 10". It enters D_z on every way past an
//     obstacle — over the top, round the sides, and on a reflected path.
//   - directivity is D_I of Gl. 8, which Nr. 3.5.1 gives the Teilstücke of
//     Streckenabschnitte and takes from yard sources: "Für Quellen in Rangier-
//     und Umschlagbahnhöfen wird nach dieser Rechenvorschrift keine
//     Richtwirkung berücksichtigt." Without it D_I, and D_Ir of a mirror source
//     (Gl. 28), is 0 dB.
//
// Everything else — Gl. 6's Teilstücke, D_Ω, A_div, A_atm, A_gr over the
// terrain, the ways round obstacles, the reflections — is the same chain.
type sourceClass struct {
	c2          float64
	directivity bool
}

var (
	// streckeClass is a Teilstück of an Eisenbahn- or Straßenbahnstrecke.
	streckeClass = sourceClass{c2: c2Strecke, directivity: true}
	// rangierClass is a source of Tabelle 10 (Beiblatt 3).
	rangierClass = sourceClass{c2: c2Rangierbahnhof, directivity: false}
)

// emissionTerms is what one point of a source emits: up to three Teilquelle
// heights above SO/FO, each with its octave spectrum — per metre for a line,
// whole for a point.
type emissionTerms struct {
	count   int
	heights [3]float64
	spectra [3]BeiblattSpectrum
}

func (t *emissionTerms) add(heightAboveSOM float64, spectrum BeiblattSpectrum) {
	t.heights[t.count], t.spectra[t.count] = heightAboveSOM, spectrum
	t.count++
}

// streckeTerms are the heights of a Strecke emission, in the fixed order
// teilquelleHeightIndices gives them.
func streckeTerms(emission *StreckeEmissionResult) emissionTerms {
	var terms emissionTerms

	for _, h := range teilquelleHeightIndices {
		if spectrum, present := emission.PerHeight[h]; present {
			terms.add(heightAboveSO[h], spectrum)
		}
	}

	return terms
}

// walkedSource is one source as the walk takes it: what it emits, how it
// propagates, and where it lies — a centerline for a line source, one point
// for a point source.
type walkedSource struct {
	terms          emissionTerms
	class          sourceClass
	geometry       []geo.Point2D
	elevationM     float64
	waterFractionW float64
	// point marks a point source (Beiblatt 3 Einzelschallquelle), walked as
	// one step; everything else is a line cut into Teilstücke.
	point bool
	// pocketFallbacks, where set, counts the searches round a pocket on the
	// walk's paths that passed pocketBudget, and pocketBudget, where set, is
	// their budget in its place (budgetOr).
	pocketFallbacks *int
	pocketBudget    int
}

// streckeWalked is a Strecke emission along a centerline.
func streckeWalked(emission *StreckeEmissionResult, centerline []geo.Point2D, elevationM, waterFractionW float64) walkedSource {
	return walkedSource{
		terms:          streckeTerms(emission),
		class:          streckeClass,
		geometry:       centerline,
		elevationM:     elevationM,
		waterFractionW: waterFractionW,
	}
}

// subsegmentContrib is the single normative propagation kernel behind every
// Schall 03 path, direct and reflected, of a Strecke and of a yard source
// alike. It returns the total linear acoustic power contribution from one
// Teilstück (or point source) to a receiver, summed over all its heights and
// octave bands (Gl. 6, 8-16; Gl. 29 and 30).
//
// The paths differ in exactly two additive dB terms:
//
//   - dRho, the cumulative absorption loss of a reflected path — Gl. 28: the
//     image source level includes D_ρ.  It is 0 for a direct path.
//   - abarBands[f], the barrier attenuation along the path (Nr. 6.5), read from
//     shielding.  A nil shielding is a scene without barriers: it contributes
//     nothing and costs no diffraction check.
//
// The sources differ in the two terms of their class: D_I, and C₂, which the
// shielding was made with.
//
// stepLen is the length of the Teilstück, l_kS of Gl. 6; a point source is
// walked with 1 m, which adds 10·lg 1 = 0 dB.
//
// waterFractionW is the fraction [0, 1] of the horizontal source–receiver path
// that crosses water bodies (Wasserflächen). It splits dp into a land portion
// and a water portion to compute Gl. 13: A_gr = A_gr,B + A_gr,W.
//
// groundOffsetM is the mean elevation of the ground along the path above the
// receiver's ground plane (Gl. 15, resolvePathGroundOffset).  It is resolved by
// the caller, once per subsegment→receiver path, because it does not depend on
// the Teilquelle height h and the loop below runs once per height.
//
// The per-band accumulation is a plain float64 sum by design.  It runs over at
// most 3 Teilquelle heights × NumBeiblattOctaveBands terms — the fixed-length
// reduction docs/policies/determinism.md §3 exempts from compensated
// summation — while the per-subsegment sum above it, whose term count grows
// with the model, uses numeric.CompensatedSum.
func subsegmentContrib(
	src *walkedSource,
	receiver ReceiverInput,
	dp, stepLen, sinDelta2, dRho, groundOffsetM float64,
	shielding *pathShielding,
) float64 {
	dI := 0.0
	if src.class.directivity {
		dI = directivityDI(sinDelta2)
	}

	log10Step := math.Log10(stepLen)

	// Gl. 13: A_gr = A_gr,B + A_gr,W
	// A_gr,B (Gl. 14) depends only on h_m and d; it is applied whenever the path
	// has a land portion.  A_gr,W (Gl. 16) uses d_w/d_p, the water share.
	dLand := (1.0 - src.waterFractionW) * dp
	dWater := src.waterFractionW * dp

	var contrib float64

	for i := range src.terms.count {
		spectrum := &src.terms.spectra[i]

		path := newPathGeometry(src.elevationM+src.terms.heights[i], receiver.TerrainZ, receiver.HeightM, dp, groundOffsetM)
		adivVal := adiv(path.SlantDistanceM)

		// Gl. 13: A_gr = A_gr,B + A_gr,W.
		// A_gr,B applies only when there is a land path (d_land > 0).
		// A_gr,W is negative and applies only when there is a water path.
		agrVal := agrW(dWater, dp)
		if dLand > 0 {
			agrVal += agrB(path.MeanHeightM, path.SlantDistanceM)
		}

		// Barrier attenuation for this height level.
		var abarBands BeiblattSpectrum

		if shielding != nil {
			var agrBands BeiblattSpectrum

			for f := range NumBeiblattOctaveBands {
				agrBands[f] = agrVal
			}

			// BarrierSegment.TopHeightM is a height above ground, so the path
			// ends go over in that same datum.
			abarBands = shielding.attenuation(path.SourceHeightM, path.ReceiverHeightM, agrBands)
		}

		for f := range NumBeiblattOctaveBands {
			aatmVal := aatm(AirAbsorptionAlpha[f], path.SlantDistanceM)
			lW := spectrum[f] + 10*log10Step
			lpF := lW + dRho + dI + path.DOmega - adivVal - aatmVal - agrVal - abarBands[f]
			contrib += math.Pow(10, 0.1*lpF)
		}
	}

	return contrib
}

// normativeSubsegmentContrib returns the total linear acoustic power
// contribution from one track subsegment step to a receiver along the
// unshielded direct path: subsegmentContrib with no reflection loss (D_ρ = 0)
// and no barriers.
//
// waterFractionW is the fraction [0, 1] of the horizontal source–receiver path
// that crosses water bodies (Wasserflächen), for Gl. 13.  groundOffsetM is the
// ground under the path, per Gl. 15.
func normativeSubsegmentContrib(
	emission *StreckeEmissionResult,
	elevationM float64,
	receiver ReceiverInput,
	dp, stepLen, sinDelta2, waterFractionW, groundOffsetM float64,
) float64 {
	src := streckeWalked(emission, nil, elevationM, waterFractionW)

	return subsegmentContrib(&src, receiver, dp, stepLen, sinDelta2, 0, groundOffsetM, nil)
}

// eachSubsegment splits every leg of a track centerline into integration steps
// of at most maxIntegrationStepM and calls visit once per step — in centerline
// order — with the step midpoint, the length it represents and the leg's axis
// vector, which Gl. 8 needs for the directivity angle δ.
//
// Degenerate legs (zero length, NaN or infinite) are skipped.  The visit order
// depends on the centerline alone, which is what lets every caller feed its
// numeric.CompensatedSum in a reproducible sequence.
//
// Once done is closed it visits no further step.  A subsegment is the finest
// unit the Anlage-2 chain owns, and on a long track with many facades one
// receiver is thousands of them, so this is where a cancelled run stops.  The
// sum the caller was feeding is then a partial one and must not become a
// level; computeNormativeReceiverLevels checks done after every walk and
// abandons the receiver instead.  A nil done never closes, so a walk that is
// not cancellable visits the same steps in the same order.
func eachSubsegment(done <-chan struct{}, centerline []geo.Point2D, visit func(pt geo.Point2D, stepLen, tvX, tvY, tvLen float64)) {
	for i := range len(centerline) - 1 {
		a := centerline[i]
		b := centerline[i+1]

		segLen := geo.Distance(a, b)
		if math.IsNaN(segLen) || math.IsInf(segLen, 0) || segLen <= 0 {
			continue
		}

		nsubs := max(int(math.Ceil(segLen/maxIntegrationStepM)), 1)
		stepLen := segLen / float64(nsubs)

		tvX := b.X - a.X
		tvY := b.Y - a.Y
		tvLen := math.Sqrt(tvX*tvX + tvY*tvY)

		for j := range nsubs {
			select {
			case <-done:
				return
			default:
			}

			frac := (float64(j) + 0.5) / float64(nsubs)
			pt := geo.Point2D{X: a.X + (b.X-a.X)*frac, Y: a.Y + (b.Y-a.Y)*frac}

			visit(pt, stepLen, tvX, tvY, tvLen)
		}
	}
}

// eachTeilstueck is eachSubsegment for any source: a line is cut into its
// Teilstücke as a track centerline is (Nr. 3.4, Gl. 6), and a point source is
// visited once, as a step of 1 m with no axis. Its level then enters Gl. 30
// unchanged, and it has no direction for D_I, which its class does not ask
// for anyway.
//
// Whether a source is a point is what it is, not how many vertices it has: a
// centerline of one vertex has no length and stays silent, as it always was.
func eachTeilstueck(done <-chan struct{}, geometry []geo.Point2D, point bool, visit func(pt geo.Point2D, stepLen, tvX, tvY, tvLen float64)) {
	if !point || len(geometry) != 1 {
		eachSubsegment(done, geometry, visit)

		return
	}

	select {
	case <-done:
		return
	default:
	}

	visit(geometry[0], 1, 0, 0, 0)
}

// directRayTerms returns the horizontal source–receiver distance d_p, clamped
// to the 1 m near-field floor, and sin²(δ) for the direct ray leaving one
// subsegment midpoint.
func directRayTerms(receiver ReceiverInput, pt geo.Point2D, tvX, tvY, tvLen float64) (float64, float64) {
	rvX := receiver.Point.X - pt.X
	rvY := receiver.Point.Y - pt.Y
	dp := math.Sqrt(rvX*rvX + rvY*rvY)

	if dp < 1 {
		dp = 1
	}

	return dp, normativeSinDelta2(rvX, rvY, dp, tvX, tvY, tvLen)
}

// lineSourceLevel converts an accumulated linear acoustic power to a level in
// dB, mapping "collected no energy at all" to -Inf.
func lineSourceLevel(total float64) float64 {
	if total <= 0 {
		return math.Inf(-1)
	}

	return 10 * math.Log10(total)
}

// normativeLineSourceLpAeq integrates a source along its geometry and returns
// the A-weighted equivalent continuous level L_pAeq at the receiver per the
// normative propagation chain (Gl. 6, 8-16), on the unshielded direct path.
//
// dtm is the terrain model the run computes over, or nil; it is sampled once
// per subsegment for Gl. 15's ground term.  done stops the walk; see
// eachSubsegment.
func normativeLineSourceLpAeq(
	src *walkedSource,
	receiver ReceiverInput,
	dtm terrain.Model,
	done <-chan struct{},
) float64 {
	var total numeric.CompensatedSum

	eachTeilstueck(done, src.geometry, src.point, func(pt geo.Point2D, stepLen, tvX, tvY, tvLen float64) {
		dp, sd2 := directRayTerms(receiver, pt, tvX, tvY, tvLen)
		groundOffsetM := resolvePathGroundOffset(dtm, pt, receiver)
		total.Add(subsegmentContrib(src, receiver, dp, stepLen, sd2, 0, groundOffsetM, nil))
	})

	return lineSourceLevel(total.Sum())
}

// ComputeNormativeReceiverLevels computes L_pAeq and L_r for one receiver over
// all TrackSegments on the free-field path: no walls, no barriers, no terrain.
//
// K_S = 0 dB (Schienenbonus abolished since 2015 for Eisenbahnen), as for every
// other entry point here.
func ComputeNormativeReceiverLevels(
	receiver ReceiverInput,
	segments []TrackSegment,
) (NormativeReceiverLevels, error) {
	return ComputeNormativeReceiverLevelsForScene(receiver, NormativeScene{Segments: segments})
}

// normativeLineSourceLpAeqWithBarriers integrates a source along its geometry
// with barrier attenuation on each subsegment's direct path.
func normativeLineSourceLpAeqWithBarriers(
	src *walkedSource,
	receiver ReceiverInput,
	barriers []BarrierSegment,
	dtm terrain.Model,
	done <-chan struct{},
) float64 {
	if len(barriers) == 0 {
		return normativeLineSourceLpAeq(src, receiver, dtm, done)
	}

	shielding := newClassPathShielding(barriers, src.class)
	shielding.pocketFallbacks, shielding.pocketBudget, shielding.done = src.pocketFallbacks, src.pocketBudget, done

	var total numeric.CompensatedSum

	eachTeilstueck(done, src.geometry, src.point, func(pt geo.Point2D, stepLen, tvX, tvY, tvLen float64) {
		dp, sd2 := directRayTerms(receiver, pt, tvX, tvY, tvLen)
		groundOffsetM := resolvePathGroundOffset(dtm, pt, receiver)

		shielding.direct(pt, receiver.Point)
		total.Add(subsegmentContrib(src, receiver, dp, stepLen, sd2, 0, groundOffsetM, shielding))
	})

	return lineSourceLevel(total.Sum())
}

// addDirectWithBarriersAndReflected computes the direct contribution of a
// source with barrier attenuation plus its reflected contributions, and adds
// the linear power to *sum.
func addDirectWithBarriersAndReflected(
	src *walkedSource,
	receiver ReceiverInput,
	walls []ReflectingWall,
	barriers []BarrierSegment,
	dtm terrain.Model,
	done <-chan struct{},
	sum *numeric.CompensatedSum,
) {
	lp := normativeLineSourceLpAeqWithBarriers(src, receiver, barriers, dtm, done)
	if !math.IsInf(lp, -1) {
		sum.Add(math.Pow(10, 0.1*lp))
	}

	// Reflected paths (walls) with barrier attenuation on reflected paths.
	if len(walls) == 0 {
		return
	}

	reflLp := reflectedLineSourceLpAeqWithBarriers(src, receiver, walls, barriers, dtm, done)
	if !math.IsInf(reflLp, -1) {
		sum.Add(math.Pow(10, 0.1*reflLp))
	}
}

// NormativeScene is everything the Anlage-2 chain computes over, beyond the
// receiver itself: the track segments and the sources of Rangier- und
// Umschlagbahnhöfe that emit, the walls that reflect, the barrier panels that
// shield, and the ground it all stands on.
//
// It exists so that the ground can reach the propagation kernel at all.  The
// four older entry points take positional arguments and are called from about
// forty places, so growing each of them a terrain parameter would have been a
// change to every call site to say "no terrain" — and would have had to be made
// again for the next scene-wide input.  They are now thin wrappers that build a
// NormativeScene with no Terrain, which is exactly the flat-ground case they
// already computed.
//
// Terrain is optional and may be nil.  It is the imported DTM, in the CRS the
// run computes in; where it is absent, or does not reach a path, the ground
// falls back to the receiver's own plane (resolvePathGroundOffset).  It carries
// the ground under the yard sources as it does under the tracks.
//
// A scene needs a track segment or a yard source; it may have both, and their
// shares stay apart for Gl. 35 and Gl. 36 (NormativeReceiverLevels).
type NormativeScene struct {
	// Segments are the tracks: the Strecken, and the movement tracks of
	// Rangier- und Umschlagbahnhöfe (TrackSegment.Rangier), whose walks add to
	// the Rangier share.
	Segments []TrackSegment
	// RangierSources are the other sources of Rangier- und Umschlagbahnhöfe:
	// the Beiblatt 3 sources (rangier.go) and Abdrücken (Tabelle 10 row 5,
	// rangier_movement.go), summed by Gl. 30.
	RangierSources []RangierSource
	Walls          []ReflectingWall
	Barriers       []BarrierSegment
	Terrain        terrain.Model

	// pocketFallbacks, where set, counts the searches round a pocket that
	// passed pocketBudget on the receiver walked (walkNormativeReceiver).
	pocketFallbacks *int
	// pocketBudget, where set, is the budget of those searches in place of
	// the constant (budgetOr). Only tests set it.
	pocketBudget int
}

// ComputeNormativeReceiverLevelsForScene computes L_pAeq and L_r for one
// receiver over a whole scene: direct paths, reflected paths (walls), barrier
// diffraction (barriers) and the ground beneath all of them (Gl. 15).
//
// It is the single normative propagation entry point; every other one in this
// file delegates to it or, for a list of receivers, to
// ComputeNormativeReceiverOutputsForSceneProgress. These two, and the
// estimate's kernel (newNormativeKernel), are where the scene is finished,
// once: low noise walls are lowered as Nr. 6.5 has it (withLowNoiseWalls).
// Nothing below them does it again.
func ComputeNormativeReceiverLevelsForScene(
	receiver ReceiverInput,
	scene NormativeScene,
) (NormativeReceiverLevels, error) {
	return computeNormativeReceiverLevels(context.Background(), receiver, scene.withLowNoiseWalls())
}

// computeNormativeReceiverLevels is ComputeNormativeReceiverLevelsForScene
// under a context, checked inside the receiver: after every line-source walk,
// and at every subsegment of it (eachSubsegment).
//
// # Why inside a receiver and not only between receivers
//
// One receiver over a large scene — a long line, many train types, many
// facades to search for reflections — is seconds to minutes of CPU, and a
// check only between receivers left a cancelled run computing all of it.
// `aconiq serve` gives an interrupted run a grace period to record its own
// stop and kills it after that, so the run then read as killed, not stopped.
//
// # Why it cannot move a level
//
// The check is a non-blocking receive on ctx.Done() and reads nothing the walk
// computes. It either lets the next subsegment run exactly as before, or
// abandons the receiver, in which case no level is produced at all: a walk
// stopped part-way has fed daySum or nightSum a partial sum, and the check
// after that walk returns before either becomes a level. A context that can
// never be cancelled has a nil Done(), so the select is free and the walk is
// the same floating-point operations in the same order.
func computeNormativeReceiverLevels(
	ctx context.Context,
	receiver ReceiverInput,
	scene NormativeScene,
) (NormativeReceiverLevels, error) {
	sums, err := walkNormativeReceiver(ctx, receiver, scene)
	if err != nil {
		return NormativeReceiverLevels{}, err
	}

	return sums.levels(), nil
}

// receiverSums are one receiver's running sums of linear acoustic power, the
// Strecke's (Gl. 29) and the yard sources' (Gl. 30) apart, because Gl. 35 and
// Gl. 36 put K_S on the Strecke share only.
type receiverSums struct {
	strecke periodSums
	rangier periodSums

	// pocketFallbacks counts the searches round a pocket on the receiver's
	// paths that passed pocketBudget.
	pocketFallbacks int
}

// share is the sums a track's walks add to: the Rangier share for a yard
// movement track (Tabelle 10 rows 2 and 3), the Strecke share otherwise.
func (s *receiverSums) share(segment *TrackSegment) *periodSums {
	if segment.Rangier {
		return &s.rangier
	}

	return &s.strecke
}

// levels turns the sums into the receiver's levels: each share's L_pAeq, and
// the totals of Gl. 35 and Gl. 36.
//
// A period without yard energy keeps the Strecke's computation as it was,
// L_r = L_pAeq + K_S (Gl. 33), so a scene without yard sources computes the
// same floating-point operations in the same order. One without Strecke energy
// is the yard share alone, which is what Gl. 35 comes to without its second
// term. Only where both carry energy does Gl. 35 add them.
func (s *receiverSums) levels() NormativeReceiverLevels {
	levels := NormativeReceiverLevels{
		LpAeqDayStrecke:   lineSourceLevel(s.strecke[periodDay].Sum()),
		LpAeqNightStrecke: lineSourceLevel(s.strecke[periodNight].Sum()),
		LpAeqDayRangier:   lineSourceLevel(s.rangier[periodDay].Sum()),
		LpAeqNightRangier: lineSourceLevel(s.rangier[periodNight].Sum()),

		PocketBudgetFallbacks: s.pocketFallbacks,
	}

	lrDay, lrNight := ComputeCombinedBeurteilungspegel(
		levels.LpAeqDayRangier, levels.LpAeqNightRangier, levels.LpAeqDayStrecke, levels.LpAeqNightStrecke,
	)

	levels.LpAeqDay, levels.LrDay = combineShares(levels.LpAeqDayRangier, levels.LpAeqDayStrecke, lrDay)
	levels.LpAeqNight, levels.LrNight = combineShares(levels.LpAeqNightRangier, levels.LpAeqNightStrecke, lrNight)

	return levels
}

// combineShares is the total L_pAeq and L_r of one period from the yard share
// lR, the Strecke share lS and Gl. 35/36's L_r of the two, gl35. With K_S = 0
// the total L_pAeq is the same energetic sum as L_r.
func combineShares(lR, lS, gl35 float64) (float64, float64) {
	const ks = kSStrecke

	switch {
	case math.IsInf(lR, -1):
		return lS, beurteilungspegel(lS, ks)
	case math.IsInf(lS, -1):
		return lR, lR
	default:
		return gl35, gl35
	}
}

// walkNormativeReceiver is the walk behind computeNormativeReceiverLevels: it
// validates the receiver and the scene, splits the segments into speed-zone
// parts, puts a linked receiver that stands a little way behind its facade on
// it, takes the receiver's own facade out of the scene, and runs one
// line-source walk per (part, operation, period), day and night interleaved
// per operation, into one compensated sum per period; then one walk per (yard
// source, period), in source order, into the yard's sums. It returns the sums,
// which computeNormativeReceiverLevels turns into levels.
//
// These preparations are repeated for every receiver; the estimate's probe
// times them as the receiver's one-off cost (normativeWalker.Begin), and its
// units are the walks (addNormativeWalk, addRangierWalk), in this order.
func walkNormativeReceiver(ctx context.Context, receiver ReceiverInput, scene NormativeScene) (receiverSums, error) {
	done := ctx.Done()

	var sums receiverSums

	err := validateNormativeReceiverScene(receiver, scene)
	if err != nil {
		return sums, err
	}

	parts, err := prepareSpeedZoneParts(scene.Segments)
	if err != nil {
		return sums, err
	}

	receiver = scene.onOwnFacade(receiver)
	scene = scene.forReceiver(receiver)
	scene.pocketFallbacks = &sums.pocketFallbacks

	for _, part := range parts {
		share := sums.share(&part.segment)

		for _, op := range part.segment.Operations {
			for _, period := range [2]normativePeriod{periodDay, periodNight} {
				err = addNormativeWalk(part, op, period, receiver, scene, done, &share[period])
				if err != nil {
					return sums, err
				}

				err = stopped(ctx, done)
				if err != nil {
					return sums, err
				}
			}
		}
	}

	for i := range scene.RangierSources {
		for _, period := range [2]normativePeriod{periodDay, periodNight} {
			addRangierWalk(&scene.RangierSources[i], period, receiver, scene, done, &sums.rangier[period])

			err = stopped(ctx, done)
			if err != nil {
				return sums, err
			}
		}
	}

	return sums, nil
}

// normativePeriod is the planning period a line-source walk is run for. It
// indexes periodSums.
type normativePeriod int

const (
	periodDay normativePeriod = iota
	periodNight
)

// periodSums are a normative walk's two running sums of linear acoustic
// power, indexed by normativePeriod.
type periodSums [2]numeric.CompensatedSum

// normativeEmission is the Strecke emission of one operation on one
// speed-zone part for one period, refused in the walk's words.
func normativeEmission(part speedZonePart, op TrainOperation, period normativePeriod) (*StreckeEmissionResult, error) {
	trainsPerHour, name := op.TrainsPerHourDay, "day"
	if period == periodNight {
		trainsPerHour, name = op.TrainsPerHourNight, "night"
	}

	emission, err := ComputeStreckeEmission(buildVehicleInputs(part, op, trainsPerHour))
	if err != nil {
		return nil, fmt.Errorf("segment %q %s emission: %w", part.segment.ID, name, err)
	}

	return emission, nil
}

// addNormativeWalk is one line-source walk of the normative chain: the
// emission of one operation on one speed-zone part for one period, propagated
// to the receiver along the direct path and every reflected one, and added to
// *sum. It is the walk's unit of work, and the estimate's: both call it. A yard
// movement track walks as a source of Tabelle 10, into the sum of the Rangier
// share its caller passes (receiverSums.share).
func addNormativeWalk(
	part speedZonePart,
	op TrainOperation,
	period normativePeriod,
	receiver ReceiverInput,
	scene NormativeScene,
	done <-chan struct{},
	sum *numeric.CompensatedSum,
) error {
	emission, err := normativeEmission(part, op, period)
	if err != nil {
		return err
	}

	src := streckeWalked(emission, part.segment.TrackCenterline, part.segment.ElevationM, part.segment.WaterBodyFractionW)
	if part.segment.Rangier {
		// A source of Tabelle 10: no D_I (Nr. 3.5.1) and C₂ = 20 (Gl. 21).
		src.class = rangierClass
	}

	src.pocketFallbacks, src.pocketBudget = scene.pocketFallbacks, scene.pocketBudget
	addDirectWithBarriersAndReflected(&src, receiver, scene.Walls, scene.Barriers, scene.Terrain, done, sum)

	return nil
}

// addRangierWalk is one walk of a yard source: its Gl. 3/4 emission for one
// period, propagated to the receiver along the direct path and every reflected
// one as a Strecke is, with C₂ = 20 and no D_I, and added to *sum. A period
// without events adds nothing. The source has been validated.
func addRangierWalk(
	source *RangierSource,
	period normativePeriod,
	receiver ReceiverInput,
	scene NormativeScene,
	done <-chan struct{},
	sum *numeric.CompensatedSum,
) {
	spectrum, emits := rangierPeriodSoundPower(source, period)
	if !emits {
		return
	}

	src := rangierWalked(source, spectrum)
	src.pocketFallbacks, src.pocketBudget = scene.pocketFallbacks, scene.pocketBudget
	addDirectWithBarriersAndReflected(&src, receiver, scene.Walls, scene.Barriers, scene.Terrain, done, sum)
}

// validateNormativeReceiverScene refuses a receiver or a scene the Anlage-2
// chain cannot compute over, before any of it is walked.
func validateNormativeReceiverScene(receiver ReceiverInput, scene NormativeScene) error {
	err := requireSources(scene)
	if err != nil {
		return err
	}

	err = receiver.Validate()
	if err != nil {
		return err
	}

	for i, s := range scene.RangierSources {
		sourceErr := s.Validate()
		if sourceErr != nil {
			return fmt.Errorf("rangier_source[%d]: %w", i, sourceErr)
		}
	}

	for i, w := range scene.Walls {
		wallErr := w.Validate()
		if wallErr != nil {
			return fmt.Errorf("wall[%d]: %w", i, wallErr)
		}
	}

	for i, b := range scene.Barriers {
		barrierErr := b.Validate()
		if barrierErr != nil {
			return fmt.Errorf("barrier[%d]: %w", i, barrierErr)
		}
	}

	return nil
}

// stopped is the cancellation check of a walk inside one receiver: ctx's error
// once done is closed, nil otherwise, without blocking. It reads no number.
func stopped(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return fmt.Errorf("%w", ctx.Err())
	default:
		return nil
	}
}

// ComputeNormativeReceiverLevelsWithWalls computes L_pAeq and L_r including
// reflected path contributions from the given walls, over flat ground.
func ComputeNormativeReceiverLevelsWithWalls(
	receiver ReceiverInput,
	segments []TrackSegment,
	walls []ReflectingWall,
) (NormativeReceiverLevels, error) {
	return ComputeNormativeReceiverLevelsForScene(receiver, NormativeScene{Segments: segments, Walls: walls})
}

// ComputeNormativeReceiverLevelsWithScene computes L_pAeq and L_r including
// both reflected paths (walls) and barrier diffraction (barriers), over flat
// ground.  Pass a NormativeScene to ComputeNormativeReceiverLevelsForScene to
// put the path on real terrain.
func ComputeNormativeReceiverLevelsWithScene(
	receiver ReceiverInput,
	segments []TrackSegment,
	walls []ReflectingWall,
	barriers []BarrierSegment,
) (NormativeReceiverLevels, error) {
	return ComputeNormativeReceiverLevelsForScene(receiver, NormativeScene{
		Segments: segments,
		Walls:    walls,
		Barriers: barriers,
	})
}

// ReceiverOutput stores one computed receiver record.
type ReceiverOutput struct {
	Receiver   geo.PointReceiver
	Indicators ReceiverIndicators
	// Normative is the normative chain's levels with their Strecke and yard
	// shares, unrounded and -Inf where a share is silent; nil on the preview
	// chain. Indicators is what is persisted.
	Normative *NormativeReceiverLevels `json:"-"`
}

// ComputeReceiverOutputs computes indicators for all receivers in order.
func ComputeReceiverOutputs(receivers []geo.PointReceiver, sources []RailSource, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsContext(context.Background(), receivers, sources, cfg)
}

// ComputeReceiverOutputsContext is ComputeReceiverOutputs under a context: once
// ctx is done it stops before the next receiver and returns ctx.Err().
func ComputeReceiverOutputsContext(ctx context.Context, receivers []geo.PointReceiver, sources []RailSource, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsWithDataPackContext(ctx, receivers, sources, cfg, BuiltinDataPack())
}

// ComputeReceiverOutputsWithDataPack computes indicators using an explicit
// preview or external Schall 03 data pack.
func ComputeReceiverOutputsWithDataPack(receivers []geo.PointReceiver, sources []RailSource, cfg PropagationConfig, pack DataPack) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsWithDataPackContext(context.Background(), receivers, sources, cfg, pack)
}

// ComputeReceiverOutputsWithDataPackContext is ComputeReceiverOutputsWithDataPack
// under a context: once ctx is done it stops before the next source, inside
// the receiver it is computing, and returns ctx.Err().
func ComputeReceiverOutputsWithDataPackContext(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RailSource,
	cfg PropagationConfig,
	pack DataPack,
) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsWithDataPackProgress(ctx, receivers, sources, cfg, pack, 1, nil)
}

// ComputeReceiverOutputsWithDataPackProgress is
// ComputeReceiverOutputsWithDataPackContext that also reports (receivers done,
// receivers in total) after each receiver, the shape road.ProgressFunc
// documents. A nil progress reports nothing. The report is read by nothing in
// the walk, so it cannot move a level.
//
// workers is how many goroutines walk the receivers. Every receiver is computed
// on its own from inputs the walk only reads, so the outputs, and the error of a
// walk that fails, are the same for any number of them (workpool.Walk).
func ComputeReceiverOutputsWithDataPackProgress(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RailSource,
	cfg PropagationConfig,
	pack DataPack,
	workers int,
	progress func(done, total int),
) ([]ReceiverOutput, error) {
	if err := requireReceivers(len(receivers)); err != nil {
		return nil, err
	}

	return walkReceivers(len(receivers), workers, progress, func(index int) (ReceiverOutput, error) {
		receiver := receivers[index]

		err := ctx.Err()
		if err != nil {
			return ReceiverOutput{}, fmt.Errorf("receiver %q: %w", receiver.ID, err)
		}

		err = validatePreviewReceiver(receiver)
		if err != nil {
			return ReceiverOutput{}, err
		}

		levels, err := computeReceiverPeriodLevels(ctx, receiver.Point, sources, cfg, pack)
		if err != nil {
			return ReceiverOutput{}, err
		}

		return ReceiverOutput{
			Receiver:   receiver,
			Indicators: levels.ToReceiverIndicators(),
		}, nil
	})
}

// walkReceivers is both chains' walk: compute for every receiver, over workers
// goroutines, in receiver order.
func walkReceivers(
	total, workers int,
	progress func(done, total int),
	compute workpool.Func[ReceiverOutput],
) ([]ReceiverOutput, error) {
	outputs, err := workpool.Walk(total, workers, func() workpool.Func[ReceiverOutput] { return compute }, progress)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	return outputs, nil
}

// requireReceivers is both runs' refusal of an empty receiver list.
func requireReceivers(count int) error {
	if count == 0 {
		return acoustics.ErrNoReceivers
	}

	return nil
}

// checkNormativeInputs is the normative run's refusal of an empty receiver
// list or a scene without a source, made before any receiver is walked.
func checkNormativeInputs(receivers int, scene NormativeScene) error {
	err := requireReceivers(receivers)
	if err != nil {
		return err
	}

	return requireSources(scene)
}

// requireSources refuses a scene with nothing in it that emits: neither a
// track segment nor a yard source.
func requireSources(scene NormativeScene) error {
	if len(scene.Segments) == 0 && len(scene.RangierSources) == 0 {
		return domainerrors.Mark(errors.New("at least one TrackSegment or RangierSource is required"), acoustics.ErrNoSources)
	}

	return nil
}

// validatePreviewReceiver is the preview run's check of one receiver record,
// made before the receiver is walked.
func validatePreviewReceiver(receiver geo.PointReceiver) error {
	err := acoustics.CheckReceiver(receiver)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	return nil
}

// ComputeNormativeReceiverOutputsForScene runs the normative Anlage-2 chain for every
// receiver in order and returns the same ReceiverOutput shape the preview
// data-pack path produces, so both paths share one persistence layer.
//
// A receiver that collects no acoustic energy at all — every segment silent
// for that planning period — yields math.Inf(-1) from the level chain.  That
// value cannot be marshalled to JSON, so it is mapped to the silenceDB
// sentinel the rest of the tree already uses for "no contribution".
//
// Receivers arrive as ReceiverInput rather than geo.PointReceiver because each
// one carries the elevation of the ground it stands on, which geo has no field
// for and which every vertical propagation term is measured from.
func ComputeNormativeReceiverOutputsForScene(
	receivers []ReceiverInput,
	scene NormativeScene,
) ([]ReceiverOutput, error) {
	return ComputeNormativeReceiverOutputsForSceneContext(context.Background(), receivers, scene)
}

// ComputeNormativeReceiverOutputsForSceneContext is
// ComputeNormativeReceiverOutputsForScene under a context: once ctx is done it
// stops at the next subsegment, inside the receiver it is computing, and
// returns ctx.Err(). See computeNormativeReceiverLevels.
func ComputeNormativeReceiverOutputsForSceneContext(
	ctx context.Context,
	receivers []ReceiverInput,
	scene NormativeScene,
) ([]ReceiverOutput, error) {
	return ComputeNormativeReceiverOutputsForSceneProgress(ctx, receivers, scene, 1, nil)
}

// ComputeNormativeReceiverOutputsForSceneProgress is
// ComputeNormativeReceiverOutputsForSceneContext that also reports (receivers
// done, receivers in total) after each receiver, the shape road.ProgressFunc
// documents. A nil progress reports nothing. The report is read by nothing in
// the walk, so it cannot move a level.
//
// workers is how many goroutines walk the receivers. Every receiver is computed
// on its own from inputs the walk only reads, so the outputs, and the error of a
// walk that fails, are the same for any number of them (workpool.Walk).
func ComputeNormativeReceiverOutputsForSceneProgress(
	ctx context.Context,
	receivers []ReceiverInput,
	scene NormativeScene,
	workers int,
	progress func(done, total int),
) ([]ReceiverOutput, error) {
	if err := checkNormativeInputs(len(receivers), scene); err != nil {
		return nil, err
	}

	// Once for all receivers; see ComputeNormativeReceiverLevelsForScene.
	scene = scene.withLowNoiseWalls()

	// The shares are written only where the scene computes a yard, so that a
	// Strecke-only run's outputs keep their bytes.
	rangier := scene.HasRangier()

	return walkReceivers(len(receivers), workers, progress, func(index int) (ReceiverOutput, error) {
		receiver := receivers[index]

		err := ctx.Err()
		if err != nil {
			return ReceiverOutput{}, fmt.Errorf("receiver %q: %w", receiver.ID, err)
		}

		levels, err := computeNormativeReceiverLevels(ctx, receiver, scene)
		if err != nil {
			return ReceiverOutput{}, fmt.Errorf("receiver %q: %w", receiver.ID, err)
		}

		indicators := ReceiverIndicators{
			LrDay:   finiteOrSilence(levels.LrDay),
			LrNight: finiteOrSilence(levels.LrNight),
		}
		if rangier {
			indicators.Shares = shareIndicators(levels)
		}

		return ReceiverOutput{
			Receiver:   geo.PointReceiver{ID: receiver.ID, Point: receiver.Point, HeightM: receiver.HeightM},
			Indicators: indicators,
			Normative:  &levels,
		}, nil
	})
}

// ComputeNormativeReceiverOutputs is ComputeNormativeReceiverOutputsForScene
// over a scene with no terrain: every path is measured against the flat ground
// plane each receiver carries.
func ComputeNormativeReceiverOutputs(
	receivers []ReceiverInput,
	segments []TrackSegment,
	walls []ReflectingWall,
	barriers []BarrierSegment,
) ([]ReceiverOutput, error) {
	return ComputeNormativeReceiverOutputsForScene(receivers, NormativeScene{
		Segments: segments,
		Walls:    walls,
		Barriers: barriers,
	})
}

// finiteOrSilence replaces a -Inf level with the silenceDB sentinel.
func finiteOrSilence(level float64) float64 {
	if math.IsInf(level, -1) {
		return silenceDB
	}

	return level
}
