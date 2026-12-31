package modules

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/aconiq/backend/internal/acoustics"
	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/roadrail"
	bebexposure "github.com/aconiq/backend/internal/standards/beb/exposure"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
	"github.com/aconiq/backend/internal/workpool"
)

// runRLS19RoadModule is the receiver shape plus what RLS-19 alone needs:
// barriers and buildings are separate feature kinds it propagates against, the
// count of sources carrying feature overrides is part of its run summary, and
// terrain elevation is applied at the receiver grid centre.
// rls19Scene holds everything an RLS-19 run reads from the model besides its
// road sources.
type rls19Scene struct {
	barriers       []rls19road.Barrier
	buildings      []rls19road.Building
	parkingSources []rls19road.ParkingSource
	parkingExtent  []geo.Point2D
}

// extractRLS19Scene reads the barriers, buildings and Parkplatz sources, and
// settles whether the model carries anything an rls19-road run can compute.
//
// The emptiness check lives here rather than in an extractor because neither
// extractor can see the other's result: a model may carry only line sources,
// only Parkplatz features, or both, and only a model carrying neither is
// refused.
func extractRLS19Scene(model modelgeojson.Model, log Log, roadSources []rls19road.RoadSource) (rls19Scene, error) {
	barriers, err := extractRLS19Barriers(model)
	if err != nil {
		log.Addf("failed to extract RLS-19 barriers: %v", err)

		return rls19Scene{}, err
	}

	buildings, err := extractRLS19Buildings(model)
	if err != nil {
		log.Addf("failed to extract RLS-19 buildings: %v", err)

		return rls19Scene{}, err
	}

	parkingSources, parkingExtent, err := extractRLS19ParkingSources(model)
	if err != nil {
		log.Addf("failed to extract RLS-19 parking sources: %v", err)

		return rls19Scene{}, err
	}

	if len(roadSources) == 0 && len(parkingSources) == 0 {
		err = domainerrors.Mark(domainerrors.New(
			domainerrors.KindValidation,
			"cli.runRLS19RoadModule",
			"model does not contain any rls19-road line source or parking area feature",
			nil,
		), acoustics.ErrNoSources)
		log.Addf("failed to extract RLS-19 sources: %v", err)

		return rls19Scene{}, fmt.Errorf("%w", err)
	}

	return rls19Scene{
		barriers:       barriers,
		buildings:      buildings,
		parkingSources: parkingSources,
		parkingExtent:  parkingExtent,
	}, nil
}

// RLS19RoadScene is everything an rls19-road run reads from its model and its
// parameters: what is left to settle is where the receivers stand and the
// terrain under them.
type RLS19RoadScene struct {
	Sources  []rls19road.RoadSource
	Barriers []rls19road.Barrier

	// Config carries the propagation parameters, the buildings and the
	// Parkplätze, and nothing of a DTM.
	Config rls19road.PropagationConfig

	// SourceOverrideCount counts the features that state an acoustic property
	// of their own (rls19AcousticOverrideKeys).
	SourceOverrideCount int

	// LeftOutSourceIDs are the rail sources of the model (roadrail.RLS19LeftOut).
	LeftOutSourceIDs []string

	options       rls19RoadRunOptions
	parkingExtent []geo.Point2D
}

// ExtractRLS19RoadScene reads a model into the scene an rls19-road run
// computes. params are the run's, normalized by the standard's schema.
//
// `aconiq run`, its estimate and the WASM kernel's `rls19RoadScene` all call
// it, so a model means the same scene on every target. It refuses what a run
// refuses: a parameter out of range, a feature it cannot read, and a model
// with neither a road nor a Parkplatz.
func ExtractRLS19RoadScene(model modelgeojson.Model, params map[string]string, supportedSourceTypes []string, log Log) (RLS19RoadScene, error) {
	options, err := parseRLS19RoadRunOptions(params)
	if err != nil {
		return RLS19RoadScene{}, RefusedError{Err: err}
	}

	roadSources, sourceOverrideCount, err := extractRLS19RoadSources(model, options, supportedSourceTypes)
	if err != nil {
		log.Addf("failed to extract RLS-19 road sources: %v", err)

		return RLS19RoadScene{}, err
	}

	// The extraction has refused a source marked as both road and rail, so
	// this only names the rail sources it left out.
	leftOutSources, err := roadrail.RLS19LeftOut(model)
	if err != nil {
		return RLS19RoadScene{}, fmt.Errorf("sources: %w", err)
	}

	scene, err := extractRLS19Scene(model, log, roadSources)
	if err != nil {
		return RLS19RoadScene{}, err
	}

	config := options.PropagationConfig()
	config.Buildings = scene.buildings
	config.ParkingSources = scene.parkingSources

	return RLS19RoadScene{
		Sources:             roadSources,
		Barriers:            scene.barriers,
		Config:              config,
		SourceOverrideCount: sourceOverrideCount,
		LeftOutSourceIDs:    leftOutSources,
		options:             options,
		parkingExtent:       scene.parkingExtent,
	}, nil
}

// RLS19HeightsWithoutTerrain is said of a run over sources with heights and no
// terrain model.
const RLS19HeightsWithoutTerrain = "WARNING no terrain model: the sources carry heights and every receiver stands on ground at height 0. " +
	"That is right where a height is a bridge's or an embankment's above flat ground, and wrong where it is a height " +
	"above sea level: the levels then come out too low."

// HasHeights reports whether any source of the scene lies at another height
// than 0.
func (s RLS19RoadScene) HasHeights() bool {
	return slices.ContainsFunc(s.Sources, func(source rls19road.RoadSource) bool {
		return slices.ContainsFunc(source.CenterlineElevations, func(z float64) bool { return z != 0 })
	}) || slices.ContainsFunc(s.Config.ParkingSources, func(lot rls19road.ParkingSource) bool { return lot.ElevationM != 0 })
}

// rls19RoadRun is an RLS-19 run with everything settled but the compute:
// what `aconiq run` computes and what `aconiq run --estimate` probes.
type rls19RoadRun struct {
	roadSources         []rls19road.RoadSource
	sourceOverrideCount int
	leftOutSourceCount  int
	barriers            []rls19road.Barrier
	parkingSources      []rls19road.ParkingSource
	receivers           []geo.PointReceiver
	layout              results.GridLayout
	config              rls19road.PropagationConfig
}

// prepareRLS19RoadRun reads the model into an RLS-19 run: the scene, the
// receiver set and the ground under it. A run and an estimate both start here,
// so an estimate prices the receivers and the scene the run would compute.
func prepareRLS19RoadRun(input Input) (rls19RoadRun, error) {
	scene, err := ExtractRLS19RoadScene(input.Model, input.Params, input.Standard.SupportedSourceTypes, input.Log)
	if err != nil {
		return rls19RoadRun{}, err
	}

	receivers, layout, calcArea, err := resolveGridReceivers(input.Model, input.Receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return buildRLS19RoadReceivers(scene.Sources, scene.parkingExtent, calcArea, scene.options)
	})
	if err != nil {
		input.Log.Addf("failed to build receivers: %v", err)

		return rls19RoadRun{}, err
	}

	input.Log.Addf("rls19_road_sources=%d", len(scene.Sources))
	logRLS19LeftOutSources(input.Log, scene.LeftOutSourceIDs)
	input.Log.Addf("rls19_sources_with_feature_overrides=%d", scene.SourceOverrideCount)
	input.Log.Addf("rls19_barriers=%d", len(scene.Barriers))
	input.Log.Addf("rls19_buildings=%d", len(scene.Config.Buildings))
	input.Log.Addf("rls19_parking_sources=%d", len(scene.Config.ParkingSources))
	logReceiverCount(input.Log, input.Receivers, len(receivers), layout.Width, layout.Height)
	logGridExtent(input.Log, input.Receivers, calcArea, layout)

	if input.Terrain == nil && scene.HasHeights() {
		input.Log.Addf(RLS19HeightsWithoutTerrain)
	}

	config, err := rls19RoadPropagationConfig(scene.Config, input, receivers)
	if err != nil {
		input.Log.Addf("failed to resolve the receivers' ground: %v", err)

		return rls19RoadRun{}, err
	}

	return rls19RoadRun{
		roadSources:         scene.Sources,
		sourceOverrideCount: scene.SourceOverrideCount,
		leftOutSourceCount:  len(scene.LeftOutSourceIDs),
		barriers:            scene.Barriers,
		parkingSources:      scene.Config.ParkingSources,
		receivers:           receivers,
		layout:              layout,
		config:              config,
	}, nil
}

func runRLS19RoadModule(ctx context.Context, input Input) (Result, error) {
	run, err := prepareRLS19RoadRun(input)
	if err != nil {
		return Result{}, err
	}

	receivers, roadSources, barriers := run.receivers, run.roadSources, run.barriers
	layout, sourceOverrideCount, parkingSources := run.layout, run.sourceOverrideCount, run.parkingSources
	propagationConfig := run.config

	receiverOutputs, err := computeRLS19RoadReceivers(ctx, input, receivers, roadSources, barriers, propagationConfig)
	if err != nil {
		input.Log.Addf("rls19 compute failed: %v", err)

		return Result{}, fmt.Errorf("compute RLS-19 receiver outputs: %w", err)
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	counts := rls19SourceCounts{
		road:             len(roadSources),
		featureOverrides: sourceOverrideCount,
		parking:          len(parkingSources),
		leftOut:          run.leftOutSourceCount,
	}

	persisted, outputHash, finishedAt, err := persistRLS19RoadRunOutputs(
		input.RunDir, receiverOutputs, layout, counts, input.Receivers, input.Standard.EvidenceTier, input.Projection,
	)
	if err != nil {
		input.Log.Addf("failed to persist outputs: %v", err)

		return Result{}, err
	}

	return Result{
		Outputs:    persisted,
		OutputHash: outputHash,
		FinishedAt: finishedAt,
	}, nil
}

// rls19RoadPropagationConfig completes the scene's propagation config with the
// project's terrain.
// It refuses a DTM with a height under neither the receivers' centre nor any
// one of them (RLS19ReceiverGround).
func rls19RoadPropagationConfig(
	propagationConfig rls19road.PropagationConfig,
	input Input,
	receivers []geo.PointReceiver,
) (rls19road.PropagationConfig, error) {
	if input.Terrain != nil && len(receivers) > 0 {
		ground, err := RLS19ReceiverGround(receivers, input.Terrain)
		if err != nil {
			return rls19road.PropagationConfig{}, err
		}

		propagationConfig.ReceiverTerrainZ = ground.Z

		for _, line := range ground.LogLines(len(receivers)) {
			input.Log.Addf("%s", line)
		}
	}

	// The DTM is the ground h_m is measured above, so it travels with the
	// config rather than being reduced to the single elevation above. It is
	// already wrapped into the compute CRS. A project without one leaves it
	// nil, and the module falls back to the ground elevations the model
	// carries — correct on flat ground, blind to a rise in between.
	propagationConfig.TerrainModel = input.Terrain

	return propagationConfig, nil
}

// runSchall03Module drives the normative Schall 03 chain, which resolves which
// engine it runs. The resolved engine is only knowable here, so the manifest is
// completed rather than guessed at CreateRun time — and before anything is
// persisted, so a failure to record it leaves no results behind.
func runSchall03Module(ctx context.Context, input Input) (Result, error) {
	options, err := parseSchall03RunOptions(input.Params)
	if err != nil {
		return Result{}, RefusedError{Err: err}
	}

	result, computeErr := computeSchall03Run(ctx, input, options)
	if computeErr != nil {
		input.Log.Addf("schall03 run failed: %v", computeErr)

		return Result{}, computeErr
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	err = input.MergeProvenance(schall03.ResolvedProvenanceMetadata(result.Engine, result.Rangier))
	if err != nil {
		input.Log.Addf("failed to record resolved engine in provenance: %v", err)

		return Result{}, err
	}

	persisted, outputHash, finishedAt, err := persistSchall03RunOutputs(
		input.RunDir,
		result,
		input.Receivers,
		input.Standard.EvidenceTier,
		input.Projection,
	)
	if err != nil {
		input.Log.Addf("failed to persist outputs: %v", err)

		return Result{}, err
	}

	return Result{
		Outputs:    persisted,
		OutputHash: outputHash,
		FinishedAt: finishedAt,
	}, nil
}

// runBEBExposureModule aggregates exposure per building rather than computing
// receiver levels, so its "receivers" are buildings and its sources come from
// whichever mapping standard it sits downstream of.
func runBEBExposureModule(ctx context.Context, input Input) (Result, error) {
	if input.Receivers.IsListed() {
		return Result{}, RefusedError{Err: domainerrors.New(
			domainerrors.KindUserInput, "cli.run", input.Receivers.Mode+" receiver mode is not supported for building exposure runs", nil,
		)}
	}

	options, err := parseBEBExposureRunOptions(input.Params)
	if err != nil {
		return Result{}, RefusedError{Err: err}
	}

	buildings, err := extractBEBBuildings(input.Model, options)
	if err != nil {
		input.Log.Addf("failed to extract BEB buildings: %v", err)

		return Result{}, err
	}

	outputs, summary, sourceCount, err := computeBEBExposure(ctx, input, options, buildings)
	if err != nil {
		return Result{}, err
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	persisted, outputHash, finishedAt, err := persistBEBExposureRunOutputs(
		input.RunDir, outputs, summary, sourceCount, input.Standard.EvidenceTier, input.Projection,
	)
	if err != nil {
		input.Log.Addf("failed to persist outputs: %v", err)

		return Result{}, err
	}

	return Result{
		Outputs:    persisted,
		OutputHash: outputHash,
		FinishedAt: finishedAt,
	}, nil
}

// bebProgress adapts a run's progress to BEB, whose total only the package
// knows: it counts the facade receivers the level step computes, which it
// builds from the buildings itself. The first report starts the walk, so the
// 0-of-total line is written as for every other standard, just after the
// first facade rather than before it.
func bebProgress(progress Progress) func(done, total int) {
	started := false

	return func(done, total int) {
		if !started {
			started = true

			progress.Start(total)
		}

		progress.Report(done, total)
	}
}

// computeBEBExposure runs the upstream mapping standard the BEB options name
// and aggregates its sources onto the buildings.
func computeBEBExposure(
	ctx context.Context,
	input Input,
	options bebExposureRunOptions,
	buildings []bebexposure.BuildingUnit,
) ([]bebexposure.BuildingExposureOutput, bebexposure.Summary, int, error) {
	switch options.UpstreamMappingStandard {
	case bebexposure.UpstreamStandardBUBRoad:
		roadSources, err := extractBUBRoadSources(input.Model, options.BUBRoadOptions(), []string{modelgeojson.SourceTypeLine})
		if err != nil {
			input.Log.Addf("failed to extract BEB upstream road sources: %v", err)

			return nil, bebexposure.Summary{}, 0, err
		}

		logBEBUpstream(input, options, len(roadSources), len(buildings))

		outputs, summary, err := bebexposure.ComputeOutputsProgress(ctx, buildings, roadSources, options.ExposureConfig(), options.BUBRoadOptions().PropagationConfig(), options.FacadeReceiverHeightM, computeWorkers(input), bebProgress(input.Progress))
		if err != nil {
			input.Log.Addf("beb exposure compute failed: %v", err)

			return nil, bebexposure.Summary{}, 0, fmt.Errorf("compute BEB exposure outputs: %w", err)
		}

		return outputs, summary, len(roadSources), nil
	case bebexposure.UpstreamStandardBUFAircraft:
		aircraftSources, err := extractBUFAircraftSources(input.Model, options.BUFAircraftOptions(), []string{modelgeojson.SourceTypeLine})
		if err != nil {
			input.Log.Addf("failed to extract BEB upstream aircraft sources: %v", err)

			return nil, bebexposure.Summary{}, 0, err
		}

		logBEBUpstream(input, options, len(aircraftSources), len(buildings))

		outputs, summary, err := bebexposure.ComputeOutputsFromAircraftProgress(ctx, buildings, aircraftSources, options.ExposureConfig(), options.BUFAircraftOptions().PropagationConfig(), options.FacadeReceiverHeightM, computeWorkers(input), bebProgress(input.Progress))
		if err != nil {
			input.Log.Addf("beb exposure compute failed: %v", err)

			return nil, bebexposure.Summary{}, 0, fmt.Errorf("compute BEB exposure outputs: %w", err)
		}

		return outputs, summary, len(aircraftSources), nil
	default:
		err := domainerrors.New(
			domainerrors.KindUserInput, "cli.run",
			"unsupported upstream mapping standard "+options.UpstreamMappingStandard, nil,
		)
		input.Log.Addf("beb exposure compute failed: %v", err)

		return nil, bebexposure.Summary{}, 0, err
	}
}

func logBEBUpstream(input Input, options bebExposureRunOptions, sourceCount int, buildingCount int) {
	input.Log.Addf("beb_upstream_standard=%s", options.UpstreamMappingStandard)
	input.Log.Addf("beb_upstream_sources=%d", sourceCount)
	input.Log.Addf("beb_buildings=%d", buildingCount)
}

// runISO9613Module is the receiver shape plus the one thing ISO 9613-2 needs
// that the generic receiverRunModule cannot carry: the screening scene.
//
// The generic contract hands compute receivers, sources and options and no
// model, which is why A_bar was unreachable rather than merely unwired — no
// descriptor parameter can express a per-path diffraction geometry either.
// This is the same bespoke shape rls19-road and schall03 already have, for
// the same reason.
// iso9613Run is an ISO 9613-2 run prepared up to its first receiver: what
// runISO9613Module computes and what estimateISO9613Run probes, so the two
// cannot price and run different scenes.
type iso9613Run struct {
	receivers []geo.PointReceiver
	sources   []iso9613.PointSource
	config    iso9613.PropagationConfig
	layout    results.GridLayout
}

// prepareISO9613Run extracts the sources, barriers and ground zones, builds the
// receivers and logs what it found. Its refusals are the run's: a parameter it
// cannot parse is a RefusedError, anything later is the run's own failure.
func prepareISO9613Run(input Input) (iso9613Run, error) {
	options, err := parseISO9613RunOptions(input.Params)
	if err != nil {
		return iso9613Run{}, RefusedError{Err: err}
	}

	sources, err := extractISO9613Sources(input.Model, options, input.Standard.SupportedSourceTypes)
	if err != nil {
		input.Log.Addf("failed to extract ISO 9613 point sources: %v", err)

		return iso9613Run{}, err
	}

	barriers, err := extractISO9613Barriers(input.Model)
	if err != nil {
		input.Log.Addf("failed to extract ISO 9613 barriers: %v", err)

		return iso9613Run{}, err
	}

	groundZones, err := extractISO9613GroundZones(input.Model)
	if err != nil {
		input.Log.Addf("failed to extract ISO 9613 ground zones: %v", err)

		return iso9613Run{}, err
	}

	receivers, layout, calcArea, err := resolveGridReceivers(input.Model, input.Receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return buildISO9613Receivers(sources, calcArea, options)
	})
	if err != nil {
		input.Log.Addf("failed to build receivers: %v", err)

		return iso9613Run{}, err
	}

	input.Log.Addf("iso9613_sources=%d", len(sources))
	input.Log.Addf("iso9613_barriers=%d", len(barriers))
	input.Log.Addf("iso9613_ground_zones=%d", len(groundZones))
	logReceiverCount(input.Log, input.Receivers, len(receivers), layout.Width, layout.Height)
	logGridExtent(input.Log, input.Receivers, calcArea, layout)

	config := options.PropagationConfig()
	config.Barriers = barriers
	config.GroundZones = groundZones

	return iso9613Run{receivers: receivers, sources: sources, config: config, layout: layout}, nil
}

func runISO9613Module(ctx context.Context, input Input) (Result, error) {
	run, err := prepareISO9613Run(input)
	if err != nil {
		return Result{}, err
	}

	receivers, sources, propagationConfig, layout := run.receivers, run.sources, run.config, run.layout

	workers := computeWorkers(input)

	input.Progress.Start(len(receivers))

	outputs, err := iso9613.ComputeReceiverOutputsProgress(ctx, receivers, sources, propagationConfig, workers, input.Progress.Report)
	if err != nil {
		input.Log.Addf("iso9613 compute failed: %v", err)

		return Result{}, fmt.Errorf("compute ISO 9613-2 receiver outputs: %w", err)
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	persisted, outputHash, finishedAt, err := persistISO9613RunOutputs(
		input.RunDir, outputs, layout, len(sources), input.Receivers, input.Standard.EvidenceTier,
		input.Projection,
	)
	if err != nil {
		input.Log.Addf("failed to persist outputs: %v", err)

		return Result{}, err
	}

	return Result{
		Outputs:    persisted,
		OutputHash: outputHash,
		FinishedAt: finishedAt,
	}, nil
}

// computeWorkers settles how many goroutines the run walks its receivers over
// and says so in the run log.
//
// The count goes in the run log and deliberately not in provenance. Recording a
// scheduling knob as an input to the calculation would assert that the result
// depends on it, and the guarantee — with TestResultsDoNotDependOnTheWorkers
// behind it — is that it does not.
func computeWorkers(input Input) int {
	workers := workpool.Resolve(input.Workers)
	input.Log.Addf("compute workers: %d", workers)

	return workers
}

// computeRLS19RoadReceivers walks the receivers over a goroutine pool, which
// stops before the next Teilstück once ctx is done.
func computeRLS19RoadReceivers(
	ctx context.Context,
	input Input,
	receivers []geo.PointReceiver,
	roadSources []rls19road.RoadSource,
	barriers []rls19road.Barrier,
	cfg rls19road.PropagationConfig,
) ([]rls19road.ReceiverOutput, error) {
	workers := computeWorkers(input)

	// The walk reports each receiver as it completes; the run throttles
	// that to the log and progress.json. Nothing the walk computes reads it.
	input.Progress.Start(len(receivers))

	outputs, err := rls19road.ComputeReceiverOutputsParallelProgress(
		ctx, receivers, roadSources, barriers, cfg, workers, input.Progress.Report,
	)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	return outputs, nil
}

// receiverGridCenter computes the centroid of a set of receivers.
func receiverGridCenter(receivers []geo.PointReceiver) (float64, float64) {
	if len(receivers) == 0 {
		return 0, 0
	}

	var sumX, sumY float64

	for _, r := range receivers {
		sumX += r.Point.X
		sumY += r.Point.Y
	}

	n := float64(len(receivers))

	return sumX / n, sumY / n
}

// RLS19Ground is the one ground elevation an RLS-19 run stacks every receiver
// height on, and how it was arrived at.
type RLS19Ground struct {
	Z float64

	// AtCentre reports that Z is the DTM's height at the centre of the
	// receiver set. When it is not, Z is the mean over Sampled receivers.
	AtCentre bool
	Sampled  int
}

// LogLines is what a run's log says of the ground under its receivers: nothing
// when it was read at their centre, and what the mean rests on when it was not.
func (g RLS19Ground) LogLines(receivers int) []string {
	if g.AtCentre || g.Sampled == 0 {
		return nil
	}

	return []string{
		fmt.Sprintf("rls19_receiver_terrain_samples=%d/%d", g.Sampled, receivers),
		fmt.Sprintf(
			"WARNING the terrain has no ground height at the centre of the receiver set: every receiver "+
				"stands on %.2f m, the mean of the %d of %d receivers it has a height at",
			g.Z, g.Sampled, receivers,
		),
	}
}

// RLS19ReceiverGround resolves the ground an RLS-19 run stands its receivers
// on. RLS-19 takes one ground height for all of them — ReceiverTerrainZ —
// read at the centre of the receiver set, and a run whose centre the DTM has a
// height at keeps exactly that, bit for bit.
//
// A centre the DTM has no height at — a receiver set reaching past its edge,
// or a gap in it — used to read as 0, which stood a site 400 m up on sea level
// and said nothing. The receivers now stand on the mean of those the DTM does
// have a height at, summed in receiver order as schall03ReceiverGroundZ sums
// them, and the caller logs how many. A DTM with a height under neither the
// centre nor any receiver has no mean to fall back to and is refused, as
// Schall 03 refuses it.
//
// The WASM kernel asks it too (`wasmkernel.TerrainAtGridCenter`), so browser mode
// and `aconiq run` stand the same model on the same ground.
func RLS19ReceiverGround(receivers []geo.PointReceiver, terrainModel terrain.Model) (RLS19Ground, error) {
	if terrainModel == nil || len(receivers) == 0 {
		return RLS19Ground{}, nil
	}

	centerX, centerY := receiverGridCenter(receivers)

	elevation, ok := terrainModel.ElevationAt(centerX, centerY)
	// A NaN or an infinity some DTMs answer as a height is no height.
	if ok && !math.IsNaN(elevation) && !math.IsInf(elevation, 0) {
		return RLS19Ground{Z: elevation, AtCentre: true}, nil
	}

	var hits numeric.CompensatedSum

	sampled := 0

	for _, receiver := range receivers {
		z, ok := terrainModel.ElevationAt(receiver.Point.X, receiver.Point.Y)
		if !ok || math.IsNaN(z) || math.IsInf(z, 0) {
			continue
		}

		hits.Add(z)

		sampled++
	}

	if sampled == 0 {
		return RLS19Ground{}, rls19TerrainCoversNoReceiverError(receivers, terrainModel)
	}

	return RLS19Ground{Z: hits.Sum() / float64(sampled), Sampled: sampled}, nil
}

// rls19TerrainCoversNoReceiverError is schall03TerrainCoversNoReceiverError's
// refusal for RLS-19, which also had the centre of the receiver set to stand
// on. Both extents are quoted for the same reason: a CRS mismatch is the usual
// cause, and two disjoint number ranges make it visible at a glance.
func rls19TerrainCoversNoReceiverError(receivers []geo.PointReceiver, terrainModel terrain.Model) error {
	terrainBounds := terrainModel.Bounds()

	minX, minY := receivers[0].Point.X, receivers[0].Point.Y
	maxX, maxY := minX, minY

	for _, receiver := range receivers[1:] {
		minX = math.Min(minX, receiver.Point.X)
		minY = math.Min(minY, receiver.Point.Y)
		maxX = math.Max(maxX, receiver.Point.X)
		maxY = math.Max(maxY, receiver.Point.Y)
	}

	return domainerrors.New(
		domainerrors.KindUserInput,
		"cli.rls19ReceiverGround",
		fmt.Sprintf(
			"the imported terrain DTM covers none of the %d receivers, nor the centre of their set, so RLS-19 has no ground elevation to stand them on. "+
				"Terrain bounds are [%.2f, %.2f, %.2f, %.2f]; the receivers span [%.2f, %.2f, %.2f, %.2f]. "+
				"Check that the DTM is in the project's CRS — a CRS mismatch is the usual cause of two extents this far apart — "+
				"and that its extent reaches the site; then re-import it with `aconiq import --terrain`",
			len(receivers),
			terrainBounds[0], terrainBounds[1], terrainBounds[2], terrainBounds[3],
			minX, minY, maxX, maxY,
		),
		nil,
	)
}
