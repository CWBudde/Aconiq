package cli

import (
	"errors"
	"os"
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
