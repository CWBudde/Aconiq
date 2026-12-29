package run

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/io/projectfs"
)

var errRunFailed = errors.New("compute failed")

func openRun(t *testing.T) (projectfs.Store, project.Run) {
	t.Helper()

	store, err := projectfs.New(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	_, err = store.Init("Finalize", "EPSG:25832")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}

	run, _, err := store.CreateRun(projectfs.CreateRunSpec{
		ScenarioID: "default",
		Standard:   project.StandardRef{ID: "dummy-freefield", Version: "v0", Profile: "default"},
		Status:     project.RunStatusRunning,
	})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}

	return store, run
}

func runStatus(t *testing.T, store projectfs.Store) string {
	t.Helper()

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	return proj.Runs[0].Status
}

// The status waits for the manifest lock this test holds, so the closing log
// line can only be there if it was written first.
func TestAFailedRunHasItsWholeLogBeforeItsStatus(t *testing.T) {
	t.Parallel()

	store, run := openRun(t)

	unlock, err := store.LockManifest()
	if err != nil {
		t.Fatalf("lock manifest: %v", err)
	}

	finished := make(chan error, 1)

	go func() { finished <- finalizeRunFailure(store, run, []string{"started"}, errRunFailed) }()

	logPath := filepath.Join(store.Root(), filepath.FromSlash(run.LogPath))
	deadline := time.Now().Add(10 * time.Second)

	for {
		payload, readErr := os.ReadFile(logPath)
		if readErr == nil && strings.HasSuffix(string(payload), " run failed\n") {
			break
		}

		if time.Now().After(deadline) {
			unlock()
			t.Fatalf("the closing line is not in the log while the run is still open: %q, %v", payload, readErr)
		}

		time.Sleep(5 * time.Millisecond)
	}

	status := runStatus(t, store)

	unlock()

	err = <-finished
	if !errors.Is(err, errRunFailed) {
		t.Fatalf("got %v, want the run's own error", err)
	}

	if status != project.RunStatusRunning || runStatus(t, store) != project.RunStatusFailed {
		t.Fatalf("status was %q while the log was written and is %q now", status, runStatus(t, store))
	}
}

// A log that cannot be written does not leave the run open.
func TestAFailedRunHasItsStatusWithoutALog(t *testing.T) {
	t.Parallel()

	store, run := openRun(t)
	run.LogPath = "missing/run.log"

	err := finalizeRunFailure(store, run, nil, errRunFailed)
	if !errors.Is(err, errRunFailed) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want the run's error and the log's", err)
	}

	if status := runStatus(t, store); status != project.RunStatusFailed {
		t.Fatalf("status is %q", status)
	}
}
