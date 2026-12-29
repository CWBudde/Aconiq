package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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

// The folder of an export made in the same second belongs to that export.
func TestAnExistingBundleFolderIsNotTakenForANewOne(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	bundleDir := filepath.Join(root, "exports", "run-1")

	for _, want := range []bool{true, false} {
		created, err := createBundleDir(filepath.Dir(bundleDir), bundleDir)
		if err != nil || created != want {
			t.Fatalf("created = %t, %v, want %t", created, err, want)
		}
	}

	file := filepath.Join(root, "file")

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	_, err = createBundleDir(file, filepath.Join(file, "run-1"))
	if err == nil || errors.Is(err, os.ErrExist) {
		t.Fatalf("got %v, want a folder that cannot be made", err)
	}
}
