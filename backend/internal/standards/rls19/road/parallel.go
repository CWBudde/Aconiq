package road

import (
	"context"
	"fmt"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/workpool"
)

// ComputeReceiverOutputsParallel computes exactly what ComputeReceiverOutputs
// computes, over the given number of goroutines.
//
// Same outputs in the same order, same refusal in the same words; only the
// wall clock differs.
//
// # Why this is bit-identical rather than merely close
//
// There is no reduction across receivers anywhere in RLS-19. A receiver's
// level is the energy sum (acoustics.EnergyAccumulator) of that receiver's own
// contributions, in the scene's source-and-Teilstück order, and no split touches that order. So this
// changes no floating-point operation and no floating-point operand — only
// which goroutine executes an unchanged sequence. That is a stronger claim
// than the usual "the partition is deterministic", and it is the reason
// docs/policies/determinism.md's "stable reduction tree" reduces here to a
// concatenation.
//
// The Scene is shared read-only. It is written once, in prepareScene, and its
// two spatial indexes are immutable after their fill; every mutable cursor
// lives on a pathScratch, and Scene.ComputeReceivers makes one per call. That
// division is not new — pathScratch's doc comment already states that a Scene
// "can be shared between goroutines; this cannot" — this is the first caller
// to rely on it.
//
// # Refusals
//
// Every refusal is decided before the first receiver is computed.
// PrepareSceneFor reproduces the lazily-prepared walk's wording for a bad
// scene, and ValidateReceivers then makes every receiver-shaped refusal in
// input order. workpool.Walk would report the same receiver, but only once the
// walk got there, which on a dense scene is hours in.
//
// workers <= 1 delegates and allocates no goroutine, no channel and no chunk
// list. That is the js/wasm path, and it is a runtime branch rather than a
// build tag so that the pool is compiled — and therefore type-checked and
// vetted — on every target rather than only where it runs.
func ComputeReceiverOutputsParallel(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
	workers int,
) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsParallelProgress(ctx, receivers, sources, barriers, cfg, workers, nil)
}

// ComputeReceiverOutputsParallelProgress is ComputeReceiverOutputsParallel
// with a progress report, on the terms ProgressFunc states. A nil progress is
// ComputeReceiverOutputsParallel exactly.
//
// # Per receiver, not per chunk
//
// The report comes after every receiver rather than at chunk boundaries,
// because a chunk can be a very long time. partition.Size hands 130 receivers
// over 12 workers out as chunks of 10, and on a building-dense city extract a
// receiver costs minutes of CPU — so a chunk-boundary report would first
// arrive the better part of an hour into the run, which is indistinguishable
// from a hung one. Counting receivers needs nothing from the partition: it is
// the one number every chunk can add to without knowing where it sits.
//
// # Why progress cannot move a result
//
// The counter is written by the walk and read by nothing in it. The partition
// is still partition.Size's — a pure function of two integers, which never
// sees the clock a progress consumer is free to read — and every output still
// goes to its receiver's own place. TestProgressLeavesTheParallelOutputsBitIdentical pins that
// with and without a progress func, at every worker count the other tests
// use.
func ComputeReceiverOutputsParallelProgress(
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []RoadSource,
	barriers []Barrier,
	cfg PropagationConfig,
	workers int,
	progress ProgressFunc,
) ([]ReceiverOutput, error) {
	if workers <= 1 || len(receivers) <= 1 {
		return computeReceiverOutputsCounted(
			ctx, receivers, sources, barriers, cfg, newProgressCounter(len(receivers), progress),
		)
	}

	// The sequential walk checks ctx before receiver 0, ahead of the scene;
	// checking here keeps a cancelled run's answer the same in both, and spares
	// preparing a scene nobody will walk.
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("compute receiver %q: %w", receivers[0].ID, err)
	}

	// Order matters between these two, and it is the sequential walk's order.
	// computeReceivers checks receiver 0, then prepares the scene, then walks
	// — so a scene that cannot be prepared outranks a bad receiver further
	// down the list, and PrepareSceneFor is what reproduces that wording.
	// Only once the scene is good are the remaining refusals purely
	// receiver-shaped, and only then can ValidateReceivers report them in the
	// order the sequential walk would have.
	scene, err := PrepareSceneForContext(ctx, receivers, sources, barriers, cfg)
	if err != nil {
		return nil, err
	}

	if err := ValidateReceivers(receivers, cfg); err != nil {
		return nil, err
	}

	// One walker per worker for the worker's lifetime, so the receiver-side
	// tables are built once per worker, not per receiver. The walk's own report
	// is workpool's, so the walker counts nothing.
	outputs, err := workpool.Walk(len(receivers), workers, func() workpool.Func[ReceiverOutput] {
		walker := scene.NewWalker()

		return func(index int) (ReceiverOutput, error) {
			computed, err := walker.ComputeReceiversContext(ctx, receivers[index:index+1], cfg)
			if err != nil {
				return ReceiverOutput{}, err
			}

			return computed[0], nil
		}
	}, progress)

	// A caller who gave up wants to hear that, and not whichever receiver
	// happened to notice the cancellation on its way past.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("%w", ctxErr)
	}

	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	return outputs, nil
}
