package roadrail_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/standards/schall03"
)

func TestClassifySchall03(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		properties map[string]any
		want       roadrail.Schall03Class
		otherKey   string
		railKey    string
	}{
		"a track":              {map[string]any{"schall03_operations": []any{}}, roadrail.Schall03Track, "", ""},
		"a Rangier source":     {map[string]any{"schall03_yard_kind": "gleisbremse"}, roadrail.Schall03Rangier, "", ""},
		"both":                 {map[string]any{"schall03_operations": []any{}, "schall03_yard_kind": "x"}, roadrail.Schall03TrackAndRangier, "", ""},
		"an OSM road":          {map[string]any{"highway": "primary", "lane_count": 2.0}, roadrail.Schall03Other, "highway", ""},
		"an RLS-19 road":       {map[string]any{"traffic_day_pkw": 900.0, "speed_pkw_kph": 50.0}, roadrail.Schall03Other, "speed_pkw_kph", ""},
		"a road_ key":          {map[string]any{"road_surface_type": "SMA"}, roadrail.Schall03Other, "road_surface_type", ""},
		"an rls19_ key":        {map[string]any{"rls19_directional_sources": []any{}}, roadrail.Schall03Other, "rls19_directional_sources", ""},
		"a CNOSSOS road count": {map[string]any{"traffic_day_light_vph": 300.0}, roadrail.Schall03Other, "traffic_day_light_vph", ""},
		"a street width":       {map[string]any{"street_width_m": 12.0}, roadrail.Schall03Other, "street_width_m", ""},
		"an ISO 9613-2 point source": {
			map[string]any{"iso9613_sound_power_level_db": 95.0, "iso9613_source_height_m": 2.0}, roadrail.Schall03Other, "iso9613_sound_power_level_db", "",
		},
		"a CNOSSOS industry source": {
			map[string]any{"industry_sound_power_level_db": 100.0, "operation_night_factor": 0.5}, roadrail.Schall03Other, "industry_sound_power_level_db", "",
		},
		"an aircraft source": {
			map[string]any{"airport_id": "XYZ", "aircraft_class": "jet", "movement_day_per_hour": 4.0}, roadrail.Schall03Other, "aircraft_class", "",
		},
		"a flight track height": {map[string]any{"track_start_height_m": 0.0}, roadrail.Schall03Other, "track_start_height_m", ""},
		"a bare line":           {nil, roadrail.Schall03Unknown, "", ""},
		"an empty road key":     {map[string]any{"highway": ""}, roadrail.Schall03Unknown, "", ""},
		"a CNOSSOS rail line":   {map[string]any{"rail_track_type": "ballasted"}, roadrail.Schall03Rail, "", "rail_track_type"},
		"an OSM railway":        {map[string]any{"railway": "rail"}, roadrail.Schall03Rail, "", "railway"},
		"a train count is rail, not road traffic": {
			map[string]any{"traffic_day_trains_per_hour": 4.0}, roadrail.Schall03Rail, "", "traffic_day_trains_per_hour",
		},
		"a stray schall03 key": {map[string]any{"schall03_fahrbahn": "schwellengleis"}, roadrail.Schall03Rail, "", "schall03_fahrbahn"},
		"road and rail": {
			map[string]any{"highway": "tertiary", "railway": "tram"}, roadrail.Schall03OtherAndRail, "highway", "railway",
		},
		"industry and rail": {
			map[string]any{"industry_source_category": "plant", "rail_on_bridge": true}, roadrail.Schall03OtherAndRail, "industry_source_category", "rail_on_bridge",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := roadrail.ClassifySchall03(testCase.properties)
			if got.Class != testCase.want || got.OtherKey != testCase.otherKey || got.RailKey != testCase.railKey {
				t.Fatalf("classify = %+v, want class %d other %q rail %q", got, testCase.want, testCase.otherKey, testCase.railKey)
			}
		})
	}
}

// The engine resolves as `aconiq run` resolves it: auto and normative need a
// track or a Rangier source, preview never does, and anything else is no
// engine at all.
func TestResolveSchall03Engine(t *testing.T) {
	t.Parallel()

	withTrack := decodeModel(t, `[{"id": "t", "kind": "source", "source_type": "line", "properties": {"schall03_operations": []}}]`)
	withYard := decodeModel(t, `[{"id": "y", "kind": "source", "source_type": "point", "properties": {"schall03_yard_kind": "gleisbremse"}}]`)
	roadsOnly := decodeModel(t, `[{"id": "r", "kind": "source", "source_type": "line", "properties": {"highway": "residential"}}]`)

	for name, testCase := range map[string]struct {
		configured string
		tracks     bool
		want       string
		wantErr    error
	}{
		"auto over a track":         {schall03.EngineAuto, true, schall03.EngineNormative, nil},
		"normative over a track":    {schall03.EngineNormative, true, schall03.EngineNormative, nil},
		"preview over a track":      {schall03.EnginePreview, true, schall03.EnginePreview, nil},
		"auto over roads alone":     {schall03.EngineAuto, false, "", roadrail.ErrSchall03TracksMissing},
		"normative over roads only": {schall03.EngineNormative, false, "", roadrail.ErrSchall03TracksMissing},
		"preview over roads alone":  {schall03.EnginePreview, false, schall03.EnginePreview, nil},
		"an engine that is none":    {"fast", true, "", roadrail.ErrSchall03EngineInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := roadsOnly
			if testCase.tracks {
				model = withTrack
			}

			got, err := roadrail.ResolveSchall03Engine(testCase.configured, model)
			if got != testCase.want || !errors.Is(err, testCase.wantErr) {
				t.Fatalf("resolve %q = %q, %v; want %q, %v", testCase.configured, got, err, testCase.want, testCase.wantErr)
			}
		})
	}

	if got, err := roadrail.ResolveSchall03Engine(schall03.EngineAuto, withYard); got != schall03.EngineNormative || err != nil {
		t.Fatalf("auto over a yard alone = %q, %v; want normative", got, err)
	}
}

// The rule a run of each standard leaves another standard's sources out by:
// an RLS-19 run its rail sources, a normative Schall 03 run the roads, plants
// and flight tracks, and every other run nothing.
func TestRunLeaveOut(t *testing.T) {
	t.Parallel()

	model := decodeModel(t, `[
	{"id": "track", "kind": "source", "source_type": "line", "properties": {"schall03_operations": []}},
	{"id": "road", "kind": "source", "source_type": "line", "properties": {"highway": "residential"}},
	{"id": "fan", "kind": "source", "source_type": "point", "properties": {"iso9613_sound_power_level_db": 95}},
	{"id": "wall", "kind": "barrier", "properties": {"highway": "residential", "height_m": 2}},
	{"id": "plain", "kind": "source", "source_type": "line"}
]`)

	for name, testCase := range map[string]struct {
		standardID string
		params     map[string]string
		want       []string
	}{
		"rls19-road leaves the rail out":             {"rls19-road", nil, []string{"track"}},
		"schall03 auto leaves the others out":        {"schall03", nil, []string{"road", "fan"}},
		"schall03 normative leaves the others out":   {"schall03", map[string]string{"schall03_engine": "normative"}, []string{"road", "fan"}},
		"schall03 preview leaves nothing out":        {"schall03", map[string]string{"schall03_engine": "preview"}, []string{}},
		"schall03 with no engine leaves nothing out": {"schall03", map[string]string{"schall03_engine": "fast"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			leaveOut := roadrail.RunLeaveOut(testCase.standardID, testCase.params)
			if leaveOut == nil {
				t.Fatal("no rule")
			}

			ids, err := leaveOut(model)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(ids, testCase.want) {
				t.Fatalf("left out %v; want %v", ids, testCase.want)
			}
		})
	}

	if roadrail.RunLeaveOut("iso9613", nil) != nil {
		t.Fatal("an iso9613 run leaves sources out")
	}
}

// A normative Schall 03 run over a model that has no track leaves nothing
// out: the run refuses it, in its own words.
func TestRunLeaveOutLeavesNothingOutOfASchall03RunWithoutTracks(t *testing.T) {
	t.Parallel()

	model := decodeModel(t, `[{"id": "road", "kind": "source", "source_type": "line", "properties": {"highway": "residential"}}]`)

	ids, err := roadrail.RunLeaveOut("schall03", nil)(model)
	if err != nil || len(ids) != 0 {
		t.Fatalf("left out %v, %v; want nothing", ids, err)
	}
}

// The parameters RunLeaveOut reads are the ones LeaveOutParams names, and
// nothing else changes what it leaves out: the run dialog asks again only
// when one of them changes.
func TestRunLeaveOutReadsOnlyLeaveOutParams(t *testing.T) {
	t.Parallel()

	if !slices.Equal(roadrail.LeaveOutParams(), []string{schall03.ParamEngine}) {
		t.Fatalf("LeaveOutParams = %v, want %q", roadrail.LeaveOutParams(), schall03.ParamEngine)
	}

	model := decodeModel(t, `[
	{"id": "track", "kind": "source", "source_type": "line", "properties": {"schall03_operations": []}},
	{"id": "road", "kind": "source", "source_type": "line", "properties": {"highway": "residential"}}
]`)

	for _, standardID := range []string{"rls19-road", "schall03"} {
		want, err := roadrail.RunLeaveOut(standardID, map[string]string{"schall03_engine": "auto"})(model)
		if err != nil {
			t.Fatal(err)
		}

		got, err := roadrail.RunLeaveOut(standardID, map[string]string{
			"schall03_engine": "auto", "grid_resolution_m": "5", "segment_length_mode": "distance_scaled",
		})(model)
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: left out %v with other parameters, %v without", standardID, got, want)
		}
	}
}
