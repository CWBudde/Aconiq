package run

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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

func readRunLog(t *testing.T, store projectfs.Store, run project.Run) string {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join(store.Root(), filepath.FromSlash(run.LogPath)))
	if err != nil {
		t.Fatalf("read run log: %v", err)
	}

	return string(payload)
}

func runStatus(t *testing.T, store projectfs.Store) string {
	t.Helper()

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	return proj.Runs[0].Status
}

// Whoever sees the terminal status may read the log at once. A manifest that
// cannot be replaced shows that the log is whole before the status is saved.
func TestAFailedRunHasItsWholeLogBeforeItsStatus(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits do not make a folder read-only on Windows")
	}

	store, run := openRun(t)
	control := filepath.Join(store.Root(), ".noise")

	err := os.Chmod(control, 0o500)
	if err != nil {
		t.Fatalf("chmod: %v", err)
	}

	t.Cleanup(func() { _ = os.Chmod(control, 0o750) })

	err = finalizeRunFailure(store, run, []string{"started"}, errRunFailed)
	if !errors.Is(err, errRunFailed) {
		t.Fatalf("got %v, want the run's own error", err)
	}

	if runStatus(t, store) == project.RunStatusFailed {
		t.Skip("running with privileges that ignore a read-only directory")
	}

	if log := readRunLog(t, store, run); !strings.HasSuffix(log, " run failed\n") {
		t.Fatalf("the closing line is not in the log: %q", log)
	}
}

// A sweep for interrupted runs holds the manifest lock while it notes the
// interruption and saves the status. The log must not change under it, or the
// note ends up behind the closing line of a run that was not interrupted.
func TestTheClosingLogWaitsForTheManifestLock(t *testing.T) {
	t.Parallel()

	store, run := openRun(t)
	before := readRunLog(t, store, run)

	unlock, err := store.LockManifest()
	if err != nil {
		t.Fatalf("lock manifest: %v", err)
	}

	finished := make(chan error, 1)

	go func() { finished <- finalizeRunFailure(store, run, []string{"started"}, errRunFailed) }()

	time.Sleep(200 * time.Millisecond)

	during := readRunLog(t, store, run)

	unlock()

	err = <-finished
	if !errors.Is(err, errRunFailed) {
		t.Fatalf("got %v, want the run's own error", err)
	}

	if during != before {
		t.Fatalf("the log was written without the lock: %q", during)
	}

	if log := readRunLog(t, store, run); !strings.HasSuffix(log, " run failed\n") || runStatus(t, store) != project.RunStatusFailed {
		t.Fatalf("log %q, status %q", log, runStatus(t, store))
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
