package cli

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/numeric"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// schall03RunResult carries everything the run pipeline needs from a Schall 03
// computation, whichever engine produced it.
//
// It carries no log lines. It used to, and runSchall03Module appended them
// after the compute, which was harmless while nothing else wrote to the log
// during it — and wrong once the progress feed did: a "computed X of Y" line
// would have landed ahead of the lines that preceded it. The chain logs
// through the run's log as it goes, like every other module.
type schall03RunResult struct {
	Engine      string
	Outputs     []schall03.ReceiverOutput
	SourceCount int
	Layout      results.GridLayout

	// Rangier says the normative scene computes a Rangier- oder
	// Umschlagbahnhof, which the run's model version and compliance boundary
	// say (schall03.NormativeScene.HasRangier). Its receiver table then
	// carries the Strecke and Rangier shares beside the totals.
	Rangier bool

	// RangierSummary is what the run summary and the report state about the
	// yard; nil unless Rangier.
	RangierSummary *schall03.RangierSummary

	// LeftOutSourceCount is how many sources of other standards the
	// normative scene left out of the model. The run summary counts them at
	// its top level, so that a run without a yard, which writes no
	// RangierSummary, counts them too.
	LeftOutSourceCount int

	// PocketBudgetFallbacks is how many searches round a pocket, one per
	// obstacle and path, passed their work budget and kept one corner of the
	// obstacle, summed over the receivers in their order (deviation 8).
	PocketBudgetFallbacks int
}

// resolveSchall03Engine turns the configured engine setting into the chain that
// will actually run, through roadrail.ResolveSchall03Engine — the resolution
// the WASM kernel's reviewSources makes too — and refuses a setting that does
// not resolve in the run's words.
func resolveSchall03Engine(configured string, model modelgeojson.Model) (string, error) {
	engine, err := roadrail.ResolveSchall03Engine(configured, model)

	switch {
	case errors.Is(err, roadrail.ErrSchall03TracksMissing):
		return "", schall03MissingNormativeInputsError(configured)
	case err != nil:
		return "", domainerrors.New(
			domainerrors.KindUserInput,
			"cli.resolveSchall03Engine",
			fmt.Sprintf("invalid schall03_engine=%q, expected one of %s, %s, %s", configured, schall03.EngineAuto, schall03.EngineNormative, schall03.EnginePreview),
			nil,
		)
	default:
		return engine, nil
	}
}

func schall03MissingNormativeInputsError(configured string) error {
	return domainerrors.New(
		domainerrors.KindUserInput,
		"cli.resolveSchall03Engine",
		fmt.Sprintf(
			"schall03_engine=%s requires normative track data: no source feature carries %q, nor %q. "+
				"Add it (see docs/geojson-schema-v1.md), or opt into the non-normative preview data pack with --param schall03_engine=%s",
			configured, propSchall03Operations, propSchall03RangierKind, schall03.EnginePreview,
		),
		nil,
	)
}

// schall03Prepared is a Schall 03 run prepared up to its first receiver, on
// the chain its engine resolved to: what computeSchall03Run computes and what
// estimateSchall03Run probes, so the two cannot price and run different
// scenes. Only the resolved chain's half is filled.
type schall03Prepared struct {
	result schall03RunResult

	// The normative chain: receivers on their ground datum, and the scene.
	normativeReceivers []schall03.ReceiverInput
	scene              schall03.NormativeScene

	// The preview chain: receivers, rail sources and the propagation config.
	previewReceivers []geo.PointReceiver
	railSources      []schall03.RailSource
	previewConfig    schall03.PropagationConfig
}

// prepareSchall03Run resolves the engine and extracts the chosen chain's
// inputs from the model, logging to input.log as it goes.
func prepareSchall03Run(input runModuleInput, options schall03RunOptions) (schall03Prepared, error) {
	engine, err := resolveSchall03Engine(options.Engine, input.model)
	if err != nil {
		return schall03Prepared{}, err
	}

	input.log.addf("schall03_engine=%s", engine)

	if engine == schall03.EnginePreview {
		input.log.addf(
			"WARNING schall03_engine=preview: levels come from %s, whose spectra are invented placeholders. Output is not a Schall 03 result.",
			schall03.BuiltinDataPackVersion,
		)
	}

	if engine == schall03.EngineNormative {
		return prepareSchall03Normative(input, options)
	}

	return prepareSchall03Preview(input, options)
}

// computeSchall03Run prepares the run and computes receiver levels, reporting
// to input.progress as it goes.
func computeSchall03Run(
	ctx context.Context,
	input runModuleInput,
	options schall03RunOptions,
) (schall03RunResult, error) {
	run, err := prepareSchall03Run(input, options)
	if err != nil {
		return schall03RunResult{}, err
	}

	result := run.result

	// The walk reports each receiver as it completes; runProgress throttles
	// that to the log and progress.json. Nothing the walk computes reads it.
	if result.Engine == schall03.EngineNormative {
		input.progress.start(len(run.normativeReceivers))

		result.Outputs, err = schall03.ComputeNormativeReceiverOutputsForSceneProgress(
			ctx, run.normativeReceivers, run.scene, input.progress.report,
		)
		if err != nil {
			return schall03RunResult{}, fmt.Errorf("compute Schall 03 normative receiver levels: %w", err)
		}

		result.PocketBudgetFallbacks = schall03PocketBudgetFallbacks(result.Outputs)
		if result.PocketBudgetFallbacks > 0 {
			input.log.addf("%s=%d", schall03PocketBudgetFallbacksKey, result.PocketBudgetFallbacks)
		}

		return result, nil
	}

	input.progress.start(len(run.previewReceivers))

	result.Outputs, err = schall03.ComputeReceiverOutputsWithDataPackProgress(
		ctx, run.previewReceivers, run.railSources, run.previewConfig, schall03.BuiltinDataPack(), input.progress.report,
	)
	if err != nil {
		return schall03RunResult{}, fmt.Errorf("compute Schall 03 preview receiver levels: %w", err)
	}

	return result, nil
}

func prepareSchall03Normative(input runModuleInput, options schall03RunOptions) (schall03Prepared, error) {
	terrainModel := input.terrain

	scene, err := extractSchall03NormativeScene(input.model, input.standard.SupportedSourceTypes)
	if err != nil {
		return schall03Prepared{}, err
	}

	receivers, layout, calcArea, err := resolveGridReceivers(input.model, input.receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return buildSchall03NormativeReceivers(scene, calcArea, options)
	})
	if err != nil {
		return schall03Prepared{}, err
	}

	// Barrier panels, not obstacles: one building footprint contributes one
	// panel per outer-ring edge, so this count is no longer the number of
	// barrier features in the model.
	input.log.addf("schall03_segments=%d walls=%d barrier_panels=%d", len(scene.Segments), len(scene.Walls), len(scene.Barriers))
	logSchall03Rangier(input.log, scene)
	logSchall03LeftOutSources(input.log, scene.LeftOutSources)
	input.log.addReceiverCount(input.receivers, len(receivers), layout.Width, layout.Height)
	input.log.addGridExtent(input.receivers, calcArea, layout)

	receiverInputs, sampled, err := schall03ReceiverInputs(receivers, terrainModel)
	if err != nil {
		return schall03Prepared{}, err
	}

	if terrainModel != nil {
		input.log.addf("schall03_receiver_terrain_samples=%d/%d", sampled, len(receivers))
	}

	warnOnUngroundedSchall03Elevation(input.log, terrainModel, scene)

	// The DTM goes into the scene, not just into the receivers' datum: the
	// propagation chain samples it along every subsegment→receiver path for
	// Gl. 15's h_m.
	normativeScene := schall03.NormativeScene{
		Segments:       scene.Segments,
		RangierSources: scene.RangierSources,
		Walls:          scene.Walls,
		Barriers:       scene.Barriers,
		Terrain:        terrainModel,
	}

	result := schall03RunResult{
		Engine:      schall03.EngineNormative,
		SourceCount: len(scene.Segments) + len(scene.RangierSources),
		Layout:      layout,
		Rangier:     normativeScene.HasRangier(),

		LeftOutSourceCount: len(scene.LeftOutSources),
	}

	if result.Rangier {
		summary := normativeScene.RangierSummary()
		summary.LeftOutSourceCount = len(scene.LeftOutSources)
		result.RangierSummary = &summary
	}

	return schall03Prepared{
		result:             result,
		normativeReceivers: receiverInputs,
		scene:              normativeScene,
	}, nil
}

func prepareSchall03Preview(input runModuleInput, options schall03RunOptions) (schall03Prepared, error) {
	railSources, err := extractSchall03Sources(input.model, options, input.standard.SupportedSourceTypes)
	if err != nil {
		return schall03Prepared{}, err
	}

	receivers, layout, calcArea, err := resolveGridReceivers(input.model, input.receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return buildSchall03Receivers(railSources, calcArea, options)
	})
	if err != nil {
		return schall03Prepared{}, err
	}

	input.log.addf("schall03_sources=%d", len(railSources))
	input.log.addReceiverCount(input.receivers, len(receivers), layout.Width, layout.Height)
	input.log.addGridExtent(input.receivers, calcArea, layout)

	return schall03Prepared{
		result: schall03RunResult{
			Engine:      schall03.EnginePreview,
			SourceCount: len(railSources),
			Layout:      layout,
		},
		previewReceivers: receivers,
		railSources:      railSources,
		previewConfig:    options.PropagationConfig(),
	}, nil
}

// warnOnUngroundedSchall03Elevation says out loud which of the two readings of
// elevation_m the run just used, and what else the run gave up with the DTM.
//
// With no DTM every receiver's ground sits at Z = 0, so a track's elevation_m
// is read as a height above that ground — the right reading for a hand-written
// scene where it means a bridge deck or an embankment crest, and that scene
// must keep working, so this is a warning and not a refusal.
//
// It is the wrong reading for an imported project, where elevation_m is an
// absolute Z: the SoundPLAN import writes the rail's ZTrack into it. It stores a
// terrain as well, but only if the SoundPLAN project holds usable elevations,
// and a project imported before it did so has none. There the levels are
// computed as though the whole site stood hundreds of metres above its own
// ground.
//
// The DTM now does more than set that datum. It is also the terrain profile
// Gl. 15 measures h_m against: with one, the ground under each
// subsegment→receiver path is sampled and the Bodendämpfung of Gl. 14 follows
// the hillside; without one, every path runs over one flat plane, which is the
// special case S/d = (h_g + h_r)/2 and deviation 4 of the conformance
// declaration. Both facts have the same remedy, so they are said together.
func warnOnUngroundedSchall03Elevation(log *runLog, terrainModel terrain.Model, scene schall03NormativeScene) {
	if terrainModel != nil {
		return
	}

	if !slices.ContainsFunc(scene.Segments, func(segment schall03.TrackSegment) bool { return segment.ElevationM != 0 }) &&
		!slices.ContainsFunc(scene.RangierSources, func(source schall03.RangierSource) bool { return source.ElevationM != 0 }) {
		return
	}

	log.addf(
		"WARNING no terrain model: elevation_m is read as a height above the ground under each receiver, and " +
			"h_m (Gl. 15) falls back to the flat-ground case (h_g + h_r)/2 because there is no terrain profile to " +
			"measure the propagation path against. The first is correct where elevation_m means a bridge or " +
			"embankment height, and wrong where it is an absolute Z — as in a project imported from SoundPLAN without " +
			"a terrain, whose elevation_m is the rail's ZTrack. " +
			"Import one with `aconiq import --terrain` to put the path on real ground.",
	)
}

// schall03ReceiverInputs pairs every receiver with the absolute elevation of
// the ground it stands on, which the Anlage-2 chain uses as the datum for the
// whole propagation path: a track's elevation_m is an absolute Z, so without
// it h_g would be measured from sea level while h_r was measured from the
// ground, and Gl. 14's h_m would come out several hundred metres too high.
//
// A run with no terrain keeps every receiver at Z = 0, which is the reading a
// scene that never mentions terrain already had — there elevation_m is itself
// a height above ground, and the two agree.
//
// A receiver the terrain does not cover is a miss, not an elevation of 0; that
// is the trap terrainInComputeCRS's doc comment names, and 0 is the worst
// possible guess here, because it would drop one receiver of a hillside grid
// back to sea level while its neighbours stayed on the hill. Such receivers
// inherit the mean of the ones the DTM does reach, and the run log records how
// many were actually sampled. Second return value is that count.
//
// A DTM that covers not one receiver has no mean to fall back to, and taking
// Z = 0 there would reinstate exactly the sea-level datum this function exists
// to remove — silently, on a project that went to the trouble of importing
// terrain. That is refused rather than computed.
func schall03ReceiverInputs(receivers []geo.PointReceiver, terrainModel terrain.Model) ([]schall03.ReceiverInput, int, error) {
	groundZ, sampled, err := schall03ReceiverGroundZ(receivers, terrainModel)
	if err != nil {
		return nil, 0, err
	}

	inputs := make([]schall03.ReceiverInput, len(receivers))
	for i, receiver := range receivers {
		inputs[i] = schall03.ReceiverInput{
			ID:        receiver.ID,
			Point:     receiver.Point,
			HeightM:   receiver.HeightM,
			TerrainZ:  groundZ[i],
			OwnFacade: receiver.OwnFacade,
		}
	}

	return inputs, sampled, nil
}

// schall03ReceiverGroundZ samples the DTM once per receiver and fills the
// misses, applying the rules schall03ReceiverInputs documents.
func schall03ReceiverGroundZ(receivers []geo.PointReceiver, terrainModel terrain.Model) ([]float64, int, error) {
	groundZ := make([]float64, len(receivers))

	if terrainModel == nil {
		return groundZ, 0, nil
	}

	var hits numeric.CompensatedSum

	covered := make([]bool, len(receivers))
	sampled := 0

	for i, receiver := range receivers {
		elevation, ok := terrainModel.ElevationAt(receiver.Point.X, receiver.Point.Y)
		if !ok {
			continue
		}

		groundZ[i] = elevation
		covered[i] = true
		sampled++

		hits.Add(elevation)
	}

	if sampled == 0 {
		if len(receivers) == 0 {
			return groundZ, 0, nil
		}

		return nil, 0, schall03TerrainCoversNoReceiverError(receivers, terrainModel)
	}

	fallback := hits.Sum() / float64(sampled)

	for i := range groundZ {
		if !covered[i] {
			groundZ[i] = fallback
		}
	}

	return groundZ, sampled, nil
}

// schall03TerrainCoversNoReceiverError reports a DTM whose extent and the
// receivers' have nothing in common. Both extents are quoted because the
// overwhelmingly likely cause is that they are expressed in different CRS, and
// two disjoint number ranges make that visible at a glance.
func schall03TerrainCoversNoReceiverError(receivers []geo.PointReceiver, terrainModel terrain.Model) error {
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
		"cli.schall03ReceiverInputs",
		fmt.Sprintf(
			"the imported terrain DTM covers none of the %d receivers, so Schall 03 has no ground elevation to measure the propagation path against. "+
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

// buildSchall03NormativeReceivers derives the auto grid from the normative
// track centerlines and the geometry of the Rangier sources, point sources
// included.
func buildSchall03NormativeReceivers(scene schall03NormativeScene, calcArea *geo.BBox, options schall03RunOptions) ([]geo.PointReceiver, results.GridLayout, error) {
	sourcePoints := make([]geo.Point2D, 0, len(scene.Segments)*2+len(scene.RangierSources)*2)
	for _, segment := range scene.Segments {
		sourcePoints = append(sourcePoints, segment.TrackCenterline...)
	}

	for _, source := range scene.RangierSources {
		sourcePoints = append(sourcePoints, source.Geometry...)
	}

	return buildReceiversFromPoints("cli.buildSchall03NormativeReceivers", sourcePoints, calcArea, options.GridResolutionM, options.GridPaddingM, options.ReceiverHeightM)
}

// logSchall03Rangier records the Rangier half of the scene, and each note on a
// Rangier source whose computation rests on a reading of Anlage 2 rather than
// on its text: the Gummiwalkbremse's K_L = 0, Anreißen und Abbremsen
// unscaled, and the speed Abdrücken is computed at. A Strecke-only scene logs
// nothing here, so its run log reads as it did.
func logSchall03Rangier(log *runLog, scene schall03NormativeScene) {
	rangierTracks := 0

	for _, segment := range scene.Segments {
		if segment.Rangier {
			rangierTracks++
		}
	}

	if rangierTracks == 0 && len(scene.RangierSources) == 0 {
		return
	}

	log.addf("schall03_rangier_sources=%d rangier_tracks=%d", len(scene.RangierSources), rangierTracks)

	notes := schall03.NormativeScene{RangierSources: scene.RangierSources}.RangierNotes()
	for _, note := range notes {
		log.addf("schall03_rangier_note source=%s code=%s: %s", note.SourceID, note.Code, note.Message)
	}
}

// schall03PocketBudgetFallbacksKey names the count of searches round a pocket
// that passed their work budget, in run.log and the run summary.
const schall03PocketBudgetFallbacksKey = "schall03_pocket_budget_fallbacks"

// schall03PocketBudgetFallbacks sums the receivers' counts of searches round a
// pocket that passed their work budget, in receiver order.
func schall03PocketBudgetFallbacks(outputs []schall03.ReceiverOutput) int {
	total := 0

	for _, output := range outputs {
		if output.Normative != nil {
			total += output.Normative.PocketBudgetFallbacks
		}
	}

	return total
}
