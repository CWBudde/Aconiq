package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/app/projectio"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/iso9613"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// runEstimator prices one standard's run: it prepares what the run would
// prepare and probes it, computing no result.
type runEstimator func(context.Context, runModuleInput, runestimate.Options) (runestimate.Estimate, error)

// runEstimatorTable holds the standards that can say what a run will cost.
// A standard missing here answers "no estimate available", which is the
// truthful answer for a module whose cost nobody has measured — not an error,
// and not a guess.
var runEstimatorTable = map[string]runEstimator{
	rls19road.StandardID: estimateRLS19RoadRun,
	iso9613.StandardID:   estimateISO9613Run,
	schall03.StandardID:  estimateSchall03Run,
}

// estimateRLS19RoadRun probes the RLS-19 run prepareRLS19RoadRun describes, on
// the worker count and the chunk schedule computeRLS19RoadReceivers would
// use.
func estimateRLS19RoadRun(ctx context.Context, input runModuleInput, opts runestimate.Options) (runestimate.Estimate, error) {
	run, err := prepareRLS19RoadRun(input)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	opts.Workers = resolveComputeWorkers(input.workers)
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
func estimateISO9613Run(ctx context.Context, input runModuleInput, opts runestimate.Options) (runestimate.Estimate, error) {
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
func estimateSchall03Run(ctx context.Context, input runModuleInput, opts runestimate.Options) (runestimate.Estimate, error) {
	options, err := parseSchall03RunOptions(input.params)
	if err != nil {
		return runestimate.Estimate{}, beforeRunError{err: err}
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

// Estimate prices a resolved request: the run's own pipeline up to the
// prepared scene, then a probe — and no run.
//
// It makes every refusal Execute makes before its first receiver, and in
// the same words, because it calls the same functions: loadRunInputs,
// reviewRunSources, resolveRunReceivers and the standard's own preparation.
// What it never calls is store.CreateRun, so the manifest, the runs directory
// and the logs are left exactly as they were. The run log the preparation
// writes to is an in-memory one that is dropped.
//
// budget is the probe's wall-clock budget. It is not part of the request, for
// it says nothing about the run.
func Estimate(ctx context.Context, store projectfs.Store, resolved Resolved, budget time.Duration) (runestimate.Estimate, error) {
	req, standard, params := resolved.request, resolved.Standard, resolved.params

	proj, err := store.Load()
	if err != nil {
		return runestimate.Estimate{}, fmt.Errorf("load project manifest: %w", err)
	}

	modelPath := projectio.ResolvePath(store.Root(), req.ModelPath)

	inputs, err := loadRunInputs(store, proj, standard.StandardID, modelPath, projectio.RelativePath(store.Root(), modelPath))
	if err != nil {
		return runestimate.Estimate{}, err
	}

	// The run's gates, in the run's order: an estimate of a run that would be
	// refused is refused in the same words.
	inputs, _, err = reviewRunSources(inputs, standard, params, req.Facade.AllowUnconfirmed)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	receivers, err := resolveRunReceivers(req.ReceiverMode, req.Facade, standard, inputs.model)
	if err != nil {
		return runestimate.Estimate{}, err
	}

	estimator, ok := runEstimatorTable[standard.StandardID]
	if !ok {
		return runestimate.Unavailable(standard.StandardID, fmt.Sprintf(
			"no estimate available: %s has no kernel probe, so nothing has measured what its receivers cost", standard.StandardID,
		)), nil
	}

	estimate, err := estimator(ctx, runModuleInput{
		standard:   standard,
		params:     params,
		model:      inputs.model,
		terrain:    inputs.terrain,
		receivers:  receivers,
		workers:    req.Workers,
		cacheDir:   req.CacheDir,
		log:        newRunLog(),
		projection: inputs.projection,
	}, runestimate.Options{Budget: budget})
	if err != nil {
		var before beforeRunError
		if errors.As(err, &before) {
			return runestimate.Estimate{}, before.err
		}

		return runestimate.Estimate{}, err
	}

	return estimate, nil
}
