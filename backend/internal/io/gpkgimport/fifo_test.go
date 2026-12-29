//go:build unix

package gpkgimport

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Opening a named pipe waits for a writer that may never come.
func TestANamedPipeIsRefusedWithoutWaiting(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "input.gpkg")

	err := syscall.Mkfifo(path, 0o600)
	if err != nil {
		t.Skipf("no named pipes here: %v", err)
	}

	refused := make(chan error, 1)

	go func() {
		_, readErr := ListLayersContext(t.Context(), path)
		refused <- readErr
	}()

	select {
	case err = <-refused:
	case <-time.After(30 * time.Second):
		t.Fatal("the read waits for a writer")
	}

	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("got %v, want a refusal", err)
	}
}
