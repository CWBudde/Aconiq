package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/io/projectfs"
	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
)

// rasterTypeSlope is the ground of the test below: it rises a metre in 16
// northwards and a metre in 64 eastwards. Powers of two, so that the plane's
// samples do not round.
func rasterTypeSlope(x, y float64) float64 {
	return 100 + x/64 + y/16
}

// writeSlopeDTM writes the slope through Aconiq's own GeoTIFF writer, which
// places the corner of the first pixel and says PixelIsArea, as GDAL does.
// The raster covers x in [-320, 960] and y in [-640, 640], in cells of
// cellM.
func writeSlopeDTM(t *testing.T, dir string, cellM float64) string {
	t.Helper()

	const (
		west, south = -320.0, -640.0
		extentM     = 1280.0
	)

	cells := int(extentM / cellM)

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: cells, Height: cells, Bands: 1, NoData: -9999,
		BandNames: []string{"z"}, Units: map[string]string{"z": "m"},
	})
	if err != nil {
		t.Fatalf("NewRaster: %v", err)
	}

	for row := range cells {
		for col := range cells {
			err = raster.Set(col, row, 0, rasterTypeSlope(west+(float64(col)+0.5)*cellM, south+(float64(row)+0.5)*cellM))
			if err != nil {
				t.Fatalf("Set: %v", err)
			}
		}
	}

	paths, err := exportfmt.ExportGeoTIFF(filepath.Join(dir, "slope"), raster, exportfmt.GeoTransform{
		OriginX: west, OriginY: south + extentM, PixelSizeX: cellM, PixelSizeY: -cellM,
	}, "EPSG:25832")
	if err != nil {
		t.Fatalf("ExportGeoTIFF: %v", err)
	}

	return paths[0]
}

// runOnSlope runs one standard over the slope sampled in cells of cellM and
// returns the receiver levels. That the ground under the receivers is the
// slope's is held in the run package, by TestRunGroundIsTheSlope.
func runOnSlope(t *testing.T, standard, model string, cellM float64) map[string]map[string]float64 {
	t.Helper()

	projectDir := t.TempDir()
	modelPath := filepath.Join(projectDir, "model.geojson")

	err := os.WriteFile(modelPath, []byte(model), 0o600)
	if err != nil {
		t.Fatalf("write model: %v", err)
	}

	mustRunCLI(t, "--project", projectDir, "init", "--name", "Slope", "--crs", "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--input", modelPath, "--terrain", writeSlopeDTM(t, projectDir, cellM))
	mustRunCLI(t, "--project", projectDir, "run", "--standard", standard, "--receiver-mode", "custom")

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("new project store: %v", err)
	}

	proj, err := store.Load()
	if err != nil {
		t.Fatalf("load project: %v", err)
	}

	run := proj.Runs[len(proj.Runs)-1]

	payload, err := os.ReadFile(filepath.Join(projectDir, ".noise", "runs", run.ID, "results", "receivers.json"))
	if err != nil {
		t.Fatalf("read receiver table: %v", err)
	}

	var table results.ReceiverTable

	err = json.Unmarshal(payload, &table)
	if err != nil {
		t.Fatalf("decode receiver table: %v", err)
	}

	levels := make(map[string]map[string]float64, len(table.Records))

	for _, record := range table.Records {
		for indicator, level := range record.Values {
			if level <= 0 {
				t.Fatalf("receiver %q %s = %v; the scene produced no level to compare", record.ID, indicator, level)
			}
		}

		levels[record.ID] = maps.Clone(record.Values)
	}

	if len(levels) == 0 {
		t.Fatal("no receiver records")
	}

	return levels
}

// TestRunLevelsOnASlopeDoNotDependOnTheCellSize drives the placement of a
// PixelIsArea DTM end to end. One slope sampled in two cell sizes is one
// slope, because bilinear interpolation reproduces a plane; so a run over
// either computes the same levels. While the loader took the corner of the
// first pixel for its centre, each raster lay half of its own cell too far
// north-west: the ground came out 0.19 m too low on 8 m cells and 0.94 m too
// low on 40 m cells, and the levels up to 0.9 dB apart.
func TestRunLevelsOnASlopeDoNotDependOnTheCellSize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		standard string
		model    string
	}{
		{standard: "schall03", model: schall03GroundModelJSON(110)},
		{standard: "rls19-road", model: `{
  "type": "FeatureCollection",
  "features": [
    {
      "type": "Feature",
      "properties": {"id": "rd-1", "kind": "source", "source_type": "line", "elevation_m": 102},
      "geometry": {"type": "LineString", "coordinates": [[0, 0], [120, 0]]}
    },
    {
      "type": "Feature",
      "properties": {"id": "rcv-1", "kind": "receiver", "height_m": 4},
      "geometry": {"type": "Point", "coordinates": [60, 200]}
    }
  ]
}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.standard, func(t *testing.T) {
			t.Parallel()

			fine := runOnSlope(t, testCase.standard, testCase.model, 8)
			coarse := runOnSlope(t, testCase.standard, testCase.model, 40)

			if len(fine) != len(coarse) {
				t.Fatalf("receiver count changed: %d vs %d", len(fine), len(coarse))
			}

			var diffs strings.Builder

			for id, values := range fine {
				for indicator, level := range values {
					if math.Abs(coarse[id][indicator]-level) > 1e-6 {
						fmt.Fprintf(&diffs, "\n  %s %s: %.4f dB on 8 m cells, %.4f dB on 40 m cells", id, indicator, level, coarse[id][indicator])
					}
				}
			}

			if diffs.Len() > 0 {
				t.Errorf("one slope, two levels:%s", diffs.String())
			}
		})
	}
}
