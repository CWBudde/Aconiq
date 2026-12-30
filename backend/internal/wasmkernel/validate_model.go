package wasmkernel

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/modelcheck"
)

// ValidateModelResponse is what it answers with: the report, or why the model
// is no document this code can read — a height that is no number, a feature
// without a geometry type.
//
// Unreadable is an answer, not a failed call. The save endpoint refuses such a
// document in the same words, so asking again changes nothing, whereas a
// kernel that died may be asked again.
type ValidateModelResponse struct {
	Report     *modelgeojson.ValidationReport `json:"report,omitempty"`
	Unreadable string                         `json:"unreadable,omitempty"`
}

// ValidateModel checks the workspace for the editor, through modelcheck.Report:
// modelgeojson.Validate, which decides what a save and `aconiq validate`
// accept, and the RLS-19 input checks after it. The model is the GeoJSON
// FeatureCollection a save would send, in crs, and is parsed as `POST
// /api/v1/model` parses it, so what the editor shows is what a save would
// refuse, and the frontend holds no rule of its own.
//
// It takes the CRS beside the model, as LoadTerrain does, rather than an
// envelope around both: every edit asks this of the whole workspace, and an
// envelope has the model scanned twice more, a quarter of the time spent.
func ValidateModel(model []byte, crs string) ([]byte, error) {
	if crs == "" {
		return nil, errors.New("validate model: crs is required: the CRS the model's coordinates are in")
	}

	var resp ValidateModelResponse

	normalized, err := modelgeojson.Normalize(model, crs, "validateModel")
	if err != nil {
		resp.Unreadable = err.Error()
	} else {
		report := modelcheck.Report(normalized)
		resp.Report = &report
	}

	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("encode validation report: %w", err)
	}

	return out, nil
}
