package mcpserver_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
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
		t.Fatalf("new raster: %v", err)
	}

	paths, err := exportfmt.ExportGeoTIFF(filepath.Join(t.TempDir(), "dtm"), raster,
		exportfmt.GeoTransform{OriginX: 7, OriginY: 52, PixelSizeX: 1, PixelSizeY: -1}, crs)
	if err != nil {
		t.Fatalf("export GeoTIFF: %v", err)
	}

	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("read GeoTIFF: %v", err)
	}

	return data
}

// import_terrain passes the API's answer about the file's CRS on: its refusal
// with both CRS, audited under its code, and what a stored file named.
func TestImportTerrainPassesTheCRSAnswerOn(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)

	unnamed, named := terrainNaming(t, ""), terrainNaming(t, "EPSG:32632")
	f.writeProjectFile(t, "unnamed.tif", unnamed)
	f.writeProjectFile(t, "named.tif", named)
	f.writeProjectFile(t, "other.tif", terrainNaming(t, "EPSG:31467"))

	assertStored := func(path, confirm string, wantCRS any, wantChecked bool) {
		t.Helper()

		result := f.call(t, "import_terrain", map[string]any{"path": path, "confirm": confirm})
		if result.IsError {
			t.Fatalf("%s: %s", path, resultText(t, result))
		}

		var answer map[string]any

		err := json.Unmarshal([]byte(resultText(t, result)), &answer)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		crs, given := answer["terrain_crs"]
		if !given || crs != wantCRS || answer["terrain_crs_checked"] != wantChecked {
			t.Errorf("%s: answer = %v, want terrain_crs %v and terrain_crs_checked %v", path, answer, wantCRS, wantChecked)
		}
	}

	assertStored("unnamed.tif", "none", nil, false)
	assertStored("named.tif", sha256Hex(unnamed), "EPSG:32632", true)

	apiErr := apiErrorOf(t, f.call(t, "import_terrain", map[string]any{"path": "other.tif", "confirm": sha256Hex(named)}))
	details, _ := apiErr["details"].(map[string]any)

	if apiErr["code"] != "terrain_crs_mismatch" || details["terrain_crs"] != "EPSG:31467" || details["project_crs"] != "EPSG:25832" {
		t.Errorf("another CRS: envelope = %v", apiErr)
	}

	if hash := f.terrainHash(t); hash != sha256Hex(named) {
		t.Errorf("terrain hash after the refusal = %s, want the one from before", hash)
	}

	lines := auditLines(t, f.store)
	if len(lines) != 3 {
		t.Fatalf("audit = %v", lines)
	}

	refused := lines[2]
	if _, hashed := refused["terrain_hash"]; hashed || refused["tool"] != "import_terrain" || refused["outcome"] != "terrain_crs_mismatch" {
		t.Errorf("audit line of the refusal = %v", refused)
	}
}

// An agent reads in the tool's description what happens to a file in another
// CRS, and what an unchecked one means.
func TestImportTerrainDescribesTheCRSCheck(t *testing.T) {
	t.Parallel()

	description := listTools(t, newFixture(t, true).session)["import_terrain"].Description
	for _, want := range []string{"terrain_crs_mismatch", "terrain_crs_checked"} {
		if !strings.Contains(description, want) {
			t.Errorf("the description %q does not name %s", description, want)
		}
	}
}
