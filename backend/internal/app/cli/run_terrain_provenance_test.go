package cli

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/app/run"
	"github.com/aconiq/backend/internal/domain/project"
	"github.com/aconiq/backend/internal/io/projectfs"
)

const terrainProvenanceModel = `{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {"id": "rd-1", "kind": "source", "source_type": "line"},
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    },
    {
      "type": "Feature",
      "properties": {"id": "rcv-1", "kind": "receiver", "height_m": 4},
      "geometry": {"type": "Point", "coordinates": [60, 40]}
    }
  ]
}`

const terrainProvenanceModelPath = ".noise/model/model.normalized.geojson"

// newTerrainProvenanceProject initialises a project holding the model above
// and no terrain.
func newTerrainProvenanceProject(t *testing.T) string {
	t.Helper()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(terrainProvenanceModel), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Terrain provenance", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)

	return projectDir
}

// importFlatDTM makes a level DTM of the given elevation the project's terrain
// and returns the SHA-256 of the file it was imported from.
func importFlatDTM(t *testing.T, projectDir string, elevation float64) string {
	t.Helper()

	dtm := filepath.Join(t.TempDir(), "flat.tif")
	writeFlatGeoTIFF(t, dtm, 100, 100, -400, 600, 10, elevation)

	mustRunCLI(t, "--project", projectDir, "import", "--input", filepath.Join(projectDir, "model.geojson"), "--terrain", dtm)

	return sha256OfFile(t, dtm)
}

func loadProjectManifest(t *testing.T, projectDir string) (projectfs.Store, project.Project) {
	t.Helper()

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("new project store: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	return store, proj
}

// runInputHashes computes the project once and returns the input_hashes its
// provenance.json records.
func runInputHashes(t *testing.T, projectDir string) map[string]string {
	t.Helper()

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")

	_, proj := loadProjectManifest(t, projectDir)
	run := proj.Runs[len(proj.Runs)-1]

	payload, err := os.ReadFile(filepath.Join(projectDir, filepath.FromSlash(run.ProvenancePath)))
	if err != nil {
		t.Fatalf("read provenance: %v", err)
	}

	var provenance project.ProvenanceManifest

	err = json.Unmarshal(payload, &provenance)
	if err != nil {
		t.Fatalf("decode provenance: %v", err)
	}

	return provenance.InputHashes
}

// The DTM moves levels, so swapping it has to show in the recorded inputs; a
// project without one records what it always did.
func TestRunProvenanceRecordsTheTerrain(t *testing.T) {
	t.Parallel()

	projectDir := newTerrainProvenanceProject(t)

	without := runInputHashes(t, projectDir)
	if keys := slices.Collect(maps.Keys(without)); !slices.Equal(keys, []string{terrainProvenanceModelPath}) {
		t.Fatalf("a run without terrain records %v, want the model alone", keys)
	}

	firstDTM := importFlatDTM(t, projectDir, 10)
	first := runInputHashes(t, projectDir)

	_, proj := loadProjectManifest(t, projectDir)

	artifactPath := run.TerrainArtifactPath(proj)
	if artifactPath == "" {
		t.Fatal("the import registered no terrain")
	}

	if len(first) != 2 || first[artifactPath] != firstDTM {
		t.Fatalf("input_hashes = %v, want the model and %s = %s", first, artifactPath, firstDTM)
	}

	secondDTM := importFlatDTM(t, projectDir, 20)
	second := runInputHashes(t, projectDir)

	if secondDTM == firstDTM || second[artifactPath] != secondDTM {
		t.Fatalf("after replacing the DTM %s = %s, want %s", artifactPath, second[artifactPath], secondDTM)
	}

	if second[terrainProvenanceModelPath] != first[terrainProvenanceModelPath] {
		t.Fatal("replacing the DTM changed the model's hash")
	}

	// The report lists it with the other input files.
	bundle := filepath.Join(t.TempDir(), "bundle")
	mustRunCLI(t, "--project", projectDir, "export", "--out", bundle)

	report := findReportMarkdown(t, bundle)
	if !strings.Contains(report, "`"+artifactPath+"` (sha256="+secondDTM+")") {
		t.Fatalf("the report's input files do not list the terrain:\n%s", report)
	}
}

func findReportMarkdown(t *testing.T, dir string) string {
	t.Helper()

	var found string

	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err == nil && filepath.Base(path) == "report.md" {
			found = path
		}

		return err
	})
	if err != nil || found == "" {
		t.Fatalf("no report.md under %s (%v)", dir, err)
	}

	payload, err := os.ReadFile(found)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}

	return string(payload)
}

// The path recorded is the one the manifest names and the run loads, whatever
// the file is called.
func TestRunProvenanceNamesTheTerrainArtifactOfTheManifest(t *testing.T) {
	t.Parallel()

	projectDir := newTerrainProvenanceProject(t)
	hash := importFlatDTM(t, projectDir, 10)

	store, proj := loadProjectManifest(t, projectDir)

	const renamed = ".noise/model/dtm-2026.tif"

	for i := range proj.Artifacts {
		if proj.Artifacts[i].ID != project.ArtifactIDTerrain {
			continue
		}

		err := os.Rename(filepath.Join(projectDir, filepath.FromSlash(proj.Artifacts[i].Path)), filepath.Join(projectDir, renamed))
		if err != nil {
			t.Fatalf("rename terrain: %v", err)
		}

		proj.Artifacts[i].Path = renamed
	}

	err := store.Save(proj)
	if err != nil {
		t.Fatalf("save project: %v", err)
	}

	hashes := runInputHashes(t, projectDir)
	if len(hashes) != 2 || hashes[renamed] != hash {
		t.Fatalf("input_hashes = %v, want %s = %s beside the model", hashes, renamed, hash)
	}
}
