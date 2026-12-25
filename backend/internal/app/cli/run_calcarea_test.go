package cli

import (
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The sources sit near the origin and the drawn area sits 10 km away and is
// smaller than they are. Nothing the two extents produce can be confused.
const (
	calcAreaTestMinX = 10000.0
	calcAreaTestMinY = 20000.0
	calcAreaTestMaxX = 10200.0
	calcAreaTestMaxY = 20200.0
)

const calcAreaTestModel = `{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {"id": "src-1", "kind": "source", "source_type": "point"},
      "geometry": {"type": "Point", "coordinates": [0, 0]}
    },
    {
      "type": "Feature",
      "properties": {"id": "src-2", "kind": "source", "source_type": "point"},
      "geometry": {"type": "Point", "coordinates": [400, 400]}
    },
    {
      "type": "Feature",
      "properties": {"id": "calc-1", "kind": "calc-area"},
      "geometry": {"type": "Polygon", "coordinates": [[[10000,20000],[10200,20000],[10200,20200],[10000,20200],[10000,20000]]]}
    }
  ]
}`

// TestRunHonoursTheDrawnCalculationArea is the end-to-end proof that this is
// not API-only: `aconiq init` -> `aconiq import` -> `aconiq run` lands the
// receivers on the drawn area and records which extent it used.
func TestRunHonoursTheDrawnCalculationArea(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(calcAreaTestModel), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "CalcArea", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath)
	mustRunCLI(t, "--project", projectDir, "run",
		"--standard", "dummy-freefield", "--experimental",
		"--param", "grid_resolution_m=50", "--param", "grid_padding_m=0")

	runDir := latestRunDir(t, projectDir)

	logPayload, err := os.ReadFile(filepath.Join(runDir, "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	if !strings.Contains(string(logPayload), "grid_extent="+"calc_area") {
		t.Fatalf("run.log does not record the calculation area as the grid extent:\n%s", logPayload)
	}

	minX, minY, maxX, maxY := receiverTableBounds(t, filepath.Join(runDir, "results", "receivers.csv"))
	if minX != calcAreaTestMinX || minY != calcAreaTestMinY || maxX != calcAreaTestMaxX || maxY != calcAreaTestMaxY {
		t.Fatalf("receivers cover [%.1f,%.1f]x[%.1f,%.1f], not the drawn area", minX, maxX, minY, maxY)
	}
}

// latestRunDir returns the directory of the project's most recent run.
func latestRunDir(t *testing.T, projectDir string) string {
	t.Helper()

	runsDir := filepath.Join(projectDir, ".noise", "runs")

	entries, err := os.ReadDir(runsDir)
	if err != nil {
		t.Fatalf("read runs directory: %v", err)
	}

	if len(entries) == 0 {
		t.Fatal("project has no runs")
	}

	return filepath.Join(runsDir, entries[len(entries)-1].Name())
}

// receiverTableBounds reads the persisted receiver table's x/y extent.
func receiverTableBounds(t *testing.T, path string) (float64, float64, float64, float64) {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open receiver table: %v", err)
	}

	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Fatalf("close receiver table: %v", closeErr)
		}
	}()

	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatalf("read receiver table: %v", err)
	}

	if len(rows) < 2 {
		t.Fatalf("receiver table has no rows")
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)

	for _, row := range rows[1:] {
		x, parseErr := strconv.ParseFloat(row[1], 64)
		if parseErr != nil {
			t.Fatalf("parse receiver x %q: %v", row[1], parseErr)
		}

		y, parseErr := strconv.ParseFloat(row[2], 64)
		if parseErr != nil {
			t.Fatalf("parse receiver y %q: %v", row[2], parseErr)
		}

		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}

	return minX, minY, maxX, maxY
}
