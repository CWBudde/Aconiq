package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	exportfmt "github.com/aconiq/backend/internal/report/export"
	"github.com/aconiq/backend/internal/results"
)

// writeTerrainIn writes a small DTM whose GeoKeys name crs, or none when it is
// empty, as <project>/dtm.tif.
func writeTerrainIn(t *testing.T, projectDir, crs string) {
	t.Helper()

	raster, err := results.NewRaster(results.RasterMetadata{
		Width: 3, Height: 3, Bands: 1, NoData: -9999,
		BandNames: []string{"z"}, Units: map[string]string{"z": "m"},
	})
	if err != nil {
		t.Fatalf("NewRaster: %v", err)
	}

	written, err := exportfmt.ExportGeoTIFF(filepath.Join(projectDir, "dtm"), raster, exportfmt.GeoTransform{
		OriginX: 7, OriginY: 52, PixelSizeX: 1, PixelSizeY: -1,
	}, crs)
	if err != nil {
		t.Fatalf("ExportGeoTIFF: %v", err)
	}

	err = os.Rename(written[0], filepath.Join(projectDir, "dtm.tif"))
	if err != nil {
		t.Fatal(err)
	}
}

func projectInCRS(t *testing.T, crs string) string {
	t.Helper()

	projectDir := t.TempDir()
	mustRunCLI(t, "--project", projectDir, "init", "--name", "Terrain", "--crs", crs)

	return projectDir
}

func projectWithTerrainInAnotherCRS(t *testing.T) string {
	t.Helper()

	projectDir := emptyProject(t)
	writeTerrainIn(t, projectDir, "EPSG:25833")

	return projectDir
}

// projectFiles is every file under .noise/ but the logs, which record the
// refusal itself.
func projectFiles(t *testing.T, projectDir string) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(filepath.Join(projectDir, ".noise"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.Contains(path, filepath.Join(".noise", "logs")) {
			return err
		}

		payload, err := os.ReadFile(path)
		files[path] = string(payload)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// A terrain in another CRS is refused before the model beside it is imported,
// and the terrain from before stays. No later run could tell the two apart.
func TestImportRefusesATerrainInAnotherCRS(t *testing.T) {
	t.Parallel()

	projectDir := roadProject(t)
	writeTerrainIn(t, projectDir, "EPSG:25832")
	mustRunCLI(t, "--project", projectDir, "import", "--terrain", "dtm.tif")

	before := projectFiles(t, projectDir)
	if before[filepath.Join(projectDir, filepath.FromSlash(storedTerrainPath))] == "" {
		t.Fatal("the first terrain was not stored")
	}

	writeTerrainIn(t, projectDir, "EPSG:31467")
	writeProjectFile(t, projectDir, "other.geojson", facadeModel(facadeRoad, facadeHouses))

	stdout, stderr, exit := runAconiqChild(t, "--project", projectDir, "import", "--input", "other.geojson", "--terrain", "dtm.tif")
	if exit != 2 {
		t.Errorf("exit = %d, want 2", exit)
	}

	if stdout != "" {
		t.Errorf("stdout = %q, want nothing imported", stdout)
	}

	wantText(t, stderr, "EPSG:31467", "EPSG:25832", "gdalwarp -t_srs EPSG:25832")

	after := projectFiles(t, projectDir)
	if len(after) != len(before) {
		t.Errorf("the refused import left %d files, want the %d from before", len(after), len(before))
	}

	for path, content := range before {
		if after[path] != content {
			t.Errorf("the refused import changed %s", path)
		}
	}
}

func TestImportHoldsTheTerrainsCRSAgainstTheProjects(t *testing.T) {
	t.Parallel()

	const wkt = "WKT:LOCAL_CS[SITE]"

	for _, tc := range []struct {
		project, file string
		refused       bool
		says          string
	}{
		{project: "EPSG:25832", file: "EPSG:25832", says: "Terrain CRS: EPSG:25832\n"},
		{project: "EPSG:25832", file: "EPSG:3044", says: "Terrain CRS: EPSG:3044, the same coordinates as the project's EPSG:25832\n"},
		{project: "EPSG:25832", file: "EPSG:32632", says: "Terrain CRS: EPSG:32632, the same"},
		{project: "EPSG:31467", file: "EPSG:5677", says: "Terrain CRS: EPSG:5677, the same"},
		{project: "EPSG:4326", file: "EPSG:4258", says: "Terrain CRS: EPSG:4258, the same"},
		{project: "EPSG:25832", file: "", says: "Terrain CRS: the file names none, so it could not be checked. It is taken to be the project's, EPSG:25832\n"},
		{project: "EPSG:25832", file: "EPSG:4647", refused: true},
		{project: "EPSG:4326", file: "EPSG:25832", refused: true},
		// No transform here knows EPSG:2056, and none is needed.
		{project: "EPSG:2056", file: "EPSG:2056", says: "Terrain CRS: EPSG:2056\n"},
		{project: "EPSG:25832", file: "EPSG:2056", refused: true},
		// A project CRS that is no EPSG code can be compared with none.
		{project: wkt, file: "EPSG:25832", says: "Terrain CRS: EPSG:25832, which could not be checked against the project's, " + wkt + ". It is taken to be the same\n"},
	} {
		t.Run(tc.file+" into "+tc.project, func(t *testing.T) {
			t.Parallel()

			projectDir := projectInCRS(t, tc.project)
			writeTerrainIn(t, projectDir, tc.file)

			if tc.refused {
				_, _, err := failCLI(t, "--project", projectDir, "import", "--terrain", "dtm.tif")
				wantText(t, err.Error(), tc.file, "gdalwarp -t_srs "+tc.project)
				wantNoProjectFile(t, projectDir, storedTerrainPath)

				return
			}

			wantText(t, runCLIOutput(t, "--project", projectDir, "import", "--terrain", "dtm.tif"), tc.says)

			given := readProjectFile(t, projectDir, "dtm.tif")
			if !bytes.Equal(readProjectFile(t, projectDir, storedTerrainPath), given) {
				t.Error("the stored terrain is not the file given")
			}
		})
	}
}

// Under --json the document says what the text output says, and the warning
// about a CRS nobody checked is a log record on stderr.
func TestImportReportsTheTerrainsCRSAsJSON(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		file    string
		crs     any
		checked bool
	}{
		{file: "EPSG:3044", crs: "EPSG:3044", checked: true},
		{file: "", crs: nil, checked: false},
	} {
		t.Run(fmt.Sprintf("checked=%v", tc.checked), func(t *testing.T) {
			t.Parallel()

			projectDir := emptyProject(t)
			writeTerrainIn(t, projectDir, tc.file)

			stdout, stderr, exit := runAconiqChild(t, "--project", projectDir, "--json", "import", "--terrain", "dtm.tif")
			if exit != 0 {
				t.Fatalf("exit = %d: %s", exit, stderr)
			}

			document := assertOneJSONDocument(t, stdout)

			crs, listed := document["terrain_crs"]
			if !listed || crs != tc.crs || document["terrain_crs_checked"] != tc.checked {
				t.Errorf("terrain_crs = %v (listed %v), terrain_crs_checked = %v, want %v and %v",
					crs, listed, document["terrain_crs_checked"], tc.crs, tc.checked)
			}

			if warned := hasRecord(jsonLogRecords(t, stderr), "terrain CRS not checked"); warned == tc.checked {
				t.Errorf("warned = %v, want %v", warned, !tc.checked)
			}
		})
	}
}
