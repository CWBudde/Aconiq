package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A traffic table that cannot be merged is refused before the model it goes
// with is imported.
func TestImportWithAnEmptyTrafficTableImportsNothing(t *testing.T) {
	t.Parallel()

	projectDir := emptyProject(t)
	writeProjectFile(t, projectDir, "m.geojson", facadeModel(facadeRoad))
	writeProjectFile(t, projectDir, "t.csv", "feature_id,speed\n")

	err := runCLI("--project", projectDir, "import", "--input", "m.geojson", "--traffic", "t.csv")
	if err == nil {
		t.Fatal("the empty table was accepted")
	}

	_, statErr := os.Stat(openStore(t, projectDir).ModelArtifactPaths().Normalized)
	if !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the model was imported although the import was refused: %v", statErr)
	}
}

// Only the imported model tells that a traffic table names none of its
// features. The rest of the import is done all the same.
func TestImportWithUnknownTrafficIDsStillImportsTheTerrain(t *testing.T) {
	t.Parallel()

	projectDir := emptyProject(t)
	writeProjectFile(t, projectDir, "m.geojson", facadeModel(facadeRoad))
	writeProjectFile(t, projectDir, "t.csv", "feature_id,speed\nnope,50\n")
	writeFlatGeoTIFF(t, filepath.Join(projectDir, "dtm.tif"), 4, 4, 0, 0, 10, 50)

	err := runCLI("--project", projectDir, "import", "--input", "m.geojson", "--traffic", "t.csv", "--terrain", "dtm.tif")
	if !errors.Is(err, errNoTrafficMatch) {
		t.Fatalf("got %v, want the traffic table refused", err)
	}

	for _, name := range []string{storedTerrainPath, ".noise/model/model.normalized.geojson"} {
		_, statErr := os.Stat(filepath.Join(projectDir, filepath.FromSlash(name)))
		if statErr != nil {
			t.Errorf("not imported: %v", statErr)
		}
	}
}
