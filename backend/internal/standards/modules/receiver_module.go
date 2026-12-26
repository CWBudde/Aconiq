package modules

import (
	"context"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/engine"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/standards/framework"
)

// logReceiverCount records how the receiver set was arrived at, which differs
// between an explicit set and a generated grid.
func logReceiverCount(log Log, receivers ReceiverSet, receiverCount int, gridWidth int, gridHeight int) {
	if receivers.IsListed() {
		log.Addf("receivers=%d set=%s", receiverCount, receivers.SetID())

		if receivers.Proposed+receivers.AssumedHeight+receivers.Rejected > 0 {
			log.Addf("facade_proposed=%d facade_assumed_height=%d facade_rejected=%d (rejected receivers are not computed)",
				receivers.Proposed, receivers.AssumedHeight, receivers.Rejected)
		}

		return
	}

	log.Addf("receivers=%d grid=%dx%d", receiverCount, gridWidth, gridHeight)
}

// logGridExtent records which extent the automatic receiver grid was built
// over. It is the line a user reads to answer "did it use the area I drew?".
// A listed receiver set builds no grid, so there is nothing to record.
func logGridExtent(log Log, receivers ReceiverSet, calcArea *geo.BBox, layout results.GridLayout) {
	for _, line := range gridExtentLines(receivers, calcArea, layout) {
		log.Addf("%s", line)
	}
}

// gridExtentLines is the grid's run.log record: the extent, and — only when a
// building masked any cell, so a model without buildings logs what it always
// did — how many cells the raster leaves at nodata.
func gridExtentLines(receivers ReceiverSet, calcArea *geo.BBox, layout results.GridLayout) []string {
	if receivers.IsListed() {
		return nil
	}

	lines := []string{"grid_extent=" + gridExtentLabel(calcArea)}
	if masked := layout.NoDataCount(); masked > 0 {
		lines = append(lines, fmt.Sprintf("grid_masked_cells=%d (receivers inside a building footprint; computed, written to the raster as nodata)", masked))
	}

	return lines
}

// receiverRunModule is the shape eight of the thirteen standards share: parse
// options, extract typed sources, resolve a receiver set, compute receiver
// outputs, persist. What differs between them is the five functions and the
// three strings below — which is precisely what the 562-line switch used to
// spell out once per standard.
type receiverRunModule[Opt any, Src any, Out any] struct {
	// sourceCountKey names the source count in the run log, e.g. `road_sources`.
	sourceCountKey string

	// extractFailure and computeFailure are the run-log lines for a failure in
	// either step. They are per-standard because the log is a user-facing
	// record of what went wrong.
	extractFailure string
	computeFailure string

	parseOptions   func(map[string]string) (Opt, error)
	extract        func(modelgeojson.Model, Opt, []string) ([]Src, error)
	buildReceivers func([]Src, *geo.BBox, Opt) ([]geo.PointReceiver, results.GridLayout, error)
	compute        func(context.Context, []geo.PointReceiver, []Src, Opt, int, func(done, total int)) ([]Out, error)
	persist        func(runDir string, outputs []Out, layout results.GridLayout, sourceCount int, receivers ReceiverSet, tier framework.EvidenceTier, projection Projection) (Outputs, string, time.Time, error)
}

func (m receiverRunModule[Opt, Src, Out]) run(ctx context.Context, input Input) (Result, error) {
	options, err := m.parseOptions(input.Params)
	if err != nil {
		return Result{}, RefusedError{Err: err}
	}

	sources, err := m.extract(input.Model, options, input.Standard.SupportedSourceTypes)
	if err != nil {
		input.Log.Addf("%s: %v", m.extractFailure, err)

		return Result{}, err
	}

	// The calculation area comes off input.Model, which Input already
	// carries. Adding a field for it would be a decision about all thirteen
	// standards (see the comment on Input); this does not need one.
	receivers, layout, calcArea, err := resolveGridReceivers(input.Model, input.Receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return m.buildReceivers(sources, calcArea, options)
	})
	if err != nil {
		input.Log.Addf("failed to build receivers: %v", err)

		return Result{}, err
	}

	input.Log.Addf("%s=%d", m.sourceCountKey, len(sources))
	logReceiverCount(input.Log, input.Receivers, len(receivers), layout.Width, layout.Height)
	logGridExtent(input.Log, input.Receivers, calcArea, layout)

	workers := computeWorkers(input)

	input.Progress.Start(len(receivers))

	outputs, err := m.compute(ctx, receivers, sources, options, workers, input.Progress.Report)
	if err != nil {
		input.Log.Addf("%s: %v", m.computeFailure, err)

		return Result{}, err
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	persisted, outputHash, finishedAt, err := m.persist(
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

// stopBeforePersist is a run's last cancellation check. The compute loops
// check before each receiver, so a signal that arrives while the last one
// computes passes all of them; caught here, the run still writes no results.
//
// Persistence is not interrupted once it starts. A run asked to stop while it
// writes finishes writing and completes: the alternative is a results
// directory that is half there under a run marked failed.
func stopBeforePersist(ctx context.Context, log Log) error {
	err := ctx.Err()
	if err != nil {
		log.Addf("stopped before persisting outputs: %v", err)

		return fmt.Errorf("persist outputs: %w", err)
	}

	return nil
}

// runDummyModule is the one standard that goes through the compute engine.
// dummy-freefield is a test fixture, and it is also the only module the engine
// can currently drive — generalising that is PLAN.md Priority 7's "generalise
// the engine".
func runDummyModule(ctx context.Context, input Input) (Result, error) {
	options, err := parseDummyRunOptions(input.Params)
	if err != nil {
		return Result{}, RefusedError{Err: err}
	}

	sources, err := extractDummySources(input.Model, options.SourceEmission, input.Standard.SupportedSourceTypes)
	if err != nil {
		input.Log.Addf("failed to extract sources: %v", err)

		return Result{}, err
	}

	receivers, layout, calcArea, err := resolveGridReceivers(input.Model, input.Receivers, func(calcArea *geo.BBox) ([]geo.PointReceiver, results.GridLayout, error) {
		return buildDummyReceivers(sources, calcArea, options)
	})
	if err != nil {
		input.Log.Addf("failed to build receivers: %v", err)

		return Result{}, err
	}

	input.Log.Addf("sources=%d", len(sources))
	logReceiverCount(input.Log, input.Receivers, len(receivers), layout.Width, layout.Height)
	logGridExtent(input.Log, input.Receivers, calcArea, layout)

	engineRunner := engine.NewRunner(func(event engine.ProgressEvent) {
		if event.Stage == "compute" && event.Message == "chunk_done" {
			input.Log.AddAtf(event.Time, "stage=%s chunk=%d %d/%d", event.Stage, event.ChunkIndex, event.CompletedChunks, event.TotalChunks)

			return
		}

		input.Log.AddAtf(event.Time, "stage=%s message=%s", event.Stage, event.Message)
	})

	engineSources := make([]engine.Source, 0, len(sources))
	for _, source := range sources {
		engineSources = append(engineSources, engine.Source{
			ID:       source.ID,
			Point:    source.Point,
			Emission: source.EmissionDB,
		})
	}

	runOutput, err := engineRunner.Run(ctx, engine.RunConfig{
		RunID:          input.RunID,
		Workers:        options.Workers,
		ChunkSize:      options.ChunkSize,
		CacheDir:       input.CacheDir,
		Receivers:      receivers,
		Sources:        engineSources,
		DisableCache:   options.DisableCache,
		DeterminismTag: "dummy-freefield",
		StandardKey: engine.StandardKey{
			StandardID: input.Standard.StandardID,
			Version:    input.Standard.Version,
			Profile:    input.Standard.Profile,
		},
	})
	if err != nil {
		input.Log.Addf("engine failed: %v", err)

		return Result{}, fmt.Errorf("run compute engine: %w", err)
	}

	err = stopBeforePersist(ctx, input.Log)
	if err != nil {
		return Result{}, err
	}

	persisted, err := persistDummyRunOutputs(
		input.RunDir, runOutput, receivers, input.Receivers, layout,
		firstIndicator(input.Standard.SupportedIndicators), input.Standard.EvidenceTier, input.Projection,
	)
	if err != nil {
		input.Log.Addf("failed to persist outputs: %v", err)

		return Result{}, err
	}

	return Result{
		Outputs:    persisted,
		OutputHash: runOutput.OutputHash,
		FinishedAt: runOutput.FinishedAt,
	}, nil
}
