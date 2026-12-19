package roadrail_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadrail"
)

func TestClassify(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		properties map[string]any
		want       roadrail.Class
		roadKey    string
		railKey    string
	}{
		"an OSM road":                {map[string]any{"highway": "primary", "lane_count": 2.0}, roadrail.Road, "", ""},
		"an RLS-19 road":             {map[string]any{"traffic_day_pkw": 900.0, "speed_pkw_kph": 50.0}, roadrail.Road, "", ""},
		"a plain line is a road":     {nil, roadrail.Road, "", ""},
		"a generic key is no marker": {map[string]any{"surface_type": "SMA", "gradient_percent": 2.0}, roadrail.Road, "", ""},
		"an empty rail key":          {map[string]any{"railway": ""}, roadrail.Road, "", ""},
		"an OSM railway":             {map[string]any{"railway": "rail"}, roadrail.Rail, "", "railway"},
		"a CNOSSOS rail line":        {map[string]any{"rail_track_type": "ballasted"}, roadrail.Rail, "", "rail_track_type"},
		"a Schall 03 track":          {map[string]any{"schall03_operations": []any{}}, roadrail.Rail, "", "schall03_operations"},
		"a Schall 03 Rangier source": {map[string]any{"schall03_yard_kind": "gleisbremse"}, roadrail.Rail, "", "schall03_yard_kind"},
		"a train count is rail, not road traffic": {
			map[string]any{"traffic_day_trains_per_hour": 4.0}, roadrail.Rail, "", "traffic_day_trains_per_hour",
		},
		"a rail line with a generic key": {
			map[string]any{"railway": "rail", "gradient_percent": 1.0, "elevation_m": 3.0}, roadrail.Rail, "", "railway",
		},
		"road and rail": {
			map[string]any{"highway": "tertiary", "railway": "tram"}, roadrail.RoadAndRail, "highway", "railway",
		},
		"road traffic and a Schall 03 track": {
			map[string]any{"traffic_day_pkw": 900.0, "schall03_operations": []any{}}, roadrail.RoadAndRail, "traffic_day_pkw", "schall03_operations",
		},
		"a Parkplatz with a rail key": {
			map[string]any{"rls19_parking_num_spaces": 40.0, "rail_on_bridge": true}, roadrail.RoadAndRail, "rls19_parking_num_spaces", "rail_on_bridge",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := roadrail.Classify(testCase.properties)
			if got.Class != testCase.want || got.RoadKey != testCase.roadKey || got.RailKey != testCase.railKey {
				t.Fatalf("got %+v, want class %d with road key %q and rail key %q", got, testCase.want, testCase.roadKey, testCase.railKey)
			}
		})
	}
}

func TestIsRoadDataKey(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]bool{
		"highway": true, "lane_count": true, "street_width_m": true, "speed_krad_kph": true,
		"road_surface_type": true, "rls19_directional_sources": true, "traffic_night_lkw2": true,
		"traffic_day_trains_per_hour": false, "surface_type": false, "railway": false, "industry_x": false,
	} {
		if got := roadrail.IsRoadDataKey(key); got != want {
			t.Errorf("IsRoadDataKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func decodeModel(t *testing.T, features string) modelgeojson.Model {
	t.Helper()

	var model modelgeojson.Model

	err := json.Unmarshal([]byte(`{"features":`+features+`}`), &model)
	if err != nil {
		t.Fatalf("decode model: %v", err)
	}

	return model
}

// The left-out sources are named in model order, whatever their geometry;
// only sources are read.
func TestRLS19LeftOut(t *testing.T) {
	t.Parallel()

	model := decodeModel(t, `[
	{"id": "road", "kind": "source", "source_type": "line", "properties": {"highway": "residential"}},
	{"id": "rail", "kind": "source", "source_type": "line", "properties": {"railway": "rail"}},
	{"id": "wall", "kind": "barrier", "properties": {"railway": "rail", "height_m": 2}},
	{"id": "plain", "kind": "source", "source_type": "line"},
	{"id": "retarder", "kind": "source", "source_type": "point", "properties": {"schall03_yard_kind": "gleisbremse"}}
]`)

	ids, err := roadrail.RLS19LeftOut(model)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(ids, []string{"rail", "retarder"}) {
		t.Fatalf("left out %v; want rail and retarder", ids)
	}
}

func TestRLS19LeftOutRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	model := decodeModel(t, `[
	{"id": "tram-street", "kind": "source", "source_type": "line", "properties": {"highway": "tertiary", "railway": "tram"}}
]`)

	_, err := roadrail.RLS19LeftOut(model)
	if err == nil {
		t.Fatal("a source with road and rail markers was not refused")
	}

	for _, want := range []string{`"tram-street"`, `road data ("highway")`, `rail data ("railway")`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
