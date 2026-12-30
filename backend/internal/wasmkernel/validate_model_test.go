package wasmkernel_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/wasmkernel"
)

func validateModel(t *testing.T, crs, model string) wasmkernel.ValidateModelResponse {
	t.Helper()

	out, err := wasmkernel.ValidateModel([]byte(model), crs)
	if err != nil {
		t.Fatalf("ValidateModel: %v", err)
	}

	var resp wasmkernel.ValidateModelResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}

	return resp
}

const unclosedAndUnknownSurface = `{"type":"FeatureCollection","features":[
  {"type":"Feature","id":"road","properties":{"kind":"source","source_type":"line","surface_type":"asphalt"},
   "geometry":{"type":"LineString","coordinates":[[9.70,52.36],[9.71,52.36]]}},
  {"type":"Feature","id":"house","properties":{"kind":"building","height_m":8},
   "geometry":{"type":"Polygon","coordinates":[[[9.70,52.37],[9.71,52.37],[9.71,52.38],[9.70,52.38]]]}}
]}`

// What a save refuses comes first, in its words, and the RLS-19 finding a save
// does not make follows.
func TestValidateModelAnswersTheSaveFindingsAndTheEditorsOwn(t *testing.T) {
	t.Parallel()

	resp := validateModel(t, "EPSG:4326", unclosedAndUnknownSurface)
	if resp.Report == nil || resp.Unreadable != "" {
		t.Fatalf("got %+v, want a report", resp)
	}

	saved, err := modelgeojson.Normalize([]byte(unclosedAndUnknownSurface), "EPSG:4326", "test")
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}

	refusal := modelgeojson.Validate(saved)
	if resp.Report.Valid || len(resp.Report.Errors) != len(refusal.Errors)+1 {
		t.Fatalf("got %+v after a save's %+v", resp.Report.Errors, refusal.Errors)
	}

	for i, want := range refusal.Errors {
		if got := resp.Report.Errors[i]; got.Code != want.Code || got.Message != want.Message || got.FeatureID != want.FeatureID {
			t.Errorf("error %d = %+v, want %+v", i, got, want)
		}
	}

	if last := resp.Report.Errors[len(refusal.Errors)]; last.Code != "source.rls19.surface_type.invalid" || last.FeatureID != "road" {
		t.Errorf("last error = %+v", last)
	}
}

// The CRS is the one the coordinates are in: the same numbers are plausible in
// degrees and suspicious in metres.
func TestValidateModelReadsTheCoordinatesInTheirCRS(t *testing.T) {
	t.Parallel()

	const model = `{"type":"FeatureCollection","features":[
	  {"type":"Feature","id":"s","properties":{"kind":"source"},"geometry":{"type":"Point","coordinates":[9.7,52.36]}}]}`

	if resp := validateModel(t, "EPSG:4326", model); len(resp.Report.Warnings) != 0 || !resp.Report.Valid {
		t.Errorf("in degrees: %+v", resp.Report)
	}

	resp := validateModel(t, "EPSG:25832", model)
	if len(resp.Report.Warnings) != 1 || resp.Report.Warnings[0].Code != "crs.possible_mismatch" {
		t.Errorf("in metres: %+v", resp.Report)
	}
}

// A report always holds two lists, so a client reads them without a check.
func TestValidateModelNeverAnswersNullLists(t *testing.T) {
	t.Parallel()

	out, err := wasmkernel.ValidateModel([]byte(`{"type":"FeatureCollection","features":[
	  {"type":"Feature","id":"s","properties":{"kind":"source"},"geometry":{"type":"Point","coordinates":[9.7,52.36]}}]}`), "EPSG:4326")
	if err != nil {
		t.Fatalf("ValidateModel: %v", err)
	}

	for _, want := range []string{`"errors":[]`, `"warnings":[]`, `"valid":true`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("%s lacks %s", out, want)
		}
	}
}

// A document a save cannot read either is an answer in the save's words.
func TestValidateModelSaysWhyAModelCannotBeRead(t *testing.T) {
	t.Parallel()

	resp := validateModel(t, "EPSG:4326", `{"type":"FeatureCollection","features":[
	  {"type":"Feature","id":"b","properties":{"kind":"building","height_m":"tall"},"geometry":{"type":"Polygon","coordinates":[]}}]}`)

	if resp.Report != nil || !strings.Contains(resp.Unreadable, "feature[0]: invalid height_m") {
		t.Errorf("got %+v", resp)
	}
}

// Text that is no JSON cannot be read by a save either.
func TestValidateModelAnswersForTextThatIsNoModel(t *testing.T) {
	t.Parallel()

	for model, want := range map[string]string{
		`{`:                  "decode geojson",
		`{"type":"Feature"}`: "expected GeoJSON FeatureCollection",
	} {
		if resp := validateModel(t, "EPSG:4326", model); resp.Report != nil || !strings.Contains(resp.Unreadable, want) {
			t.Errorf("%s: %+v, want %q", model, resp, want)
		}
	}
}

func TestValidateModelRequiresTheCRS(t *testing.T) {
	t.Parallel()

	_, err := wasmkernel.ValidateModel([]byte(unclosedAndUnknownSurface), "")
	if err == nil || !strings.Contains(err.Error(), "crs is required") {
		t.Errorf("got %v", err)
	}
}
