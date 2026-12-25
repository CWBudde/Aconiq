package modules

import (
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/roadrail"
)

// rls19MixedModelFeatures is a road, an OSM rail line, a Schall 03 Rangier
// point source and a rail area: everything but the road is left out, the
// point and the area before the source-type and Parkplatz checks would refuse
// them.
const rls19MixedModelFeatures = `[
	{"id": "road", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 0], [100, 0]], "properties": {"highway": "residential"}},
	{"id": "rail", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 50], [100, 50]], "properties": {"railway": "rail"}},
	{"id": "retarder", "kind": "source", "source_type": "point", "geometry_type": "Point",
	 "coordinates": [50, 80], "properties": {"schall03_yard_kind": "gleisbremse"}},
	{"id": "yard", "kind": "source", "source_type": "area", "geometry_type": "Polygon",
	 "coordinates": [[[0, 100], [100, 100], [100, 150], [0, 150], [0, 100]]], "properties": {"rail_track_type": "ballasted"}}
]`

func TestExtractRLS19RoadSourcesLeavesRailSourcesOut(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, rls19MixedModelFeatures)

	sources, _, err := extractRLS19RoadSources(model, laneCountTestOptions(), []string{"line", "area"})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}

	if len(sources) != 1 || sources[0].ID != "road" {
		t.Fatalf("sources %+v; want the road alone", sources)
	}

	parking, _, err := extractRLS19ParkingSources(model)
	if err != nil {
		t.Fatalf("extract parking: %v", err)
	}

	if len(parking) != 0 {
		t.Fatalf("parking sources %+v; want none, the rail area left out", parking)
	}

	leftOut, err := roadrail.RLS19LeftOut(model)
	if err != nil || strings.Join(leftOut, ",") != "rail,retarder,yard" {
		t.Fatalf("left out %v (%v); want rail,retarder,yard", leftOut, err)
	}
}

func TestExtractRLS19RoadSourcesRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[
	{"id": "tram-street", "kind": "source", "source_type": "line", "geometry_type": "LineString",
	 "coordinates": [[0, 40], [100, 40]], "properties": {"highway": "tertiary", "railway": "tram"}}
]`)

	_, _, err := extractRLS19RoadSources(model, laneCountTestOptions(), []string{"line"})
	if err == nil {
		t.Fatal("a feature with road and rail markers was not refused")
	}

	for _, want := range []string{`"tram-street"`, "highway", "railway"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
