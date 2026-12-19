package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

func TestClassifySchall03Source(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		properties map[string]any
		want       schall03SourceClass
		otherKey   string
		railKey    string
	}{
		"a track":              {map[string]any{"schall03_operations": []any{}}, schall03SourceTrack, "", ""},
		"a Rangier source":     {map[string]any{"schall03_yard_kind": "gleisbremse"}, schall03SourceRangier, "", ""},
		"both":                 {map[string]any{"schall03_operations": []any{}, "schall03_yard_kind": "x"}, schall03SourceTrackAndRangier, "", ""},
		"an OSM road":          {map[string]any{"highway": "primary", "lane_count": 2.0}, schall03SourceOther, "highway", ""},
		"an RLS-19 road":       {map[string]any{"traffic_day_pkw": 900.0, "speed_pkw_kph": 50.0}, schall03SourceOther, "speed_pkw_kph", ""},
		"a road_ key":          {map[string]any{"road_surface_type": "SMA"}, schall03SourceOther, "road_surface_type", ""},
		"an rls19_ key":        {map[string]any{"rls19_directional_sources": []any{}}, schall03SourceOther, "rls19_directional_sources", ""},
		"a CNOSSOS road count": {map[string]any{"traffic_day_light_vph": 300.0}, schall03SourceOther, "traffic_day_light_vph", ""},
		"a street width":       {map[string]any{"street_width_m": 12.0}, schall03SourceOther, "street_width_m", ""},
		"an ISO 9613-2 point source": {
			map[string]any{"iso9613_sound_power_level_db": 95.0, "iso9613_source_height_m": 2.0}, schall03SourceOther, "iso9613_sound_power_level_db", "",
		},
		"a CNOSSOS industry source": {
			map[string]any{"industry_sound_power_level_db": 100.0, "operation_night_factor": 0.5}, schall03SourceOther, "industry_sound_power_level_db", "",
		},
		"an aircraft source": {
			map[string]any{"airport_id": "XYZ", "aircraft_class": "jet", "movement_day_per_hour": 4.0}, schall03SourceOther, "aircraft_class", "",
		},
		"a flight track height": {map[string]any{"track_start_height_m": 0.0}, schall03SourceOther, "track_start_height_m", ""},
		"a bare line":           {nil, schall03SourceUnknown, "", ""},
		"an empty road key":     {map[string]any{"highway": ""}, schall03SourceUnknown, "", ""},
		"a CNOSSOS rail line":   {map[string]any{"rail_track_type": "ballasted"}, schall03SourceRail, "", "rail_track_type"},
		"an OSM railway":        {map[string]any{"railway": "rail"}, schall03SourceRail, "", "railway"},
		"a train count is rail, not road traffic": {
			map[string]any{"traffic_day_trains_per_hour": 4.0}, schall03SourceRail, "", "traffic_day_trains_per_hour",
		},
		"a stray schall03 key": {map[string]any{"schall03_fahrbahn": "schwellengleis"}, schall03SourceRail, "", "schall03_fahrbahn"},
		"road and rail": {
			map[string]any{"highway": "tertiary", "railway": "tram"}, schall03SourceOtherAndRail, "highway", "railway",
		},
		"industry and rail": {
			map[string]any{"industry_source_category": "plant", "rail_on_bridge": true}, schall03SourceOtherAndRail, "industry_source_category", "rail_on_bridge",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := classifySchall03Source(modelgeojson.Feature{ID: "f", Kind: modelgeojson.FeatureKindSource, Properties: testCase.properties})
			if got.class != testCase.want || got.otherKey != testCase.otherKey || got.railKey != testCase.railKey {
				t.Fatalf("classify = %+v, want class %d other %q rail %q", got, testCase.want, testCase.otherKey, testCase.railKey)
			}
		})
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

// Through the CLI: the road is left out, the run log says which, and the run
// completes.
func TestRunSchall03LeavesRoadsOutOfAMixedModel(t *testing.T) {
	t.Parallel()

	roads := make([]string, 0, 22)
	for i := range 22 {
		roads = append(roads, fmt.Sprintf(`
    {"type": "Feature",
     "properties": {"id": "road-%02d", "kind": "source", "source_type": "line", "highway": "residential", "lane_count": 2},
     "geometry": {"type": "LineString", "coordinates": [[0, %d], [200, %d]]}}`, i+1, 30+i, 30+i))
	}

	features := append([]string{rangierStreckeFeature, rangierReceiverFeatures}, roads...)
	projectDir := initRangierProject(t, features...)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, projectDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	wantIDs := make([]string, 0, 20)
	for i := range 20 {
		wantIDs = append(wantIDs, fmt.Sprintf("road-%02d", i+1))
	}

	want := "schall03_left_out_sources=22 ids=" + strings.Join(wantIDs, ",") + ",…"
	if !strings.Contains(string(logPayload), want) {
		t.Fatalf("run.log does not contain %q:\n%s", want, logPayload)
	}

	if strings.Contains(string(logPayload), "road-21") {
		t.Fatalf("run.log lists more than 20 left-out roads:\n%s", logPayload)
	}
}

// A rail run over a model without roads logs no left-out line.
func TestRunSchall03LogsNoLeftOutSourcesWhenThereAreNone(t *testing.T) {
	t.Parallel()

	projectDir := initRangierProject(t, rangierStreckeFeature, rangierReceiverFeatures)

	mustRunCLI(t, "--project", projectDir, "run", "--standard", "schall03", "--receiver-mode", "custom")

	logPayload, err := os.ReadFile(filepath.Join(latestRunDir(t, projectDir), "run.log"))
	if err != nil {
		t.Fatalf("read run.log: %v", err)
	}

	if strings.Contains(string(logPayload), "schall03_left_out_sources") {
		t.Fatalf("run.log reports left-out roads where there are none:\n%s", logPayload)
	}
}
