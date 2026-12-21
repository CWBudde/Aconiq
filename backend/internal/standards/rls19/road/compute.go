package road

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/acoustics"
	"github.com/aconiq/backend/internal/geo"
)

// ReceiverOutput stores one computed receiver record.
type ReceiverOutput struct {
	Receiver   geo.PointReceiver
	Indicators ReceiverIndicators
}

// Scene is the receiver-independent half of an RLS-19 road calculation: every
// source already validated, its emission computed and its line already split
// into Teilstücke, plus the barrier and reflector sets the buildings have been
// folded into.
//
// Nothing in it reads the receiver. Deriving it once and walking a grid over it
// is therefore not an approximation of the per-receiver path — it is the same
// arithmetic, done once instead of once per receiver. The saving is not
// marginal: SplitLineIntoSegments is O(segments × vertices), because
// interpolateAlongPolyline walks the polyline from vertex 0 again for every
// segment it places, so a 10 000-point grid used to re-split every road 10 000
// times before computing a single level.
//
// A Scene also owns the spatial indices over those two sets. An index belongs
// here for the same reason the Teilstücke do: it is derived from the model and
// not from the receiver, so building it per receiver would recreate the cost
// it exists to remove. It is immutable once prepared; the mutable half of a
// query lives in pathScratch, one per receiver walk.
type Scene struct {
	sources    []preparedSource
	barriers   []Barrier      // explicit barriers plus the ones the buildings imply
	reflectors reflectorField // likewise, already flattened into walls and indexed

	// barrierGrid answers which barriers a source→receiver ray can reach. It
	// is nil when the model has no barrier or when one of them has no usable
	// bounding box, and a nil index means "test them all" — the walk the code
	// did before the index existed.
	barrierGrid *geo.BBoxGrid

	// barrierEdges is barriers' plan-view edges laid out for the ray test,
	// so that a ray reads each edge's direction instead of recomputing it.
	barrierEdges *geo.RayEdges

	// sourcesPrepare is how long prepareSources took for this scene, on the
	// wall clock. Nothing in the walk reads it. The estimate does: a run in
	// the other segment_length_mode prepares everything else the same and
	// its sources differently, so this is the part of a scene's preparation
	// that the alternative it prices swaps out (see alternativePrepare).
	sourcesPrepare time.Duration
}

// preparedSource is one road source reduced to what the propagation walk reads
// from it: its Teilstücke and, per Teilstück, the sound power level the path
// starts from.
//
// baseDayDB and baseNightDB are parallel to segments — index i belongs to
// segment i — and hold L_m,E + 10·lg(l_i/l_0) (RLS-19 Eq. 10). Both halves are
// receiver-independent: SplitLineIntoSegments fixes l_i here, and ComputeEmission
// fixes L_m,E here, so the length weight is the same number for every one of a
// grid's receivers. Computing it in the walk meant 10 000 receivers × 2 000
// Teilstücke math.Log10 calls for 2 000 distinct arguments.
//
// Holding the *sum* rather than the weight alone also removes the second of the
// two places the walk used to add it: the direct contribution and the mirrored
// one both start from this value.
//
// It is bit-for-bit what the walk computed. Go evaluates `a + b - c`
// left-to-right as `(a + b) - c`, so lifting `a + b` out keeps the same
// association and the same two roundings; and the lifted expression is written
// in the same shape it had in the walk — `10 * math.Log10(…)` into a variable,
// then added — so an architecture that contracts a multiply-add contracts the
// same one it contracted before.
//
// The field sits here and not on the exported Segment: it is a function of the
// source's emission as much as of the segment's length, and Segment is pure
// geometry that callers outside this package build and read.
type preparedSource struct {
	segments    []Segment
	baseDayDB   []float64
	baseNightDB []float64

	// line and coarser are the distance-scaled Teilstück ladder, and are set
	// only when PropagationConfig.SegmentLengthMode asks for one. In fixed
	// mode coarser is nil, levelFor returns the three fields above without
	// measuring anything, and line is left nil rather than retaining the
	// offset centreline the split has finished with.
	//
	// The fields above stay the ladder's rung zero, so everything that reads
	// a prepared source without knowing about rungs — the
	// refusals, the tests — keeps reading the finest split, which is the one
	// the user asked for.
	line    []geo.Point2D
	coarser []sourceLevel
}

// PrepareScene derives the receiver-independent state of a calculation.
//
// It makes the refusals the per-receiver path used to make on its first
// iteration — an invalid configuration, a model with nothing in it that makes
// sound, an invalid source — and makes them in that order.
func PrepareScene(sources []RoadSource, barriers []Barrier, cfg PropagationConfig) (*Scene, error) {
	err := cfg.Validate()
	if err != nil {
		return nil, err
	}

	return prepareScene(sources, barriers, cfg)
}

// prepareScene is PrepareScene without the configuration check, for the callers
// that have already made it against the per-receiver configuration. Only
// what forReceiver sets differs between that configuration and this one, and
// nothing below reads it.
func prepareScene(sources []RoadSource, barriers []Barrier, cfg PropagationConfig) (*Scene, error) {
	if len(sources) == 0 && len(cfg.ParkingSources) == 0 {
		return nil, errors.New("at least one road source or parking source is required")
	}

	effectiveBarriers := buildingBarriers(barriers, cfg.Buildings)

	prepared, sourcesPrepare, err := prepareSourcesTimed(sources, cfg)
	if err != nil {
		return nil, err
	}

	reflectors := newReflectorField(buildingReflectors(cfg.Reflectors, cfg.Buildings))

	return &Scene{
		sources:        prepared,
		barriers:       effectiveBarriers,
		reflectors:     reflectors,
		barrierGrid:    newBarrierGrid(effectiveBarriers),
		barrierEdges:   geo.NewRayEdges(effectiveBarriers, barrierPolyline),
		sourcesPrepare: sourcesPrepare,
	}, nil
}

// prepareSourcesTimed is prepareSources and the wall-clock time it took.
func prepareSourcesTimed(sources []RoadSource, cfg PropagationConfig) ([]preparedSource, time.Duration, error) {
	startedAt := time.Now()

	prepared, err := prepareSources(sources, cfg)

	return prepared, time.Since(startedAt), err
}

// prepareSources prepares every source in the order given. It is the only
// part of a Scene that reads SegmentLengthMode; the barrier and reflector sets
// and their indices do not depend on it.
func prepareSources(sources []RoadSource, cfg PropagationConfig) ([]preparedSource, error) {
	out := make([]preparedSource, 0, len(sources))

	for _, source := range sources {
		prepared, err := prepareSource(source, cfg)
		if err != nil {
			return nil, err
		}

		// A source that yields no Teilstück contributes nothing. The
		// per-receiver path dropped it without a word and so does this.
		if len(prepared.segments) == 0 {
			continue
		}

		out = append(out, prepared)
	}

	return out, nil
}

// prepareSource validates one source, computes its emission and splits its
// source line into Teilstücke. A prepared source with no segments is a source
// whose geometry is degenerate; that is not an error, it is silence.
func prepareSource(source RoadSource, cfg PropagationConfig) (preparedSource, error) {
	err := source.Validate()
	if err != nil {
		return preparedSource{}, err
	}

	emission, err := ComputeEmission(source)
	if err != nil {
		return preparedSource{}, err
	}

	// Prepare per-vertex elevations: use CenterlineElevations if provided,
	// otherwise fill from the uniform ElevationM field.
	elevations := source.CenterlineElevations
	if len(elevations) != len(source.Centerline) {
		elevations = make([]float64, len(source.Centerline))
		for i := range elevations {
			elevations[i] = source.ElevationM
		}
	}

	sourceLine := source.EffectiveCenterline()

	// Split the source line into sub-segments (Teilstueckverfahren), and with
	// them the length weighting (RLS-19 Eq. 10): the sub-segment sound power
	// level is the length-related emission level L_m,E [dB(A)/m] plus
	// 10·lg(l_i / l_0) with the reference length l_0 = 1 m. L_m,E is already
	// per-metre (emission.go converts veh/h ÷ km/h to veh/m via the −30 dB
	// term), so the weight must NOT be normalised by the total road length:
	// doing so would make the whole road radiate the power of a single 1 m
	// long section.
	finest, ok := newSourceLevel(sourceLine, elevations, emission, cfg.SegmentLengthM)
	if !ok {
		return preparedSource{}, nil
	}

	if polylineLength(sourceLine) <= 0 {
		return preparedSource{}, nil
	}

	prepared := preparedSource{
		segments:    finest.segments,
		baseDayDB:   finest.baseDayDB,
		baseNightDB: finest.baseNightDB,
	}

	if cfg.SegmentLengthMode.resolved() == SegmentLengthDistanceScaled {
		prepared.line = sourceLine
		prepared.coarser = buildCoarserLevels(sourceLine, elevations, emission, finest, cfg.SegmentLengthM)
	}

	return prepared, nil
}

// ValidateReceivers makes computeReceivers' per-receiver refusals over the
// whole list, in input order, and returns the first.
//
// A parallel driver needs this because its chunks refuse concurrently. The
// sequential walk checks and computes one receiver at a time, so it always
// reports the lowest-index bad receiver; a pool can have a high-index chunk
// fail, cancel its siblings, and report that refusal while a lower-index
// chunk was skipped before it reached its own bad receiver. Then the sentence
// a user reads depends on which goroutine got there first, which is precisely
// what the sequential-refusal contract promises it does not.
//
// Running these checks up front removes the ambiguity rather than papering
// over it. Every receiver-shaped refusal is found here, in order, before any
// chunk exists. What remains reachable inside the walk is receiver-
// *independent* — appendParkingContributions refuses a parking source, and
// ComputeParkingEmission reads only the source — so every chunk would produce
// that same sentence and it no longer matters which one reports it.
//
// It duplicates the checks in computeReceivers rather than replacing them.
// The sequential walk is the reference the parallel driver is tested against,
// and a reference that called out to its challenger for its own refusals
// would not be one.
func ValidateReceivers(receivers []geo.PointReceiver, cfg PropagationConfig) error {
	for _, receiver := range receivers {
		if receiver.ID == "" {
			return errors.New("receiver id is required")
		}

		if !receiver.Point.IsFinite() {
			return fmt.Errorf("receiver %q coordinates are not finite", receiver.ID)
		}

		receiverCfg := cfg.forReceiver(receiver)

		if err := receiverCfg.Validate(); err != nil {
			return fmt.Errorf("%w", err)
		}
	}

	return nil
}

// PrepareSceneFor derives the receiver-independent half once, keeping
// ComputeReceiverOutputs' order of refusals.
//
// That order is load-bearing and not obvious. ComputeReceiverOutputs prepares
// the scene *lazily*, on the first receiver that has cleared its own checks, so
// a model that is wrong in both ways at once — a receiver with no ID and a
// source with no ID — reports the receiver. Preparing eagerly, which is exactly
// what this function does to get the saving it exists for, would swap the two
// around.
//
// So the eager preparation is speculative: when it succeeds nothing was
// reordered, because a scene that prepares cleanly has no refusal to lose the
// race. When it fails, the refusal the caller hears is not ours to choose, and
// ComputeReceiverOutputs is asked to word it. That costs a second
// PrepareScene, on a path that is returning an error and computing nothing.
//
// It lives here rather than in wasmkernel, where it was written, because both
// parallel drivers need it and neither can afford its own copy: the browser's
// shards and the CLI's goroutine pool have to refuse a bad model in the same
// sentence as each other and as the sequential walk.
func PrepareSceneFor(
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
) (*Scene, error) {
	return PrepareSceneForContext(context.Background(), receivers, sources, barriers, cfg)
}

// PrepareSceneForContext is PrepareSceneFor under a context. ctx reaches only
// the walk that words a refusal, so a caller who gave up while a bad model was
// being worded hears ctx.Err() rather than the refusal.
func PrepareSceneForContext(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
) (*Scene, error) {
	if len(receivers) == 0 {
		return nil, errors.New("at least one receiver is required")
	}

	// The first receiver's config, as computeReceivers would have used it. Of
	// what it overrides, PrepareScene reads the height, only to validate it.
	firstCfg := cfg.forReceiver(receivers[0])

	scene, err := PrepareScene(sources, barriers, firstCfg)
	if err == nil {
		return scene, nil
	}

	_, refusal := ComputeReceiverOutputsContext(ctx, receivers, sources, barriers, cfg)
	if refusal != nil {
		return nil, fmt.Errorf("%w", refusal)
	}

	// Unreachable as the two are written today — ComputeReceiverOutputs
	// prepares from the same first receiver, so it cannot succeed where
	// PrepareScene failed. Returning the refusal we already have rather than a
	// nil scene keeps that an error instead of a panic if it ever stops being
	// true.
	return nil, fmt.Errorf("%w", err)
}

// ComputeReceiverLevels computes LrDay/LrNight at one receiver against a scene
// that was prepared once.
func (s *Scene) ComputeReceiverLevels(receiver geo.Point2D, cfg PropagationConfig) (PeriodLevels, error) {
	err := cfg.Validate()
	if err != nil {
		return PeriodLevels{}, err
	}

	if !receiver.IsFinite() {
		return PeriodLevels{}, errors.New("receiver is not finite")
	}

	return s.receiverLevels(receiver, cfg)
}

// ComputeReceivers computes indicators for all receivers in order against a
// scene the caller prepared.
func (s *Scene) ComputeReceivers(receivers []geo.PointReceiver, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return s.ComputeReceiversContext(context.Background(), receivers, cfg)
}

// ComputeReceiversContext is ComputeReceivers under a context: once ctx is
// done it stops before the next receiver and returns ctx.Err().
func (s *Scene) ComputeReceiversContext(ctx context.Context, receivers []geo.PointReceiver, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return s.computeReceiversCounted(ctx, receivers, cfg, nil)
}

// Walker is one goroutine's walk over a prepared Scene. It keeps the walk's
// scratch from one call to the next, so a caller that computes a grid in
// chunks — the CLI's worker pool, the browser kernel's progress chunks —
// builds the receiver-side tables, the index cursors and their buffers once
// per worker rather than once per chunk.
//
// The scratch is where the receiver-side reflection table lives, and that
// table grows with the number of wall pairs a receiver can see (~1 M pairs,
// ~40 MB, on a 44 km city extract). Rebuilding it per chunk cost an allocation
// of that size every few receivers; holding it per worker costs it once.
//
// A Walker is not safe for concurrent use; give each goroutine its own. Reuse
// cannot move a level: every buffer on the scratch is truncated or rebuilt
// before it is read, and the receiver-side tables are keyed on the receiver.
type Walker struct {
	scene   *Scene
	scratch *pathScratch
}

// NewWalker returns a walk over the scene with scratch of its own.
func (s *Scene) NewWalker() *Walker {
	return &Walker{scene: s, scratch: s.newScratch()}
}

// ComputeReceiversContext is Scene.ComputeReceiversContext on the walker's
// scratch.
func (w *Walker) ComputeReceiversContext(ctx context.Context, receivers []geo.PointReceiver, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return w.computeReceiversCounted(ctx, receivers, cfg, nil)
}

// ComputeReceivers is ComputeReceiversContext without a context.
func (w *Walker) ComputeReceivers(receivers []geo.PointReceiver, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return w.ComputeReceiversContext(context.Background(), receivers, cfg)
}

// computeReceiversCounted is Walker.ComputeReceiversContext with a counter
// that is told about each receiver as it completes. A nil counter counts
// nothing.
func (w *Walker) computeReceiversCounted(
	ctx context.Context,
	receivers []geo.PointReceiver,
	cfg PropagationConfig,
	counter *progressCounter,
) ([]ReceiverOutput, error) {
	if len(receivers) == 0 {
		return nil, errors.New("at least one receiver is required")
	}

	return computeReceivers(ctx, receivers, cfg, func(PropagationConfig) (*Scene, error) {
		return w.scene, nil
	}, w.scratch, counter)
}

// computeReceiversCounted is Scene.ComputeReceiversContext with a counter that
// is told about each receiver as it completes. A nil counter counts nothing.
func (s *Scene) computeReceiversCounted(
	ctx context.Context,
	receivers []geo.PointReceiver,
	cfg PropagationConfig,
	counter *progressCounter,
) ([]ReceiverOutput, error) {
	if len(receivers) == 0 {
		return nil, errors.New("at least one receiver is required")
	}

	return computeReceivers(ctx, receivers, cfg, func(PropagationConfig) (*Scene, error) {
		return s, nil
	}, nil, counter)
}

// receiverLevels is the propagation walk for one receiver, on scratch of its
// own. Use receiverLevelsOn from a loop, so that the scratch — and with it the
// index cursors — survives from one receiver to the next.
func (s *Scene) receiverLevels(receiver geo.Point2D, cfg PropagationConfig) (PeriodLevels, error) {
	return s.receiverLevelsOn(receiver, cfg, s.newScratch())
}

// receiverLevelsOn is the propagation walk itself, with every check already
// made by the caller. It is what the grid loop runs, so with a scratch it
// allocates nothing at all.
//
// The contributions are energy-summed as they are produced rather than
// collected first. They used to be gathered into one slice per period and
// handed to acoustics.EnergySum at the end, and that slice holds one float64
// per Teilstück and per mirrored path: on a building-dense model in fixed mode
// that is ~44 000 Teilstücke times thousands of paths, gigabytes per receiver
// and per worker, held only to be read once. EnergySum is a plain sum in slice
// order, and periodSums adds the same terms in the same order through the same
// acoustics.EnergyAccumulator EnergySum runs on, so the levels are the ones
// the slices gave, to the bit.
//
// A nil scratch is the unindexed reference path pathScratch documents —
// spatial_test.go computes against it and requires the two to agree to the bit.
func (s *Scene) receiverLevelsOn(
	receiver geo.Point2D,
	cfg PropagationConfig,
	scratch *pathScratch,
) (PeriodLevels, error) {
	return s.receiverLevelsOnContext(context.Background(), receiver, cfg, scratch)
}

// receiverLevelsOnContext is receiverLevelsOn that stops once ctx is done,
// checking before every Teilstück, and returns ctx.Err().
//
// # Why inside a receiver and not only between receivers
//
// One receiver can be a very long time. On the Linden-Mitte OSM extract — 875
// buildings, 44 km of road at 1 m Teilstücke — a single receiver is minutes of
// CPU, almost all of it in the reflection search, and tens of minutes on a
// loaded machine. A check between receivers left SIGTERM, Ctrl-C and the API's
// cancel waiting for all of that: `aconiq serve` killed the child after its
// grace period instead of letting it record its own stop, and a terminal run
// went on computing for over an hour after it had been told to stop.
//
// A Teilstück is the finest unit this loop owns, and the check costs one
// non-blocking receive on ctx.Done() — no lock on the fast path, and for a
// context that can never be cancelled, Done() is nil and the select is free.
// What is between two checks is one appendSegmentContributions call, so the
// latency is one Teilstück's direct, diffracted and reflected paths.
//
// # Why it cannot move a level
//
// The check reads nothing the walk computes and writes nothing it reads: it
// either lets the next Teilstück run exactly as before, or abandons the
// receiver altogether, in which case no level is produced at all. A walk that
// is not cancelled performs the same floating-point operations in the same
// order, so its result is the same bits.
func (s *Scene) receiverLevelsOnContext(
	ctx context.Context,
	receiver geo.Point2D,
	cfg PropagationConfig,
	scratch *pathScratch,
) (PeriodLevels, error) {
	done := ctx.Done()

	// A receiver linked to its facade but a little way behind it is computed
	// on it. Every entry to the walk comes through here, so the run, a single
	// receiver and the parallel drivers all compute the same point; the
	// estimate moves its receivers once, in newEstimateKernel.
	receiver = s.reflectors.onOwnFacade(receiver, cfg.OwnFacade)

	// Absolute receiver Z = terrain elevation + height above ground.
	receiverZ := cfg.ReceiverTerrainZ + cfg.ReceiverHeightM

	var sums periodSums

	var err error

walk:
	for i := range s.sources {
		// By pointer, and via levelFor, because in distance-scaled mode which
		// Teilstücke this receiver reads is a function of where it stands.
		// In fixed mode levelFor is a nil check and these are the same three
		// slices the loop used to index directly.
		segments, baseDayDB, baseNightDB := s.sources[i].levelFor(receiver)

		for j, seg := range segments {
			select {
			case <-done:
				err = fmt.Errorf("%w", ctx.Err())

				break walk
			default:
			}

			appendSegmentContributions(
				&sums,
				baseDayDB[j], baseNightDB[j],
				seg,
				receiver,
				receiverZ,
				pointSourceHeightM,
				s.barriers,
				&s.reflectors,
				cfg,
				cfg.Terrain,
				scratch,
			)
		}
	}

	// A stop abandons the receiver: the partial sums are not a level.
	if err != nil {
		return PeriodLevels{}, err
	}

	if len(cfg.ParkingSources) > 0 {
		err = appendParkingContributions(
			&sums, cfg.ParkingSources,
			receiver, receiverZ, s.barriers, &s.reflectors, cfg, scratch,
		)
		if err != nil {
			return PeriodLevels{}, err
		}
	}

	return PeriodLevels{
		LrDay:   sums.day.Level(),
		LrNight: sums.night.Level(),
	}, nil
}

// periodSums is the running energy sum of one receiver's contributions, one
// per period. Contributions arrive in walk order — each Teilstück's direct
// path, then its mirrored paths, then the parking lots — and are added in that
// order.
type periodSums struct {
	day, night acoustics.EnergyAccumulator
}

// add adds one contribution to both periods.
func (p *periodSums) add(dayDB, nightDB float64) {
	p.day.Add(dayDB)
	p.night.Add(nightDB)
}

// ComputeReceiverOutputs computes indicators for all receivers in order.
// This is the top-level entry point for RLS-19 road calculations.
// Barriers are optional; pass nil for free-field calculation.
//
// It prepares the scene itself. A caller that computes several grids over the
// same model should prepare it once with PrepareScene and call ComputeReceivers.
func ComputeReceiverOutputs(receivers []geo.PointReceiver, sources []RoadSource, barriers []Barrier, cfg PropagationConfig) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsContext(context.Background(), receivers, sources, barriers, cfg)
}

// ComputeReceiverOutputsContext is ComputeReceiverOutputs under a context: once
// ctx is done it stops before the next receiver and returns ctx.Err().
func ComputeReceiverOutputsContext(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
) ([]ReceiverOutput, error) {
	return computeReceiverOutputsCounted(ctx, receivers, sources, barriers, cfg, nil)
}

// computeReceiverOutputsCounted is ComputeReceiverOutputsContext with a counter
// that is told about each receiver as it completes. A nil counter counts
// nothing.
func computeReceiverOutputsCounted(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
	counter *progressCounter,
) ([]ReceiverOutput, error) {
	if len(receivers) == 0 {
		return nil, errors.New("at least one receiver is required")
	}

	return computeReceivers(ctx, receivers, cfg, func(first PropagationConfig) (*Scene, error) {
		return prepareScene(sources, barriers, first)
	}, nil, counter)
}

// computeReceivers walks the receivers in the order given.
//
// prepare is called at most once, on the first receiver that has passed its own
// checks rather than before the loop, because that is where the source refusals
// used to happen: every receiver re-prepared the scene, so a malformed receiver
// was reported ahead of a malformed source. Preparing eagerly would swap the
// two errors around for a model that is wrong in both ways at once.
//
// ctx is checked before each receiver, ahead of that receiver's own checks, and
// again before every Teilstück inside it (receiverLevelsOnContext); it reads
// nothing the walk computes, so it cannot move a level. counter is told
// once a receiver's output has been appended, and nothing here reads it back
// either.
//
// scratch is the walk's scratch when the caller holds one for the scene
// prepare returns (see Walker), and nil to have one made for this call.
func computeReceivers(
	ctx context.Context,
	receivers []geo.PointReceiver,
	cfg PropagationConfig,
	prepare func(PropagationConfig) (*Scene, error),
	scratch *pathScratch,
	counter *progressCounter,
) ([]ReceiverOutput, error) {
	var scene *Scene

	outputs := make([]ReceiverOutput, 0, len(receivers))

	for _, receiver := range receivers {
		err := ctx.Err()
		if err != nil {
			return nil, fmt.Errorf("compute receiver %q: %w", receiver.ID, err)
		}

		if receiver.ID == "" {
			return nil, errors.New("receiver id is required")
		}

		if !receiver.Point.IsFinite() {
			return nil, fmt.Errorf("receiver %q coordinates are not finite", receiver.ID)
		}

		receiverCfg := cfg.forReceiver(receiver)

		err = receiverCfg.Validate()
		if err != nil {
			return nil, err
		}

		if scene == nil {
			scene, err = prepare(receiverCfg)
			if err != nil {
				return nil, err
			}

			// One scratch for the whole walk: it carries the index cursors,
			// whose per-item stamps are the only thing standing between a
			// query and a freshly allocated map.
			if scratch == nil {
				scratch = scene.newScratch()
			}
		}

		periodLevels, err := scene.receiverLevelsOnContext(ctx, receiver.Point, receiverCfg, scratch)
		if err != nil {
			// A stop inside the receiver reads the way a stop before it does,
			// naming the receiver it interrupted.
			if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, ctxErr) {
				return nil, fmt.Errorf("compute receiver %q: %w", receiver.ID, err)
			}

			return nil, err
		}

		outputs = append(outputs, ReceiverOutput{
			Receiver:   receiver,
			Indicators: periodLevels.ToReceiverIndicators(),
		})

		counter.add(1)
	}

	return outputs, nil
}
