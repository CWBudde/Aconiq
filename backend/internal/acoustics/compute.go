package acoustics

import (
	"context"
	"errors"
	"fmt"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/workpool"
)

// PeriodLevelsFunc computes the day/evening/night levels one receiver sees from
// a module's own source type. It is what ComputeReceiverOutputs delegates the
// acoustics to: everything the modules share is the walk around it.
type PeriodLevelsFunc[S any] func(receiver geo.PointReceiver, sources []S) (PeriodLevels, error)

// ComputeReceiverOutputs walks receivers in the order given, validates each one
// and pairs it with the END indicators periodLevels computes for it.
//
// The order of the result is the order of receivers, and nothing about the walk
// depends on the source type, so every module reporting the END set can share
// it: the generic parameter exists only so that each module keeps passing its
// own typed slice rather than an []any.
//
// A receiver without an ID or with non-finite coordinates fails the whole
// batch. Reporting a level for a receiver that cannot be identified, or that
// sits nowhere, would put a number into a receiver table that no consumer can
// trace back to a place.
//
// The context is checked before each receiver, so a cancellation stops the
// walk within one receiver's work and returns ctx.Err() with no outputs. The
// check reads no number the walk computes, so it cannot move a level.
func ComputeReceiverOutputs[S any](
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []S,
	periodLevels PeriodLevelsFunc[S],
) ([]ReceiverOutput, error) {
	return ComputeReceiverOutputsProgress(ctx, receivers, sources, periodLevels, 1, nil)
}

// ComputeReceiverOutputsProgress is ComputeReceiverOutputs that also reports
// (receivers done, receivers in total) after each receiver it has computed —
// the shape iso9613.ComputeReceiverOutputsProgress and rls19/road.ProgressFunc
// document: never before the first receiver has completed, done increasing by
// one from call to call, and exactly one call with done == total on a walk
// that succeeds. A walk that fails or is cancelled stops reporting at the last
// receiver it completed. A nil progress reports nothing.
//
// workers is how many goroutines walk the receivers, one meaning the calling
// one. Neither it nor the report can move a level: receivers are independent
// of each other and nothing in the walk reads the report, so the outputs — and
// the error of a walk that fails — are those ComputeReceiverOutputs returns,
// bit for bit (workpool.Walk). periodLevels is called from every worker and
// must write nothing the others read. The reports never overlap, but on more
// than one worker they come from the workers' goroutines.
func ComputeReceiverOutputsProgress[S any](
	ctx context.Context,
	receivers []geo.PointReceiver,
	sources []S,
	periodLevels PeriodLevelsFunc[S],
	workers int,
	progress func(done, total int),
) ([]ReceiverOutput, error) {
	if len(receivers) == 0 {
		return nil, errors.New("at least one receiver is required")
	}

	compute := func(index int) (ReceiverOutput, error) {
		receiver := receivers[index]

		err := ctx.Err()
		if err != nil {
			return ReceiverOutput{}, fmt.Errorf("compute receiver %q: %w", receiver.ID, err)
		}

		if receiver.ID == "" {
			return ReceiverOutput{}, errors.New("receiver id is required")
		}

		if !receiver.Point.IsFinite() {
			return ReceiverOutput{}, fmt.Errorf("receiver %q coordinates are not finite", receiver.ID)
		}

		levels, err := periodLevels(receiver, sources)
		if err != nil {
			return ReceiverOutput{}, err
		}

		return ReceiverOutput{
			Receiver:   receiver,
			Indicators: levels.ToReceiverIndicators(),
		}, nil
	}

	outputs, err := workpool.Walk(len(receivers), workers, func() workpool.Func[ReceiverOutput] { return compute }, progress)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	return outputs, nil
}
