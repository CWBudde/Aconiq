package httpv1

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/terrain"
	"github.com/aconiq/backend/internal/io/projectfs"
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

// unreadableTerrainNaming is terrainNaming with a compression no loader has:
// its tags still name crs, and its raster cannot be read.
func unreadableTerrainNaming(t *testing.T, crs string) []byte {
	t.Helper()

	const (
		tagCompression = 259
		entrySize      = 12
	)

	data := terrainNaming(t, crs)
	order := binary.LittleEndian
	ifd := order.Uint32(data[4:])

	for i := range uint32(order.Uint16(data[ifd:])) {
		entry := data[ifd+2+i*entrySize:]
		if order.Uint16(entry) == tagCompression {
			order.PutUint16(entry[8:], 60000)
		}
	}

	code, named := terrain.NamedEPSG(data)
	if _, err := terrain.LoadFromBytes(data); err == nil || !named || code == 0 {
		t.Fatalf("the fixture names %d (%v) and loads with %v, want a named CRS and an unreadable raster", code, named, err)
	}

	return data
}

func storeInCRS(t *testing.T, crs string) projectfs.Store {
	t.Helper()

	store := uninitialisedStore(t)

	_, err := store.Init("Terrain CRS", crs)
	if err != nil {
		t.Fatalf("init project: %v", err)
	}

	return store
}

// projectFiles is every file of the project and its content.
func projectFiles(t *testing.T, store projectfs.Store) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(store.Root(), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		content, err := os.ReadFile(path)
		files[path] = string(content)

		return err
	})
	if err != nil {
		t.Fatalf("read project files: %v", err)
	}

	return files
}

// A terrain in another CRS can never be stored, so that is the answer whatever
// expected_hash says, and the project stays as it was.
func TestImportTerrainRefusesAnotherCRSThanTheProjects(t *testing.T) {
	t.Parallel()

	store := storeInCRS(t, "EPSG:25832")
	handler := NewHandler(store, nil)

	original := terrainNaming(t, "EPSG:25832")
	if rec := postTerrain(t, handler, original, "none"); rec.Code != http.StatusCreated {
		t.Fatalf("first import: %d: %s", rec.Code, rec.Body.String())
	}

	before := projectFiles(t, store)
	other := terrainNaming(t, "EPSG:31467")

	for name, expected := range map[string]string{
		"no expected_hash":        "",
		"the current terrain's":   sha256Hex(original),
		"another terrain's":       strings.Repeat("0", 64),
		"that there is none, yet": "none",
	} {
		rec := postTerrain(t, handler, other, expected)
		assertErrorCode(t, rec, http.StatusBadRequest, errorCodeTerrainCRSMismatch)

		var response errorResponse
		decodeResponse(t, rec.Body.Bytes(), &response)

		wantDetails := map[string]any{"terrain_crs": "EPSG:31467", "project_crs": "EPSG:25832"}
		if !maps.Equal(response.Error.Details, wantDetails) {
			t.Errorf("%s: details = %v, want %v", name, response.Error.Details, wantDetails)
		}

		for _, want := range []string{"EPSG:31467", "EPSG:25832"} {
			if !strings.Contains(response.Error.Message, want) {
				t.Errorf("%s: message %q does not name %s", name, response.Error.Message, want)
			}
		}

		for _, want := range []string{"gdalwarp -t_srs EPSG:25832", "gdal_edit.py -a_srs EPSG:25832"} {
			if !strings.Contains(response.Error.Hint, want) {
				t.Errorf("%s: hint %q does not name %s", name, response.Error.Hint, want)
			}
		}

		if !maps.Equal(projectFiles(t, store), before) {
			t.Errorf("%s: the refused upload changed the project", name)
		}
	}

	if status := projectStatusOf(t, handler); status.Terrain == nil || status.Terrain.Hash != sha256Hex(original) {
		t.Errorf("status terrain = %+v, want the one from before", status.Terrain)
	}
}

// The CRS is the last question about the file: what is wrong with the request,
// the raster or the project is answered as it was before anybody asked it.
func TestImportTerrainAnswersEarlierFaultsBeforeTheCRS(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		project  func(t *testing.T) projectfs.Store
		data     []byte
		expected string
		status   int
		code     string
	}{
		{"unreadable raster", initialisedStore, unreadableTerrainNaming(t, "EPSG:31467"), "", http.StatusBadRequest, errorCodeBadRequest},
		{"malformed expected_hash", initialisedStore, terrainNaming(t, "EPSG:31467"), "abc", http.StatusBadRequest, errorCodeBadRequest},
		{"no project", uninitialisedStore, terrainNaming(t, "EPSG:31467"), "", http.StatusNotFound, errorCodeNotFound},
		{"damaged manifest", storeWithDamagedManifest, terrainNaming(t, "EPSG:31467"), "", http.StatusInternalServerError, errorCodeManifestDamaged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := tc.project(t)

			assertErrorCode(t, postTerrain(t, NewHandler(store, nil), tc.data, tc.expected), tc.status, tc.code)

			_, err := os.Stat(store.TerrainPath())
			if !os.IsNotExist(err) {
				t.Errorf("a refused upload left terrain.tif behind: %v", err)
			}
		})
	}
}

// A stored terrain is answered with the CRS its file names and whether that was
// held against the project's; one nobody could check is logged, too.
func TestImportTerrainAnswersTheCRSOfAStoredTerrain(t *testing.T) {
	t.Parallel()

	const wkt = "WKT:LOCAL_CS[SITE]"

	for _, tc := range []struct {
		name          string
		project, file string
		crs           any
		checked       bool
	}{
		{"the project's", "EPSG:25832", "EPSG:25832", "EPSG:25832", true},
		{"the same coordinates", "EPSG:25832", "EPSG:32632", "EPSG:32632", true},
		{"none", "EPSG:25832", "", nil, false},
		{"a project without an EPSG code", wkt, "EPSG:25832", "EPSG:25832", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var log bytes.Buffer

			store := storeInCRS(t, tc.project)
			handler := newHandlerWithOptions(store, handlerOptions{
				corsDisabled: true,
				logger:       slog.New(slog.NewJSONHandler(&log, nil)),
			})
			data := terrainNaming(t, tc.file)

			rec := postTerrain(t, handler, data, "")
			if rec.Code != http.StatusCreated {
				t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
			}

			var answer map[string]any
			decodeResponse(t, rec.Body.Bytes(), &answer)

			crs, given := answer["terrain_crs"]
			if !given || crs != tc.crs || answer["terrain_crs_checked"] != tc.checked {
				t.Errorf("answer = %s, want terrain_crs %v and terrain_crs_checked %v", rec.Body.String(), tc.crs, tc.checked)
			}

			stored, err := os.ReadFile(store.TerrainPath())
			if err != nil || !bytes.Equal(stored, data) {
				t.Errorf("the stored terrain is not the file sent (%v)", err)
			}

			assertCRSWarning(t, log.String(), tc.file, tc.project, !tc.checked)
		})
	}
}

func assertCRSWarning(t *testing.T, log, fileCRS, projectCRS string, want bool) {
	t.Helper()

	if !want {
		if log != "" {
			t.Errorf("logged %s, want nothing", log)
		}

		return
	}

	var record map[string]any

	err := json.Unmarshal([]byte(log), &record)
	if err != nil {
		t.Fatalf("log = %q, want one record (%v)", log, err)
	}

	if record["level"] != "WARN" || record["file_crs"] != fileCRS || record["project_crs"] != projectCRS {
		t.Errorf("logged %v, want a warning with %q and %q", record, fileCRS, projectCRS)
	}
}

// The document describes the answer: every member it has, and that terrain_crs
// may be null.
func TestOpenAPIDescribesTheTerrainImportsAnswer(t *testing.T) {
	t.Parallel()

	rec := postTerrain(t, NewHandler(initialisedStore(t), nil), terrainNaming(t, ""), "")

	var answer map[string]any
	decodeResponse(t, rec.Body.Bytes(), &answer)

	encoded, err := json.Marshal(BuildOpenAPISpec(""))
	if err != nil {
		t.Fatalf("encode spec: %v", err)
	}

	var spec struct {
		Paths map[string]struct {
			Post struct {
				Responses map[string]struct {
					Description string `json:"description"`
				} `json:"responses"`
			} `json:"post"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	decodeResponse(t, encoded, &spec)

	var schema struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	decodeResponse(t, spec.Components.Schemas["TerrainInfo"], &schema)

	members := slices.Sorted(maps.Keys(answer))
	if described := slices.Sorted(maps.Keys(schema.Properties)); !slices.Equal(described, members) {
		t.Errorf("the schema describes %v, the answer has %v", described, members)
	}

	if required := slices.Sorted(slices.Values(schema.Required)); !slices.Equal(required, members) {
		t.Errorf("the schema requires %v, the answer always has %v", required, members)
	}

	if nullable, _ := schema.Properties["terrain_crs"].Type.([]any); !slices.Contains(nullable, any("null")) {
		t.Errorf("terrain_crs has type %v, want a nullable one", schema.Properties["terrain_crs"].Type)
	}

	refusal := spec.Paths["/api/v1/import/terrain"].Post.Responses["400"].Description
	if !strings.Contains(refusal, errorCodeTerrainCRSMismatch) {
		t.Errorf("the 400 answer %q does not name %s", refusal, errorCodeTerrainCRSMismatch)
	}
}
