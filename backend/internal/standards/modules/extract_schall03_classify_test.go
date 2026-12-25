package modules

import (
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/roadrail"
)

// The extractor reads a track and a Rangier source by the keys roadrail
// classifies them by. The constants stay spelt out here, because the map
// editor's tests read them off this package's source.
func TestSchall03SourceKeysAreRoadrails(t *testing.T) {
	t.Parallel()

	if propSchall03Operations != roadrail.Schall03OperationsKey || propSchall03RangierKind != roadrail.Schall03YardKindKey {
		t.Fatalf("extractor keys %q, %q; roadrail classifies by %q, %q",
			propSchall03Operations, propSchall03RangierKind, roadrail.Schall03OperationsKey, roadrail.Schall03YardKindKey)
	}
}

// A road in the model of a rail run is left out, by name, and the rail is
// computed; the scene records which roads it left out for the run log.
func TestExtractSchall03NormativeSceneLeavesRoadsOut(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+normativeTrackFeature+`,{
		"id": "road-1", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 40], [100, 40]], "properties": {"highway": "secondary", "traffic_day_pkw": 600}
	},{
		"id": "road-2", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 60], [100, 60]], "properties": {"rls19_directional_sources": []}
	},{
		"id": "fan", "kind": "source", "source_type": "point", "geometry_type": "Point",
		"coordinates": [50, 80], "properties": {"iso9613_sound_power_level_db": 95}
	},{
		"id": "plant", "kind": "source", "source_type": "area", "geometry_type": "Polygon",
		"coordinates": [[[0, 90], [10, 90], [10, 100], [0, 90]]], "properties": {"industry_sound_power_level_db": 100}
	},{
		"id": "departure", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 120], [100, 120]], "properties": {"aircraft_class": "jet", "movement_day_per_hour": 2}
	}]`)

	scene, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err != nil {
		t.Fatalf("extract normative scene: %v", err)
	}

	if len(scene.Segments) != 1 || strings.Join(scene.LeftOutSources, ",") != "road-1,road-2,fan,plant,departure" {
		t.Fatalf("segments %d, left out %v; want the track, and every other standard's source left out", len(scene.Segments), scene.LeftOutSources)
	}
}

// A rail line without schall03 data — an OSM railway, a CNOSSOS rail line, a
// train count — is the run's own subject described for another module, and is
// refused by name, never left out.
func TestExtractSchall03NormativeSceneRefusesARailLineWithoutSchall03Data(t *testing.T) {
	t.Parallel()

	for name, properties := range map[string]string{
		"an OSM railway":      `{"railway": "rail"}`,
		"a CNOSSOS rail line": `{"rail_track_type": "ballasted", "traffic_day_trains_per_hour": 4}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := decodeNormativeModel(t, "["+normativeTrackFeature+`,{
				"id": "rail-2", "kind": "source", "source_type": "line", "geometry_type": "LineString",
				"coordinates": [[0, 40], [100, 40]], "properties": `+properties+`}]`)

			_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
			if err == nil {
				t.Fatal("a rail line without schall03_operations was not refused")
			}

			for _, want := range []string{`"rail-2"`, "rail line", "schall03_operations"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}

			if strings.Contains(err.Error(), "review_status") {
				t.Errorf("error %q suggests rejecting the rail line, which would drop it from every run", err)
			}
		})
	}
}

// A model of roads alone has nothing for a rail run to compute.
func TestExtractSchall03NormativeSceneRefusesAModelOfRoadsAlone(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[{
		"id": "road-1", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 40], [100, 40]], "properties": {"highway": "secondary"}
	}]`)

	_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err == nil {
		t.Fatal("a model of roads alone ran")
	}
}

// A feature marked as both a road and a rail line is refused, naming both.
func TestExtractSchall03NormativeSceneRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+normativeTrackFeature+`,{
		"id": "tram-street", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 40], [100, 40]], "properties": {"highway": "tertiary", "railway": "tram"}
	}]`)

	_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err == nil {
		t.Fatal("a feature with road and rail markers was not refused")
	}

	for _, want := range []string{`"tram-street"`, "highway", "railway"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
