package run

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/io/projectfs"
)

// The throttle: the first and the last report are always written, and in
// between at most one per runProgressInterval.
func TestRunProgressThrottlesBetweenTheFirstAndTheLastReport(t *testing.T) {
	t.Parallel()

	store, err := projectfs.New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	const runID = "run-throttle"

	err = os.MkdirAll(filepath.Join(store.Root(), ".noise", "runs", runID), 0o750)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	clock := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)

	var written []int

	log := newRunLog()
	progress := newRunProgress(WithProgressObserver(context.Background(), func(done, _ int) {
		written = append(written, done)
	}), store, runID, log)
	progress.now = func() time.Time { return clock }

	progress.Start(10)

	for done := 1; done <= 10; done++ {
		clock = clock.Add(400 * time.Millisecond)

		progress.Report(done, 10)
	}

	// 0 at start; then 400 ms per receiver against a one-second interval
	// writes every third (1.2 s), and 10 is written because it is the last.
	want := []int{0, 3, 6, 9, 10}
	if fmt.Sprint(written) != fmt.Sprint(want) {
		t.Fatalf("written reports = %v, want %v", written, want)
	}

	if got := len(log.all()); got != len(want) {
		t.Fatalf("log holds %d progress lines, want %d", got, len(want))
	}

	stored, ok, err := store.ReadRunProgress(runID)
	if err != nil || !ok {
		t.Fatalf("read progress: ok=%v err=%v", ok, err)
	}

	if stored.Done != 10 || stored.Total != 10 || !stored.UpdatedAt.Equal(clock) {
		t.Fatalf("stored progress = %+v", stored)
	}
}
