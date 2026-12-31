package httpv1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/standards"
)

// apiFailure is one request that fails and the whole answer to it.
type apiFailure struct {
	name    string
	project func(t *testing.T) projectfs.Store
	method  string
	path    string
	body    string
	// terrain is uploaded as the multipart form's file: terrainValid is a
	// readable GeoTIFF, terrainInAnotherCRS one in another CRS than the
	// project's, anything else is sent as it is.
	terrain string

	status int
	// response is the response body, with the project directory as <project>.
	response string
}

const (
	terrainValid        = "valid"
	terrainInAnotherCRS = "in another CRS"
)

func uninitialisedStore(t *testing.T) projectfs.Store {
	t.Helper()

	store, err := projectfs.New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	return store
}

func initialisedStore(t *testing.T) projectfs.Store {
	t.Helper()

	return mustStore(t, "Failure")
}

func storeWithDamagedManifest(t *testing.T) projectfs.Store {
	t.Helper()

	store := initialisedStore(t)
	writeStoreFile(t, filepath.Join(store.Root(), ".noise", "project.json"), "{")

	return store
}

func storeWithoutManifestVersion(t *testing.T) projectfs.Store {
	t.Helper()

	store := initialisedStore(t)
	writeStoreFile(t, filepath.Join(store.Root(), ".noise", "project.json"), "{}")

	return store
}

// storeWithUnreadableManifest has a directory where the manifest should be: it
// exists and cannot be read, whoever runs the test.
func storeWithUnreadableManifest(t *testing.T) projectfs.Store {
	t.Helper()

	store := uninitialisedStore(t)
	makeDirectory(t, filepath.Join(store.Root(), ".noise", "project.json"))

	return store
}

func storeWithUnreadableModel(t *testing.T) projectfs.Store {
	t.Helper()

	store := initialisedStore(t)
	makeDirectory(t, store.ModelArtifactPaths().Normalized)

	return store
}

func storeWithDamagedModel(t *testing.T) projectfs.Store {
	t.Helper()

	store := initialisedStore(t)
	makeDirectory(t, filepath.Dir(store.ModelArtifactPaths().Normalized))
	writeStoreFile(t, store.ModelArtifactPaths().Normalized, "{")

	return store
}

func storeWithUnwritableTerrain(t *testing.T) projectfs.Store {
	t.Helper()

	store := initialisedStore(t)
	makeDirectory(t, filepath.Join(store.TerrainPath(), "x"))

	return store
}

func writeStoreFile(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeDirectory(t *testing.T, path string) {
	t.Helper()

	err := os.MkdirAll(path, 0o750)
	if err != nil {
		t.Fatalf("make %s: %v", path, err)
	}
}

func (f apiFailure) request(t *testing.T) *http.Request {
	t.Helper()

	body, contentType := f.body, "application/json"

	if f.terrain != "" {
		upload := f.terrain

		switch upload {
		case terrainValid:
			upload = string(buildTestGeoTIFF(t))
		case terrainInAnotherCRS:
			upload = string(terrainNaming(t, "EPSG:31467"))
		}

		contentType = "multipart/form-data; boundary=b"
		body = "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"terrain.tif\"\r\n\r\n" + upload + "\r\n--b--\r\n"
	}

	req := newAPIRequest(f.method, f.path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)

	return req
}

// Every answer is pinned to the byte: status, code, message, details and hint.
func TestAPIFailuresKeepTheirAnswer(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the pinned messages quote Unix paths and system errors")
	}

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}

	for _, tc := range apiFailures {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := tc.project(t)
			rec := httptest.NewRecorder()
			newHandlerWithOptions(store, handlerOptions{registry: &registry, corsDisabled: true}).ServeHTTP(rec, tc.request(t))

			response := strings.ReplaceAll(strings.TrimSuffix(rec.Body.String(), "\n"), store.Root(), "<project>")
			if rec.Code != tc.status || response != tc.response {
				t.Errorf("got %d %s\nwant %d %s", rec.Code, response, tc.status, tc.response)
			}
		})
	}
}

// The event stream has its own copy of the answer to a project it cannot load.
func TestEventStreamFailuresKeepTheirPayload(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the pinned messages quote Unix paths and system errors")
	}

	for _, tc := range []struct {
		name    string
		project func(t *testing.T) projectfs.Store
		payload string
		key     string
	}{
		{
			"project not initialised", uninitialisedStore,
			`{"error":{"code":"not_found","message":"project is not initialized (<project>/.noise/project.json missing)","details":{"kind":"not_found","operation":"projectfs.Load"}},"project_available":false,"time":"2026-03-10T12:00:00Z"}`,
			"missing:not_found:project is not initialized (<project>/.noise/project.json missing)",
		},
		{
			"manifest is not JSON", storeWithDamagedManifest,
			`{"error":{"code":"manifest_damaged","message":"the project manifest .noise/project.json is damaged: decode project manifest","details":{"kind":"validation","operation":"projectfs.Load"}},"project_available":false,"time":"2026-03-10T12:00:00Z"}`,
			"missing:manifest_damaged:the project manifest .noise/project.json is damaged: decode project manifest",
		},
		{
			"manifest cannot be read", storeWithUnreadableManifest,
			`{"error":{"code":"internal_error","message":"read project manifest","details":{"kind":"internal","operation":"projectfs.Load"}},"project_available":false,"time":"2026-03-10T12:00:00Z"}`,
			"missing:internal_error:read project manifest",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := tc.project(t)
			h := Handler{store: store, now: func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }}

			event, key := h.buildProjectStatusStreamEvent()

			encoded, err := json.Marshal(event)
			if err != nil {
				t.Fatalf("encode event: %v", err)
			}

			payload := strings.ReplaceAll(string(encoded), store.Root(), "<project>")
			key = strings.ReplaceAll(key, store.Root(), "<project>")

			if payload != tc.payload || key != tc.key {
				t.Errorf("\n got %s\n key %s\nwant %s\n key %s", payload, key, tc.payload, tc.key)
			}
		})
	}
}
