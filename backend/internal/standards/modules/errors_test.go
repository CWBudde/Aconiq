package modules

import (
	"errors"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

// geometryReasonOf is the reason a row of geometryRefusals stands for, told
// from what the row says is wrong.
func geometryReasonOf(t *testing.T, name string) GeometryReason {
	t.Helper()

	for _, known := range []struct {
		suffix string
		reason GeometryReason
	}{
		{"no array", GeometryReasonShape},
		{"one value", GeometryReasonShape},
		{"no ring", GeometryReasonShape},
		{"lines: member", GeometryReasonTooFewPoints},
		{"tracks: member", GeometryReasonTooFewPoints},
		{"member", GeometryReasonShape},
		{"is no number", GeometryReasonNumber},
		{"not finite", GeometryReasonNotFinite},
		{"one point", GeometryReasonTooFewPoints},
		{"short ring", GeometryReasonTooFewPoints},
		{"other type", GeometryReasonType},
		{"heights at some points", GeometryReasonMixedDimensions},
	} {
		if strings.HasSuffix(name, known.suffix) {
			return known.reason
		}
	}

	t.Fatalf("%s: no reason is declared for it", name)

	return ""
}

func TestGeometryRefusalsCarryTheirReason(t *testing.T) {
	t.Parallel()

	for _, tc := range geometryRefusals {
		name := tc.name
		if name == "point: text that is no number" {
			name = "point: is no number"
		}

		var refused *GeometryError

		err := tc.read(modelgeojson.Feature{ID: "f1", GeometryType: tc.kind, Coordinates: tc.coords})
		if !errors.As(err, &refused) {
			t.Errorf("%s: %v is no GeometryError", tc.name, err)

			continue
		}

		if want := geometryReasonOf(t, name); refused.Reason != want {
			t.Errorf("%s: reason = %q, want %q", tc.name, refused.Reason, want)
		}
	}
}

// Two of the readers print the refusal into a message of their own. It is
// still found, and the kind is still theirs.
func TestPrintedGeometryRefusalsAreStillFound(t *testing.T) {
	t.Parallel()

	height := 4.0
	_, receiverErr := ExplicitReceivers(modelgeojson.Model{Features: []modelgeojson.Feature{{
		ID: "f1", Kind: modelgeojson.FeatureKindReceiver, GeometryType: modelgeojson.GeometryTypePoint, Coordinates: []any{1.0}, HeightM: &height,
	}}})
	_, areaErr := calcAreaExtent(modelgeojson.Model{Features: []modelgeojson.Feature{{
		ID: "f1", Kind: modelgeojson.FeatureKindCalcArea, GeometryType: modelgeojson.GeometryTypePolygon, Coordinates: []any{},
	}}})

	for _, err := range []error{receiverErr, areaErr} {
		var (
			refused *GeometryError
			appErr  *domainerrors.AppError
		)

		if !errors.As(err, &refused) || refused.Reason != GeometryReasonShape {
			t.Errorf("%v: found %v, want a shape refusal", err, refused)
		}

		if !errors.As(err, &appErr) || appErr.Kind != domainerrors.KindValidation {
			t.Errorf("%v: found %v, want the reader's validation error", err, appErr)
		}
	}
}
