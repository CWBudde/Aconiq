package wasmkernel_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
	"github.com/aconiq/backend/internal/wasmkernel"
)

// terrainNaming is a small GeoTIFF whose GeoKeys name crs, or none when it is
// empty.
func terrainNaming(t *testing.T, crs string) []byte {
	t.Helper()

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: 2, Height: 2, Bands: 1, NoData: -9999,
		BandNames: []string{"z"}, Units: map[string]string{"z": "m"},
	})
	if err != nil {
		t.Fatal(err)
	}

	paths, err := exportfmt.ExportGeoTIFF(filepath.Join(t.TempDir(), "dtm"), raster,
		exportfmt.GeoTransform{OriginX: 7, OriginY: 52, PixelSizeX: 1, PixelSizeY: -1}, crs)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// The answer, byte for byte: the browser reads both fields, and an empty list
// has to arrive as one.
func TestTerrainCRSAnswersWhatTheFileNamesAndWhatStandsForIt(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"supported", terrainNaming(t, "EPSG:31467"), `{"named":"EPSG:31467","choices":["EPSG:31467"]}`},
		{"supported, with a twin", terrainNaming(t, "EPSG:32632"), `{"named":"EPSG:32632","choices":["EPSG:32632","EPSG:25832"]}`},
		{"another number of a supported one", terrainNaming(t, "EPSG:3044"), `{"named":"EPSG:3044","choices":["EPSG:25832","EPSG:32632"]}`},
		{"not supported", terrainNaming(t, "EPSG:4647"), `{"named":"EPSG:4647","choices":[]}`},
		{"none", terrainNaming(t, ""), `{"named":"","choices":[]}`},
		{"no GeoTIFF", []byte("nope"), `{"named":"","choices":[]}`},
		{"empty", nil, `{"named":"","choices":[]}`},
	} {
		got, err := wasmkernel.TerrainCRS(tc.data)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		if string(got) != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Every CRS answered as a choice is one Load takes for the same file.
func TestTerrainCRSChoicesAreLoaded(t *testing.T) {
	t.Parallel()

	data := terrainNaming(t, "EPSG:3045")

	raw, err := wasmkernel.TerrainCRS(data)
	if err != nil {
		t.Fatal(err)
	}

	var answer wasmkernel.TerrainCRSResponse

	err = json.Unmarshal(raw, &answer)
	if err != nil {
		t.Fatal(err)
	}

	if len(answer.Choices) == 0 {
		t.Fatal("no choices")
	}

	for _, crs := range answer.Choices {
		var store wasmkernel.TerrainStore

		_, err = store.Load(data, crs)
		if err != nil {
			t.Errorf("Load(%s): %v", crs, err)
		}
	}
}
