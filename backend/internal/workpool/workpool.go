// Package workpool walks a list of receivers over several goroutines and hands
// back exactly what one goroutine would have.
//
// It is for the walks the standards share: every item is computed on its own,
// from inputs nobody writes, and nothing is summed across items. Which
// goroutine computes an item then changes no floating-point operation and no
// operand, so the result is the serial walk's to the bit, not merely close to
// it. That is what docs/policies/determinism.md asks of a parallel reduction,
// which here comes down to a concatenation in input order.
//
// The split is partition's, and so the one a run-time estimate replays
// (runestimate.SchedulePull).
package workpool

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/aconiq/backend/internal/partition"
)

// DefaultWorkers is how many goroutines a run uses when the caller does not say.
//
// GOMAXPROCS rather than NumCPU, so a container's CPU limit and a GOMAXPROCS
// set by hand are both honoured. Under js/wasm it is 1, which is how the
// browser build never enters the pool: the work would move behind a scheduler
// without ever running on a second thread, and the only real parallelism a
// browser has is more Workers, each with its own instance.
func DefaultWorkers() int {
	return runtime.GOMAXPROCS(0)
}

// Resolve turns a requested worker count into a goroutine count.
//
// Zero means "decide for me", which is DefaultWorkers. A negative value is read
// the same way rather than refused: it is a typo, not an instruction, and
// failing a run over it would be the least useful possible response to one.
//
// One is honoured exactly, because it is how a reader reproduces a run on a
// single goroutine to check that the pool did not change the answer.
func Resolve(requested int) int {
	if requested > 0 {
		return requested
	}

	return DefaultWorkers()
}

// Func computes the item at index.
type Func[R any] func(index int) (R, error)

// Walk computes the items 0 to total-1 over the given number of goroutines and
// returns their results in index order, or the error of the lowest index that
// failed and no results.
//
// newWorker is called once per goroutine, on it, and returns the function that
// goroutine computes its items with. State a worker keeps from one item to the
// next — scratch buffers, index cursors — belongs in that closure; everything
// else compute reads must be left alone by every worker.
//
// # The error is the serial walk's
//
// A serial walk stops at its first bad item, so what it reports does not depend
// on anything but the input. The pool reports the same one, whichever goroutine
// meets a bad item first. Chunks are claimed in ascending order, so by the time
// an item fails, every lower one is computed or claimed; and a worker gives up
// only on items above the lowest failure known, so the lower ones are all still
// computed, and a lower failure among them replaces it.
//
// The pool knows nothing of contexts: compute checks its own and returns the
// error, which ends the walk like any other. A cancellation reaches every worker at
// its next item, or sooner if compute checks inside one.
//
// # Progress
//
// progress, if not nil, is told (items done, total) after each item. The calls
// never overlap and done grows by one from call to call, so a walk that
// succeeds ends with exactly one call of done == total. It is called from the
// workers' goroutines and holds them up for as long as it takes. No item reads
// it, so it cannot move a result.
//
// # Panics
//
// A panic in compute reaches the caller of Walk, as it would without the pool,
// instead of ending the process from a goroutine nobody can recover on. It counts
// as a failure of the item it happened at: an item below it that fails is what
// the serial walk would have stopped at, so that error is returned instead.
// From a worker goroutine it is raised as a *PanicError, because the caller's
// own stack does not show where it happened.
//
// With one worker, or items for only one, everything runs on the calling
// goroutine, as a plain loop.
func Walk[R any](total, workers int, newWorker func() Func[R], progress func(done, total int)) ([]R, error) {
	if total <= 0 {
		return nil, nil
	}

	w := &walk[R]{
		results:  make([]R, total),
		chunks:   partition.Over(total, partition.Size(total, workers)),
		progress: progress,
	}
	w.failedAt.Store(int64(total))

	if workers <= 1 || len(w.chunks) <= 1 {
		w.work(newWorker(), new(int))
	} else {
		w.spawn(min(workers, len(w.chunks)), newWorker)
	}

	if w.err != nil {
		return nil, w.err
	}

	return w.results, nil
}

// walk is one call of Walk.
type walk[R any] struct {
	results []R
	chunks  []partition.Chunk

	// claimed counts the chunks handed out, in index order.
	claimed atomic.Int64

	// failedAt is the lowest index that failed so far, or the item count. It is
	// written under mu, with err, and read without it: a worker that misses the
	// newest value computes an item too many.
	failedAt atomic.Int64

	mu       sync.Mutex
	err      error
	done     int
	progress func(done, total int)
}

// PanicError is what Walk panics with when compute panicked on a worker
// goroutine: the value it panicked with, and that goroutine's stack.
type PanicError struct {
	Value any
	Stack []byte
}

func (p *PanicError) Error() string {
	return fmt.Sprintf("%v\n\nin a worker goroutine:\n%s", p.Value, p.Stack)
}

// Unwrap returns the value if it is an error, for errors.Is and errors.As.
func (p *PanicError) Unwrap() error {
	err, _ := p.Value.(error)

	return err
}

func (w *walk[R]) spawn(workers int, newWorker func() Func[R]) {
	var wg sync.WaitGroup

	for range workers {
		wg.Go(func() {
			// Below every item, for a panic in newWorker: the serial walk calls it
			// before it computes anything.
			at := -1

			defer func() {
				value := recover()
				if value != nil {
					w.fail(at, &PanicError{Value: value, Stack: debug.Stack()})
				}
			}()

			w.work(newWorker(), &at)
		})
	}

	wg.Wait()

	var panicked *PanicError
	if errors.As(w.err, &panicked) {
		panic(panicked)
	}
}

// work computes chunks until there are none left below the lowest failure.
//
// Workers claim chunks rather than being dealt a share each. A receiver grid is
// not uniformly expensive — a receiver beside the source walks more of it than
// one at the far corner — so a static split hands whoever drew the near rows
// several times the work and the run waits for it. Who computes a chunk cannot
// affect the output, because every result goes to its own index.
//
// at is kept at the item being computed, for whoever recovers a panic.
func (w *walk[R]) work(compute Func[R], at *int) {
	for {
		next := int(w.claimed.Add(1)) - 1
		if next >= len(w.chunks) {
			return
		}

		for i := w.chunks[next].Start; i < w.chunks[next].End; i++ {
			if int64(i) > w.failedAt.Load() {
				return
			}

			*at = i

			result, err := compute(i)
			if err != nil {
				w.fail(i, err)

				return
			}

			w.results[i] = result
			w.report()
		}
	}
}

func (w *walk[R]) fail(index int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if int64(index) < w.failedAt.Load() {
		w.failedAt.Store(int64(index))
		w.err = err
	}
}

func (w *walk[R]) report() {
	if w.progress == nil {
		return
	}

	// Under the lock, which is what keeps the sequence monotone: two workers
	// finishing at once could otherwise report 7 after 8.
	w.mu.Lock()
	defer w.mu.Unlock()

	w.done++
	w.progress(w.done, len(w.results))
}
