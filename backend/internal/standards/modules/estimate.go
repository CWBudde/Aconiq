package modules

import (
	"context"
	"fmt"

	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// noEstimate is the Estimate of a standard that cannot say what a run will
// cost. "No estimate available" is the truthful answer for a module whose cost
// nobody has measured — not an error, and not a guess.
func noEstimate(standardID string) func(context.Context, Input, runestimate.Options) (runestimate.Estimate, error) {
	return func(context.Context, Input, runestimate.Options) (runestimate.Estimate, error) {
		return runestimate.Unavailable(standardID, fmt.Sprintf(
			"no estimate available: %s has no kernel probe, so nothing has measured what its receivers cost", standardID,
		)), nil
	}
}

// estimateRLS19RoadRun probes the RLS-19 run prepareRLS19RoadRun describes, on
// the worker count and the chunk schedule computeRLS19RoadReceivers would
// use.
func estimateRLS19RoadRun(ctx context.Context, input Input, opts runestimate.Options) (runestimate.Estimate, error) {
	run, err := prepareRLS19RoadRun(input)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	opts.Workers = resolveComputeWorkers(input.Workers)
	opts.Schedule = runestimate.SchedulePull

	estimate, err := rls19road.Estimate(ctx, run.receivers, run.roadSources, run.barriers, run.config, opts)
	if err != nil {
		return runestimate.Estimate{}, fmt.Errorf("estimate RLS-19 run: %w", err)
	}

	return estimate, nil
}

// estimateISO9613Run probes the ISO 9613-2 run prepareISO9613Run describes.
// The run walks its receivers on one goroutine, so iso9613.Estimate prices it
// on one worker whatever --workers says.
func estimateISO9613Run(ctx context.Context, input Input, opts runestimate.Options) (runestimate.Estimate, error) {
	run, err := prepareISO9613Run(input)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	estimate, err := iso9613.Estimate(ctx, run.receivers, run.sources, run.config, opts)
	if err != nil {
		return runestimate.Estimate{}, fmt.Errorf("estimate ISO 9613-2 run: %w", err)
	}

	return estimate, nil
}

// estimateSchall03Run probes the Schall 03 run prepareSchall03Run describes,
// on the chain its engine resolves to. Both chains walk their receivers on one
// goroutine, so either estimate prices one worker whatever --workers says.
func estimateSchall03Run(ctx context.Context, input Input, opts runestimate.Options) (runestimate.Estimate, error) {
	options, err := parseSchall03RunOptions(input.Params)
	if err != nil {
		return runestimate.Estimate{}, RefusedError{Err: err}
	}

	run, err := prepareSchall03Run(input, options)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	var estimate runestimate.Estimate

	if run.result.Engine == schall03.EngineNormative {
		estimate, err = schall03.EstimateNormative(ctx, run.normativeReceivers, run.scene, opts)
	} else {
		estimate, err = schall03.EstimatePreview(ctx, run.previewReceivers, run.railSources, run.previewConfig, schall03.BuiltinDataPack(), opts)
	}

	if err != nil {
		return runestimate.Estimate{}, fmt.Errorf("estimate Schall 03 %s run: %w", run.result.Engine, err)
	}

	return estimate, nil
}
