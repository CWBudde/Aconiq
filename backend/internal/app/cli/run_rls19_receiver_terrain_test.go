package cli

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/results"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

// rls19RoadEdgeModel is a road at datumZ and two receivers: rcv-1 on the
// DTM flatGeoTIFF writes, and rcv-2 far beyond its northern edge, which puts
// the centre of the pair beyond the edge too.
func rls19RoadEdgeModel(datumZ float64) string {
	return `{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {"id": "rd-1", "kind": "source", "source_type": "line", "elevation_m": ` +
		jsonFloat(datumZ) + `},
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    },
    {
      "type": "Feature",
      "properties": {"id": "rcv-1", "kind": "receiver", "height_m": 4},
      "geometry": {"type": "Point", "coordinates": [60, 200]}
    },
    {
      "type": "Feature",
      "properties": {"id": "rcv-2", "kind": "receiver", "height_m": 4},
      "geometry": {"type": "Point", "coordinates": [60, 2000]}
    }
  ]
}`
}

// runRLS19BeyondTheEdge runs rls19RoadEdgeModel over a flat DTM at datumZ and
// returns rcv-1's LrDay and the run log.
func runRLS19BeyondTheEdge(t *testing.T, datumZ float64) (float64, string) {
	t.Helper()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(rls19RoadEdgeModel(datumZ)), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	terrainPath := flatGeoTIFF(t, projectDir, datumZ)

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Edge", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "import", "--terrain", terrainPath)
	mustRunCLI(t, "--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("new project store: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	run := proj.Runs[len(proj.Runs)-1]
	runDir := filepath.Join(projectDir, ".noise", "runs", run.ID)

	payload, err := os.ReadFile(filepath.Join(runDir, "results", "receivers.json"))
	if err != nil {
		t.Fatalf("read receiver table: %v", err)
	}

	var table results.ReceiverTable

	err = json.Unmarshal(payload, &table)
	if err != nil {
		t.Fatalf("decode receiver table: %v", err)
	}

	logPayload, err := os.ReadFile(filepath.Join(runDir, "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	for _, record := range table.Records {
		if record.ID != "rcv-1" {
			continue
		}

		level, ok := record.Values[rls19road.IndicatorLrDay]
		if !ok {
			t.Fatalf("rcv-1 carries no %s: %#v", rls19road.IndicatorLrDay, record)
		}

		return level, string(logPayload)
	}

	t.Fatalf("the receiver table has no rcv-1: %#v", table.Records)

	return 0, ""
}

// The defect, end to end: a receiver set reaching past the DTM's edge put its
// centre beyond it, the miss read as sea level, and on a site 400 m up every
// receiver stood 400 m below the road it hears. It now stands on the mean of
// the receivers the DTM reaches, so the site's altitude is again not an
// acoustic property, and the run log says how many receivers that mean rests
// on.
func TestRunRLS19RoadStandsAnUncoveredCentreOnTheReceiversWithAHeight(t *testing.T) {
	t.Parallel()

	seaLevel, _ := runRLS19BeyondTheEdge(t, 0)
	upland, runLog := runRLS19BeyondTheEdge(t, 400)

	if math.Abs(seaLevel-upland) > 0.05 {
		t.Errorf("the same site 400 m up reads %.2f dB at rcv-1 against %.2f at sea level: the receivers were stood on sea level",
			upland, seaLevel)
	}

	for _, want := range []string{"rls19_receiver_terrain_samples=1/2", "no ground height at the centre"} {
		if !strings.Contains(runLog, want) {
			t.Errorf("run.log does not mention %q:\n%s", want, runLog)
		}
	}
}

// A DTM that reaches neither the centre nor any receiver refuses the run, as
// Schall 03 refuses it, instead of standing the receivers on sea level.
func TestRunRLS19RoadRefusesATerrainThatCoversNoReceiver(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(rls19RoadEdgeModel(0)), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	// A DTM at real EPSG:25832 coordinates, while the model sits near the
	// origin — the shape a CRS mismatch takes in practice.
	terrainPath := filepath.Join(projectDir, "dtm.tif")
	writeFlatGeoTIFF(t, terrainPath, 16, 16, 500000, 5600000, 50, 120)

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Edge", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath, "--terrain", terrainPath)

	err = runCLI("--project", projectDir, "run", "--standard", "rls19-road", "--receiver-mode", "custom")
	if err == nil {
		t.Fatal("the run was accepted although the DTM covers no receiver")
	}

	var appErr *domainerrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error is not an AppError: %v", err)
	}

	if appErr.Kind != domainerrors.KindUserInput {
		t.Errorf("error kind = %q, want %q", appErr.Kind, domainerrors.KindUserInput)
	}

	for _, want := range []string{"covers none of the 2 receivers", "CRS", "aconiq import --terrain"} {
		if !strings.Contains(appErr.Error(), want) {
			t.Errorf("the refusal does not mention %q:\n%v", want, appErr)
		}
	}
}
