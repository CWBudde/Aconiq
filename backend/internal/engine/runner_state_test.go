package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo"
)

// stateWriteRecorder wraps writeRunState so a test can count and inspect
// every run-state.json write, and optionally fail selected ones.
type stateWriteRecorder struct {
	mu     sync.Mutex
	states []RunState
	fail   func(RunState) error
}

func (rec *stateWriteRecorder) write(path string, state RunState) error {
	rec.mu.Lock()
	rec.states = append(rec.states, state)
	fail := rec.fail
	rec.mu.Unlock()

	if fail != nil {
		err := fail(state)
		if err != nil {
			return err
		}
	}

	return writeRunState(path, state)
}

func (rec *stateWriteRecorder) snapshot() []RunState {
	rec.mu.Lock()
	defer rec.mu.Unlock()

	return append([]RunState(nil), rec.states...)
}

// steppingClock returns a fixed instant, advanced by step on every call. A
// zero step is a frozen clock.
type steppingClock struct {
	mu   sync.Mutex
	now  time.Time
	step time.Duration
}

func (c *steppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now
	c.now = c.now.Add(c.step)

	return now
}

func manyChunkConfig(t *testing.T, runID string, receiverCount int) RunConfig {
	t.Helper()

	receivers := make([]Receiver, 0, receiverCount)
	for i := range receiverCount {
		receivers = append(receivers, Receiver{
			ID:      "rx-" + padInt(i),
			Point:   geo.Point2D{X: float64(i % 10), Y: float64(i / 10)},
			HeightM: 4,
		})
	}

	return RunConfig{
		RunID:        runID,
		Workers:      4,
		ChunkSize:    1,
		CacheDir:     t.TempDir(),
		Receivers:    receivers,
		Sources:      []Source{{ID: "s1", Point: geo.Point2D{X: -5, Y: -5}, Emission: 90}},
		DisableCache: true,
	}
}

func newRecordingRunner(clock *steppingClock, rec *stateWriteRecorder) *Runner {
	runner := NewRunner(nil)
	runner.now = clock.Now
	runner.writeState = rec.write

	return runner
}

func readRunStateFile(t *testing.T, cfg RunConfig) RunState {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join(cfg.CacheDir, cfg.RunID, "run-state.json"))
	if err != nil {
		t.Fatalf("read run state: %v", err)
	}

	var state RunState

	err = json.Unmarshal(payload, &state)
	if err != nil {
		t.Fatalf("decode run state: %v", err)
	}

	return state
}

// With a frozen clock the throttle never opens, so a run of many chunks
// writes run-state.json for the two stage transitions (load, chunk), once for
// the last chunk, and once for the persisted terminal state - not once per
// chunk.
func TestRunStateWritesAreThrottledUnderAFrozenClock(t *testing.T) {
	t.Parallel()

	const chunks = 60

	cfg := manyChunkConfig(t, "throttle-frozen", chunks)
	rec := &stateWriteRecorder{}
	runner := newRecordingRunner(&steppingClock{now: time.Unix(1_700_000_000, 0).UTC()}, rec)

	_, err := runner.Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	states := rec.snapshot()

	wantMessages := []string{"load", "chunk", "compute", "persisted"}
	if len(states) != len(wantMessages) {
		t.Fatalf("expected %d state writes for %d chunks, got %d: %+v", len(wantMessages), chunks, len(states), states)
	}

	for i, want := range wantMessages {
		if states[i].Message != want {
			t.Fatalf("state write %d: expected message %q, got %q", i, want, states[i].Message)
		}
	}

	lastCompute := states[2]
	if lastCompute.CompletedChunks != chunks || lastCompute.TotalChunks != chunks {
		t.Fatalf("last-chunk write must report %d/%d, got %d/%d",
			chunks, chunks, lastCompute.CompletedChunks, lastCompute.TotalChunks)
	}
}

// Once the interval has elapsed between chunks, every chunk writes again: the
// throttle limits the rate, it does not drop progress.
func TestRunStateWritesFollowTheIntervalWhenTheClockAdvances(t *testing.T) {
	t.Parallel()

	const chunks = 12

	cfg := manyChunkConfig(t, "throttle-advancing", chunks)
	rec := &stateWriteRecorder{}
	clock := &steppingClock{now: time.Unix(1_700_000_000, 0).UTC(), step: defaultRunStateWriteInterval}
	runner := newRecordingRunner(clock, rec)

	_, err := runner.Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	computeWrites := 0

	for _, state := range rec.snapshot() {
		if state.Message == "compute" {
			computeWrites++
		}
	}

	if computeWrites != chunks {
		t.Fatalf("expected one compute write per chunk with the interval elapsed each time, got %d of %d", computeWrites, chunks)
	}
}

func TestFinalRunStateReportsEveryChunkCompleted(t *testing.T) {
	t.Parallel()

	const chunks = 25

	cfg := manyChunkConfig(t, "final-state", chunks)
	runner := newRecordingRunner(&steppingClock{now: time.Unix(1_700_000_000, 0).UTC()}, &stateWriteRecorder{})

	_, err := runner.Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	state := readRunStateFile(t, cfg)

	if state.Status != RunStateCompleted {
		t.Fatalf("expected completed state, got %s", state.Status)
	}

	if state.TotalChunks != chunks || state.CompletedChunks != state.TotalChunks {
		t.Fatalf("expected %d/%d chunks, got %d/%d", chunks, chunks, state.CompletedChunks, state.TotalChunks)
	}

	assertNoTemporaryFiles(t, cfg.CacheDir)
}

var errInjectedStateWrite = errors.New("injected run-state write failure")

func TestFailingFinalRunStateWriteIsReturned(t *testing.T) {
	t.Parallel()

	cfg := manyChunkConfig(t, "final-write-fails", 8)
	rec := &stateWriteRecorder{fail: func(state RunState) error {
		if state.Status == RunStateCompleted {
			return errInjectedStateWrite
		}

		return nil
	}}
	runner := newRecordingRunner(&steppingClock{now: time.Unix(1_700_000_000, 0).UTC()}, rec)

	_, err := runner.Run(context.Background(), cfg)
	if !errors.Is(err, errInjectedStateWrite) {
		t.Fatalf("expected the failed final state write to surface, got %v", err)
	}
}

// A canceled run already returns context.Canceled; a failure to record the
// canceled state is joined to it rather than dropped.
func TestFailingCanceledRunStateWriteIsJoined(t *testing.T) {
	t.Parallel()

	cfg := manyChunkConfig(t, "cancel-write-fails", 200)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var once sync.Once

	cfg.OnReceiverComputed = func(string) { once.Do(cancel) }

	rec := &stateWriteRecorder{fail: func(state RunState) error {
		if state.Status == RunStateCanceled {
			return errInjectedStateWrite
		}

		return nil
	}}
	runner := newRecordingRunner(&steppingClock{now: time.Unix(1_700_000_000, 0).UTC()}, rec)

	_, err := runner.Run(ctx, cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if !errors.Is(err, errInjectedStateWrite) {
		t.Fatalf("expected the failed canceled-state write to be joined, got %v", err)
	}
}

// The same for a run that fails: the compute error stays the primary one, and
// the state-write error rides along.
func TestFailingFailedRunStateWriteIsJoined(t *testing.T) {
	t.Parallel()

	cfg := manyChunkConfig(t, "failed-write-fails", 8)
	cfg.DisableCache = false

	// A directory where the first chunk's run-local cache file must go makes
	// that chunk's write fail, which fails the run.
	blocker := filepath.Join(cfg.CacheDir, cfg.RunID, "chunks", "chunk-000000.json")

	err := os.MkdirAll(blocker, 0o750)
	if err != nil {
		t.Fatalf("create blocker: %v", err)
	}

	err = os.WriteFile(filepath.Join(blocker, "keep"), []byte("x"), 0o600)
	if err != nil {
		t.Fatalf("populate blocker: %v", err)
	}

	rec := &stateWriteRecorder{fail: func(state RunState) error {
		if state.Status == RunStateFailed {
			return errInjectedStateWrite
		}

		return nil
	}}
	runner := newRecordingRunner(&steppingClock{now: time.Unix(1_700_000_000, 0).UTC()}, rec)

	_, err = runner.Run(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected the run to fail")
	}

	if errors.Is(err, context.Canceled) {
		t.Fatalf("expected a compute failure, not a cancellation: %v", err)
	}

	if !errors.Is(err, errInjectedStateWrite) {
		t.Fatalf("expected the failed failed-state write to be joined, got %v", err)
	}
}
