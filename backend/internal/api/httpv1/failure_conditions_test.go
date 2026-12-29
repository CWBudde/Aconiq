package httpv1

import (
	"encoding/json"
	stderrors "errors"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/io/projectfs"
	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards/framework"
)

// The errors the handlers answer from still are the conditions they started as.
func TestHandlersCanAskWhatFailed(t *testing.T) {
	t.Parallel()

	bare := Handler{store: uninitialisedStore(t)}
	empty := Handler{store: initialisedStore(t)}
	unreadable := Handler{store: storeWithUnreadableModel(t)}

	_, _, found, err := bare.findRun("x")
	if found || !stderrors.Is(err, projectfs.ErrNotInitialized) {
		t.Errorf("a missing project: %v", err)
	}

	model := modelgeojson.Model{Features: []modelgeojson.Feature{{ID: "x"}}}

	kept, err := empty.keepStoredCoordinates(model, "EPSG:25832", "EPSG:4326")
	if err != nil || len(kept.Features) != 1 {
		t.Errorf("a project without a model kept %v (%v)", kept, err)
	}

	_, err = unreadable.keepStoredCoordinates(model, "EPSG:25832", "EPSG:4326")
	if err == nil || stderrors.Is(err, projectfs.ErrNoModel) {
		t.Errorf("a model that cannot be read is not a missing one: %v", err)
	}

	_, registry := runGateFixture(t)

	for _, tc := range []struct {
		standardID string
		params     map[string]string
		want       error
	}{
		{"nope", nil, framework.ErrUnknownStandard},
		{"rls19-road", map[string]string{"grid_resolution_m": "abc"}, framework.ErrInvalidParameter},
	} {
		_, err := sourcereview.Answer(sourcereview.Request{
			CRS: "EPSG:25832", Model: json.RawMessage(validModelFeatureCollection), StandardID: tc.standardID, Params: tc.params,
		}, func(id string) (framework.ResolvedProfile, error) { return registry.Resolve(id, "", "") })
		if !stderrors.Is(err, tc.want) {
			t.Errorf("source review: %v is not %q", err, tc.want)
		}
	}
}
