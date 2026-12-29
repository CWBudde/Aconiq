package httpv1

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// JSON that decodes but is no model is as damaged as JSON that does not, in
// the project CRS as in any other.
func TestModelGetRefusesAStoredDocumentThatIsNoModel(t *testing.T) {
	t.Parallel()

	for name, stored := range map[string]string{
		"null":         `null`,
		"empty object": `{}`,
		"a geometry":   `{"type": "Point", "coordinates": [500000, 5700000]}`,
		"no feature":   `{"type": "FeatureCollection", "features": [{}]}`,
	} {
		for _, path := range []string{"/api/v1/model", "/api/v1/model?crs=EPSG:4326"} {
			t.Run(name+" "+path, func(t *testing.T) {
				t.Parallel()

				store := initialisedStore(t)
				makeDirectory(t, filepath.Dir(store.ModelArtifactPaths().Normalized))
				writeStoreFile(t, store.ModelArtifactPaths().Normalized, stored)

				answer := httptest.NewRecorder()
				request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
				request.Host = "127.0.0.1"
				NewHandler(store, nil).ServeHTTP(answer, request)

				if answer.Code != http.StatusInternalServerError || !strings.Contains(answer.Body.String(), `"model_damaged"`) {
					t.Fatalf("got %d %s, want 500 model_damaged", answer.Code, answer.Body.String())
				}
			})
		}
	}
}
