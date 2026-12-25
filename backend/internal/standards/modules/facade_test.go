package modules

import (
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/facadeset"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/results"
)

const facadeKeyOfHouseAEdge0 = `"facade":{"building_ref":"a","part":0,"ring":0,"edge":0,"from":[0,0],"to":[10,0]}`

// The facade attributes reach a receiver table row only as a complete set,
// which is the only shape results.ReceiverTable accepts.
func TestFacadeAttributesReachTheTableOnlyComplete(t *testing.T) {
	t.Parallel()

	storey := 1
	set := ReceiverSet{Facade: map[string]facadeset.Attributes{
		"full":    {PlacementRule: geo.PlacementRLS19Facade, Facade: &geo.FacadeKey{BuildingRef: "a"}, Storey: &storey},
		"no-rule": {Facade: &geo.FacadeKey{BuildingRef: "a"}, Storey: &storey},
	}}

	full := set.tableRecord(results.ReceiverRecord{ID: "full"})
	if full.Facade == nil || full.Facade.BuildingRef != "a" || *full.Storey != 1 || full.PlacementRule != geo.PlacementRLS19Facade {
		t.Fatalf("full = %+v", full)
	}

	partial := set.tableRecord(results.ReceiverRecord{ID: "no-rule"})
	if partial.Facade != nil || partial.Storey != nil || partial.PlacementRule != "" {
		t.Fatalf("partial = %+v", partial)
	}
}

// mustCustomReceiverSet resolves model's custom receiver set as a run would.
func mustCustomReceiverSet(t *testing.T, model modelgeojson.Model) ReceiverSet {
	t.Helper()

	receivers, err := ExplicitReceivers(model)
	if err != nil {
		t.Fatalf("read custom receivers: %v", err)
	}

	listed, rejected, err := facadeset.Custom(receivers, model)
	if err != nil {
		t.Fatalf("resolve custom receivers: %v", err)
	}

	return ReceiverSet{Mode: ReceiverModeCustom, Listed: listed.Receivers, Facade: listed.Facade, Rejected: rejected}
}

// The facade link is what the own-facade rules of RLS-19 and Schall 03 read,
// so it has to survive every step between the model and the compute.
func TestFacadeLinksReachTheRoadAndRailCompute(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[
		{"id": "linked", "kind": "receiver", "height_m": 3, "geometry_type": "Point", "coordinates": [5, -0.05],
		 "properties": {`+facadeKeyOfHouseAEdge0+`}},
		{"id": "free", "kind": "receiver", "height_m": 3, "geometry_type": "Point", "coordinates": [5, -9], "properties": {}}
	]`)

	receivers, _, _, err := resolveGridReceivers(model, mustCustomReceiverSet(t, model), nil)
	if err != nil {
		t.Fatal(err)
	}

	inputs, _, err := schall03ReceiverInputs(receivers, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(receivers) != 2 || len(inputs) != 2 {
		t.Fatalf("got %d receivers and %d rail inputs, want 2 and 2", len(receivers), len(inputs))
	}

	want := geo.FacadeKey{BuildingRef: "a", To: geo.Point2D{X: 10}}

	for what, got := range map[string]*geo.FacadeKey{"road": receivers[0].OwnFacade, "rail": inputs[0].OwnFacade} {
		if got == nil || *got != want {
			t.Errorf("%s: own facade = %+v, want %+v", what, got, want)
		}
	}

	if receivers[1].OwnFacade != nil || inputs[1].OwnFacade != nil {
		t.Errorf("an unlinked receiver carries a facade: %+v, %+v", receivers[1], inputs[1])
	}
}

// A MultiPolygon's parts are buildings with ids of their own, and a facade
// link names the feature.
func TestRLS19BuildingPartsNameTheirFeature(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[
		{"id": "block", "kind": "building", "height_m": 8, "geometry_type": "MultiPolygon", "properties": {"height_m": 8},
		 "coordinates": [[[[0,0],[5,0],[5,5],[0,5],[0,0]]], [[[9,0],[14,0],[14,5],[9,5],[9,0]]]]},
		{"id": "house", "kind": "building", "height_m": 8, "geometry_type": "Polygon", "properties": {"height_m": 8},
		 "coordinates": [[[20,0],[25,0],[25,5],[20,5],[20,0]]]}
	]`)

	buildings, err := extractRLS19Buildings(model)
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(buildings))
	for i, b := range buildings {
		got[i] = b.ID + "|" + b.BuildingRef
	}

	if want := []string{"block-01|block", "block-02|block", "house|"}; !slices.Equal(got, want) {
		t.Errorf("buildings = %v, want %v", got, want)
	}
}
