package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/atomicfile"
)

// An export that fails leaves nothing behind that the manifest does not list,
// at whichever step it fails.
func TestAFailedExportLeavesNoFolder(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		project func(t *testing.T) string
		args    []string
	}{
		"unknown format":                 {projectWithRun, []string{"--format", "nope"}},
		"unknown CRS":                    {projectWithRun, []string{"--target-crs", "nope"}},
		"second format without a raster": {projectWithRun, []string{"--format", "gpkg,geotiff"}},
		"damaged results":                {projectWithDamagedResults, []string{"--skip-report", "--format", "gpkg"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			projectDir := c.project(t)

			err := runCLI(append([]string{"--project", projectDir, "export"}, c.args...)...)
			if err == nil {
				t.Fatal("the export did not fail")
			}

			entries, err := os.ReadDir(filepath.Join(projectDir, ".noise", "exports"))
			if err != nil || len(entries) != 0 {
				t.Fatalf("the failed export left %v, %v", entries, err)
			}
		})
	}
}

// Two exports in the same second must not share a folder: the one that fails
// would remove the bundle of the other.
func TestEachExportHasAFolderOfItsOwn(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outRoot := filepath.Join(root, "exports")

	for _, want := range []string{"run-1", "run-1-2", "run-1-3"} {
		exportID, bundleDir, err := createBundleDir(outRoot, "run-1")
		if err != nil || exportID != want || bundleDir != filepath.Join(outRoot, want) {
			t.Fatalf("got %q at %q, %v, want %q", exportID, bundleDir, err, want)
		}

		_, err = os.Stat(bundleDir)
		if err != nil {
			t.Fatalf("the folder was not made: %v", err)
		}
	}

	file := filepath.Join(root, "file")

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	_, _, err = createBundleDir(file, "run-1")
	if err == nil {
		t.Fatal("a folder was made below a file")
	}
}

// The error of a failed PDF names a file of the bundle, and the reports are
// finished by then.
func TestAFailedPDFKeepsTheReports(t *testing.T) {
	projectDir := projectWithRun(t)

	t.Setenv("PATH", t.TempDir())

	err := runCLI("--project", projectDir, "export", "--pdf")
	if err == nil {
		t.Fatal("the export did not fail without typst")
	}

	sources, err := filepath.Glob(filepath.Join(projectDir, ".noise", "exports", "*", "report.typ"))
	if err != nil || len(sources) != 1 {
		t.Fatalf("the Typst source is gone: %v, %v", sources, err)
	}
}

// The manifest lists the bundle already when only its flush failed.
func TestABundleTheManifestListsIsKept(t *testing.T) {
	t.Parallel()

	if !keepsFailedBundle(fmt.Errorf("save: %w", atomicfile.ErrNotFlushed)) {
		t.Fatal("the bundle would be removed")
	}
}
