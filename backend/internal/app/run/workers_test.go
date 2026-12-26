package run

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards"
	"github.com/aconiq/backend/internal/standards/framework"
)

// The worker count is not recorded in provenance, because no result depends on
// it. This is what that rests on: every registered standard writes the same
// levels, to the byte, whether one goroutine computed them or several.
func TestResultsDoNotDependOnTheWorkers(t *testing.T) {
	t.Parallel()

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("new standards registry: %v", err)
	}

	for _, descriptor := range registry.List() {
		t.Run(descriptor.ID, func(t *testing.T) {
			t.Parallel()

			store := projectOverModel(t, registryRunModels[descriptor.ID]...)

			req := NewRequest()
			req.CacheDir = filepath.Join(store.Root(), ".noise", "cache")
			req.StandardID = descriptor.ID
			req.Experimental = descriptor.EvidenceTier == framework.EvidenceTierScaffold
			req.Workers = 1

			// The fixture's engine takes its workers as a parameter, and would
			// answer the later runs from the chunk cache.
			dummy := descriptor.EvidenceTier == framework.EvidenceTierTestFixture
			if dummy {
				req.Params = map[string]string{"workers": "1", "chunk_size": "3", "disable_cache": "true"}
			}

			serial, files := levelFiles(t, store, req)
			if len(files) < 2 {
				t.Fatalf("the run wrote no level files: %v", files)
			}

			for _, workers := range []int{2, 3, 16} {
				req.Workers = workers

				if dummy {
					req.Params["workers"] = "4"
				}

				parallel, parallelFiles := levelFiles(t, store, req)
				if parallel != serial || !slices.Equal(files, parallelFiles) {
					t.Errorf("%d workers: output hash %s and files\n%s\none worker: %s and\n%s", workers,
						parallel, strings.Join(parallelFiles, "\n"), serial, strings.Join(files, "\n"))
				}
			}
		})
	}
}

// levelFiles runs req and returns its output hash and, sorted by name, the
// digest of every file that holds nothing but results: tables and rasters. The
// run summary and the raster sidecar name the run and its time.
func levelFiles(t *testing.T, store projectfs.Store, req Request) (string, []string) {
	t.Helper()

	resolved, err := Resolve(req)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	result := executeResolved(t, store, resolved)

	dir := filepath.Join(store.Root(), filepath.FromSlash(result.ResultsPath))

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read results: %v", err)
	}

	var files []string

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".csv") && !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}

		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}

		sum := sha256.Sum256(content)
		files = append(files, entry.Name()+" "+hex.EncodeToString(sum[:]))
	}

	return result.OutputHash, files
}
