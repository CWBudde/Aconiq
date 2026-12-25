package modules

import (
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

func TestResolveComputeModelLeavesAProjectedModelUntouched(t *testing.T) {
	t.Parallel()

	model := modelgeojson.Model{
		ProjectCRS: "EPSG:25832",
		Features: []modelgeojson.Feature{{
			ID:           "src-1",
			Kind:         modelgeojson.FeatureKindSource,
			GeometryType: modelgeojson.GeometryTypePoint,
			Coordinates:  []any{566000.0, 5934000.0},
		}},
	}

	out, projection, err := ResolveComputeModel(model, "EPSG:25832")
	if err != nil {
		t.Fatalf("ResolveComputeModel: %v", err)
	}

	if projection.Applied {
		t.Fatal("a projected project reported a compute projection; the ordinary German project must run through unchanged")
	}

	point, _ := out.Features[0].Coordinates.([]any)

	x, _ := point[0].(float64)
	if x != 566000.0 {
		t.Fatalf("x = %v, want 566000", x)
	}
}

// A CRS whose kind cannot be determined has no EPSG code to transform through.
// Refusing it would break projects that work today, so it is left alone.
func TestResolveComputeModelLeavesAnUnclassifiedCRSAlone(t *testing.T) {
	t.Parallel()

	for _, crs := range []string{"WKT:LOCAL_CS[\"site\"]", "", "EPSG:1"} {
		model := modelgeojson.Model{
			ProjectCRS: crs,
			Features: []modelgeojson.Feature{{
				ID:           "src-1",
				Kind:         modelgeojson.FeatureKindSource,
				GeometryType: modelgeojson.GeometryTypePoint,
				Coordinates:  []any{10.0, 53.55},
			}},
		}

		_, projection, err := ResolveComputeModel(model, crs)
		if err != nil {
			t.Fatalf("ResolveComputeModel(%q): %v", crs, err)
		}

		if projection.Applied {
			t.Fatalf("CRS %q was reprojected; its kind is not known to be geographic", crs)
		}
	}
}
