package httpv1

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/aconiq/backend/internal/qa/golden"
)

// The refusal of a save, byte for byte: each finding with its params beside
// the message. frontend/e2e/refused-save.spec.ts imports the model, answers
// the browser's save with this body and reads the findings in German.
func TestRefusedModelSaveNamesEachFindingWithItsParams(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("testdata", "refused-save")

	model, err := os.ReadFile(filepath.Join(dir, "model.geojson"))
	if err != nil {
		t.Fatalf("read the model: %v", err)
	}

	rec := postModel(t, NewHandler(mustStore(t, "Refused Save"), nil), `{"crs": "EPSG:4326", "model": `+string(model)+`}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}

	golden.AssertBytesSnapshot(t, filepath.Join(dir, "response.golden.json"), rec.Body.Bytes())
}
