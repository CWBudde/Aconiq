package run

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/geo"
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

// TestRunGroundIsTheSlope loads a project's DTM as the run does and stands
// receivers on it as a Schall 03 run does: on cell centres, on cell corners
// and between, the elevation has to be the slope's formula. What the levels
// then are is held at the command line, by
// TestRunLevelsOnASlopeDoNotDependOnTheCellSize.
func TestRunGroundIsTheSlope(t *testing.T) {
	t.Parallel()

	for _, cellM := range []float64{8, 40} {
		t.Run(fmt.Sprintf("%g m cells", cellM), func(t *testing.T) {
			t.Parallel()

			assertRunGroundIsTheSlope(t, cellM)
		})
	}
}

func assertRunGroundIsTheSlope(t *testing.T, cellM float64) {
	t.Helper()

	projectDir := t.TempDir()

	store, err := projectfs.New(projectDir)
	if err != nil {
		t.Fatalf("new project store: %v", err)
	}

	proj, err := store.Init("Slope", "EPSG:25832")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}

	data, err := os.ReadFile(writeSlopeDTM(t, projectDir, cellM))
	if err != nil {
		t.Fatalf("read DTM: %v", err)
	}

	err = store.SaveTerrain(&proj, data, "")
	if err != nil {
		t.Fatalf("save terrain: %v", err)
	}

	model, _, err := loadRunTerrain(store, proj, t.Logf)
	if err != nil || model == nil {
		t.Fatalf("the run would load no terrain: %v", err)
	}

	points := []geo.Point2D{{X: 200, Y: 60}, {X: 200, Y: 250}, {X: 200, Y: -60}, {X: 5, Y: 5}, {X: 10, Y: 10}, {X: 12.5, Y: -7.5}}
	receivers := make([]geo.PointReceiver, 0, len(points))

	for i, at := range points {
		receivers = append(receivers, geo.PointReceiver{ID: fmt.Sprintf("r%d", i), Point: at, HeightM: 4})
	}

	inputs, sampled, err := schall03ReceiverInputs(receivers, model)
	if err != nil {
		t.Fatalf("schall03ReceiverInputs: %v", err)
	}

	if sampled != len(receivers) {
		t.Fatalf("the DTM covers %d of %d receivers", sampled, len(receivers))
	}

	for _, input := range inputs {
		want := rasterTypeSlope(input.Point.X, input.Point.Y)
		if math.Abs(input.TerrainZ-want) > 1e-9 {
			t.Errorf("%g m cells: the ground at (%g, %g) is %v m, the slope's is %v m (%+.4f m)",
				cellM, input.Point.X, input.Point.Y, input.TerrainZ, want, input.TerrainZ-want)
		}
	}
}
