package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aconiq/backend/internal/app/projectio"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/runestimate"
	"github.com/aconiq/backend/internal/standards/modules"
)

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

	estimate, err := inputs.module.Estimate(ctx, modules.Input{
		Standard:   standard,
		Params:     params,
		Model:      inputs.model,
		Terrain:    inputs.terrain,
		Receivers:  receivers,
		Workers:    req.Workers,
		CacheDir:   req.CacheDir,
		Log:        newRunLog(),
		Projection: inputs.projection,
	}, runestimate.Options{Budget: budget})
	if err != nil {
		var refused modules.RefusedError
		if errors.As(err, &refused) {
			return runestimate.Estimate{}, refused.Err
		}

		return runestimate.Estimate{}, classifyRefusedInput(fmt.Errorf("%w", err))
	}

	return estimate, nil
}
