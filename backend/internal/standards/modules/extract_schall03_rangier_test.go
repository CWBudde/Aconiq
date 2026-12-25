package modules

import (
	"reflect"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// schall03ProfileSourceTypes is what the schall03 profile admits: line tracks
// and line yard sources, and the yard's point sources.
var schall03ProfileSourceTypes = []string{"line", "point"}

// rangierPointFeature is a Gleisbremse: a Beiblatt 3 Punktschallquelle.
const rangierPointFeature = `{
	"id": "brake-1",
	"kind": "source",
	"source_type": "point",
	"geometry_type": "Point",
	"coordinates": [40, 30],
	"properties": {
		"schall03_yard_kind": "gleisbremse",
		"schall03_yard_brake": "schraubenbremse",
		"schall03_yard_brake_elements": 12,
		"schall03_yard_events_per_hour_day": 6.5,
		"schall03_yard_events_per_hour_night": 3,
		"elevation_m": 2.5,
		"schall03_water_body_fraction": 0.25
	}
}`

// rangierLineFeature is a Kurvenfahrgeräusch along a yard curve: a Beiblatt 3
// Linienschallquelle, with the friction modifier Tabelle 11 row 4 rewards.
const rangierLineFeature = `{
	"id": "curve-1",
	"kind": "source",
	"source_type": "line",
	"geometry_type": "LineString",
	"coordinates": [[0, 50], [60, 60], [120, 50]],
	"properties": {
		"schall03_yard_kind": "kurvenfahrgeraeusch",
		"schall03_yard_events_per_hour_day": 20,
		"schall03_yard_events_per_hour_night": 12,
		"schall03_yard_friction_modifier": true
	}
}`

// rangierAbdrueckenFeature is Abdrücken over the Ablaufberg, Tabelle 10 row 5.
const rangierAbdrueckenFeature = `{
	"id": "push-1",
	"kind": "source",
	"source_type": "line",
	"geometry_type": "LineString",
	"coordinates": [[0, 80], [150, 80]],
	"properties": {
		"schall03_yard_kind": "abdruecken",
		"schall03_yard_fz": 8,
		"schall03_yard_speed_kph": 5,
		"schall03_yard_events_per_hour_day": 2,
		"schall03_yard_events_per_hour_night": 1
	}
}`

// rangierMovementTrackFeature is a yard movement track, Tabelle 10 rows 2 and
// 3: a track whose operations the Festlegungen compute at 70 km/h.
const rangierMovementTrackFeature = `{
	"id": "yard-track-1",
	"kind": "source",
	"source_type": "line",
	"geometry_type": "LineString",
	"coordinates": [[0, 100], [200, 100]],
	"properties": {
		"schall03_yard_movements": true,
		"schall03_operations": [
			{"zugart": "Gueterzug-E-Lok", "trains_per_hour_day": 3, "trains_per_hour_night": 2},
			{"fz_composition": [{"fz": 8, "count": 1}, {"fz": 10, "count": 10}], "trains_per_hour_day": 1, "trains_per_hour_night": 1}
		]
	}
}`

func TestExtractSchall03NormativeSceneReadsRangierSources(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+rangierPointFeature+","+rangierLineFeature+","+rangierAbdrueckenFeature+"]")

	scene, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err != nil {
		t.Fatalf("extract normative scene: %v", err)
	}

	if len(scene.Segments) != 0 || len(scene.RangierSources) != 3 {
		t.Fatalf("got %d segments and %d rangier sources, want 0 and 3", len(scene.Segments), len(scene.RangierSources))
	}

	brake := scene.RangierSources[0]

	want := schall03.RangierSource{
		ID: "brake-1", Kind: schall03.RangierGleisbremse, Geometry: []geo.Point2D{{X: 40, Y: 30}},
		ElevationM: 2.5, EventsPerHourDay: 6.5, EventsPerHourNight: 3,
		Brake: schall03.RangierBrakeSchraubenbremse, BrakeElements: 12, WaterBodyFractionW: 0.25,
	}
	if !reflect.DeepEqual(brake, want) {
		t.Errorf("brake = %+v, want %+v", brake, want)
	}

	curve := scene.RangierSources[1]
	if curve.Kind != schall03.RangierKurvenfahrgeraeusch || len(curve.Geometry) != 3 || !curve.FrictionModifier ||
		curve.EventsPerHourDay != 20 || curve.EventsPerHourNight != 12 {
		t.Errorf("curve = %+v", curve)
	}

	push := scene.RangierSources[2]
	if push.Kind != schall03.RangierAbdruecken || push.Fz != 8 || push.SpeedKPH != 5 || len(push.Geometry) != 2 {
		t.Errorf("abdruecken = %+v", push)
	}
}

// A multi-part feature is one source per part, each carrying the feature's
// counts, as a multi-part track carries its operations on every part.
func TestExtractSchall03NormativeSceneSplitsMultipartRangierSources(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[{
		"id": "stoss", "kind": "source", "source_type": "point", "geometry_type": "MultiPoint",
		"coordinates": [[10, 10], [20, 10]],
		"properties": {
			"schall03_yard_kind": "auflaufstoss", "schall03_yard_technik": "modern",
			"schall03_yard_events_per_hour_day": 4, "schall03_yard_events_per_hour_night": 2
		}
	}]`)

	scene, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err != nil {
		t.Fatalf("extract normative scene: %v", err)
	}

	if len(scene.RangierSources) != 2 {
		t.Fatalf("got %d rangier sources, want 2", len(scene.RangierSources))
	}

	for i, wantID := range []string{"stoss-01", "stoss-02"} {
		source := scene.RangierSources[i]
		if source.ID != wantID || source.EventsPerHourDay != 4 || source.Technik != schall03.RangierTechnikModern {
			t.Errorf("source %d = %+v, want id %s with the feature's counts", i, source, wantID)
		}
	}
}

// A yard movement track takes its speed from the Festlegungen zu Tabelle 10,
// not from the Zugart: the default speed the Zugart supplies is dropped, and no
// Streckenhöchstgeschwindigkeit is asked for.
func TestExtractSchall03NormativeSceneReadsRangierMovementTracks(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+rangierMovementTrackFeature+"]")

	scene, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err != nil {
		t.Fatalf("extract normative scene: %v", err)
	}

	if len(scene.Segments) != 1 {
		t.Fatalf("got %d segments, want 1", len(scene.Segments))
	}

	segment := scene.Segments[0]
	if !segment.Rangier || segment.StreckeMaxKPH != 0 {
		t.Fatalf("segment = %+v, want a yard movement track with no Streckenhöchstgeschwindigkeit", segment)
	}

	for i, op := range segment.Operations {
		if op.SpeedKPH != 0 {
			t.Errorf("operation %d SpeedKPH = %v, want 0: a yard movement is computed at %g km/h", i, op.SpeedKPH, schall03.RangierMovementSpeedKPH)
		}
	}

	if segment.Operations[0].TrainType != "Gueterzug-E-Lok" {
		t.Errorf("operation 0 TrainType = %q", segment.Operations[0].TrainType)
	}
}

// schall03_yard_movements: false is a Strecke, and keeps everything a Strecke
// needs.
func TestExtractSchall03NormativeSceneTreatsFalseYardMovementsAsAStrecke(t *testing.T) {
	t.Parallel()

	feature := strings.Replace(normativeTrackFeature, `"schall03_is_station": true,`, `"schall03_is_station": true, "schall03_yard_movements": false,`, 1)
	model := decodeNormativeModel(t, "["+feature+"]")

	scene, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err != nil {
		t.Fatalf("extract normative scene: %v", err)
	}

	if scene.Segments[0].Rangier || scene.Segments[0].Operations[0].SpeedKPH != 300 {
		t.Fatalf("segment = %+v, want a Strecke at the Zugart's speed", scene.Segments[0])
	}
}

// A yard-only model is a model with something to compute, and the `auto`
// engine resolves to the normative chain on it.
func TestSchall03EngineResolvesNormativeOnAYardOnlyModel(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+rangierPointFeature+"]")

	if !roadrail.HasSchall03NormativeTracks(model) {
		t.Fatal("a model with a Rangier source reports no normative sources")
	}

	engine, err := resolveSchall03Engine(schall03.EngineAuto, model)
	if err != nil || engine != schall03.EngineNormative {
		t.Fatalf("resolveSchall03Engine(auto) = %q, %v, want normative", engine, err)
	}
}

func TestExtractSchall03NormativeSceneRefusesRangierMistakes(t *testing.T) {
	t.Parallel()

	const events = `"schall03_yard_events_per_hour_day": 1, "schall03_yard_events_per_hour_night": 1`

	point := func(properties string) string {
		return `[{"id": "src", "kind": "source", "source_type": "point", "geometry_type": "Point",
			"coordinates": [0, 0], "properties": {` + properties + `}}]`
	}
	line := func(properties string) string {
		return `[{"id": "src", "kind": "source", "source_type": "line", "geometry_type": "LineString",
			"coordinates": [[0, 0], [50, 0]], "properties": {` + properties + `}}]`
	}
	track := func(properties string) string {
		return line(`"schall03_operations": [{"zugart": "Gueterzug-E-Lok", "trains_per_hour_day": 1, "trains_per_hour_night": 1}], ` + properties)
	}

	for name, testCase := range map[string]struct {
		features   string
		wantSubstr []string
	}{
		"unknown kind": {
			point(`"schall03_yard_kind": "pfeife", ` + events),
			[]string{`"src"`, "pfeife"},
		},
		"point kind on a line": {
			line(`"schall03_yard_kind": "hemmschuhauflauf", ` + events),
			[]string{`"src"`, "Punktschallquelle"},
		},
		"line kind on a point": {
			point(`"schall03_yard_kind": "kurvenfahrgeraeusch", ` + events),
			[]string{`"src"`, "Linienschallquelle"},
		},
		"missing day events": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_events_per_hour_night": 1`),
			[]string{`"src"`, "schall03_yard_events_per_hour_day"},
		},
		"missing night events": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_events_per_hour_day": 1`),
			[]string{`"src"`, "schall03_yard_events_per_hour_night"},
		},
		"negative events": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_events_per_hour_day": -1, "schall03_yard_events_per_hour_night": 1`),
			[]string{`"src"`, "events_per_hour_day"},
		},
		"brake on a source that has none": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_brake": "zulaufbremse", ` + events),
			[]string{`"src"`, "brake applies to a gleisbremse only"},
		},
		"abdruecken without its speed": {
			line(`"schall03_yard_kind": "abdruecken", "schall03_yard_fz": 7, ` + events),
			[]string{`"src"`, "speed_kph"},
		},
		"a user K_L": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_kl": 3, ` + events),
			[]string{`"src"`, "schall03_yard_kl", "Tabelle 11"},
		},
		"a user source height": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_height_m": 2, ` + events),
			[]string{`"src"`, "schall03_yard_height_m", "Beiblatt 3"},
		},
		"an unknown yard key": {
			point(`"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_colour": "red", ` + events),
			[]string{`"src"`, "schall03_yard_colour"},
		},
		"a track key on a yard source": {
			line(`"schall03_yard_kind": "kurvenfahrgeraeusch", "schall03_strecke_max_kph": 80, ` + events),
			[]string{`"src"`, "schall03_strecke_max_kph"},
		},
		"a yard source key on a track": {
			track(`"schall03_strecke_max_kph": 80, "schall03_yard_brake": "zulaufbremse"`),
			[]string{`"src"`, "schall03_yard_brake", "schall03_yard_kind"},
		},
		"both a yard kind and operations": {
			track(`"schall03_strecke_max_kph": 80, "schall03_yard_kind": "kurvenfahrgeraeusch", ` + events),
			[]string{`"src"`, "schall03_yard_kind", "schall03_operations"},
		},
		"a speed on a yard movement": {
			line(`"schall03_yard_movements": true, "schall03_operations": [{"zugart": "Gueterzug-E-Lok", "speed_kph": 40, "trains_per_hour_day": 1, "trains_per_hour_night": 1}]`),
			[]string{`"src"`, "speed_kph", "70 km/h"},
		},
		"a Streckenhöchstgeschwindigkeit on a yard track": {
			track(`"schall03_yard_movements": true, "schall03_strecke_max_kph": 80`),
			[]string{`"src"`, "schall03_strecke_max_kph", "70 km/h"},
		},
		"a curve radius on a yard track": {
			track(`"schall03_yard_movements": true, "schall03_curve_radius_m": 250`),
			[]string{`"src"`, "Kurvenfahrgeräusch"},
		},
		"a yard movement flag that is not a bool": {
			track(`"schall03_yard_movements": "often"`),
			[]string{`"src"`, "schall03_yard_movements"},
		},
		"yard movements without operations": {
			line(`"schall03_yard_movements": true`),
			[]string{`"src"`, "schall03_operations"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := decodeNormativeModel(t, testCase.features)

			_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
			if err == nil {
				t.Fatal("expected a refusal")
			}

			for _, want := range testCase.wantSubstr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

// A height_m on a yard source is a source height the norm fixes, and is
// refused rather than ignored.
func TestExtractSchall03NormativeSceneRefusesAHeightOnARangierSource(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, `[{"id": "src", "kind": "source", "source_type": "point", "geometry_type": "Point",
		"coordinates": [0, 0], "height_m": 4,
		"properties": {"schall03_yard_kind": "hemmschuhauflauf", "schall03_yard_events_per_hour_day": 1, "schall03_yard_events_per_hour_night": 1}}]`)

	_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err == nil || !strings.Contains(err.Error(), "height_m") || !strings.Contains(err.Error(), `"src"`) {
		t.Fatalf("err = %v, want a refusal of height_m naming the source", err)
	}
}

// No silent skip: a source the normative chain cannot compute is refused by
// name, not dropped from the run.
func TestExtractSchall03NormativeSceneRefusesASourceItCannotCompute(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+normativeTrackFeature+`,{
		"id": "road-7", "kind": "source", "source_type": "line", "geometry_type": "LineString",
		"coordinates": [[0, 10], [100, 10]], "properties": {"rail_train_class": "mixed"}
	}]`)

	_, err := extractSchall03NormativeScene(model, schall03ProfileSourceTypes)
	if err == nil {
		t.Fatal("a source with neither schall03_operations nor schall03_yard_kind was skipped silently")
	}

	for _, want := range []string{`"road-7"`, "schall03_operations", "schall03_yard_kind"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// The preview data pack has no Beiblatt 3 source to compute a Rangier source
// from, so a preview run refuses one rather than computing it as a train.
func TestExtractSchall03PreviewRefusesRangierSources(t *testing.T) {
	t.Parallel()

	model := decodeNormativeModel(t, "["+rangierLineFeature+"]")

	_, err := extractSchall03Sources(model, schall03RunOptions{}, schall03ProfileSourceTypes)
	if err == nil || !strings.Contains(err.Error(), `"curve-1"`) || !strings.Contains(err.Error(), "schall03_engine=preview") {
		t.Fatalf("err = %v, want a refusal of the Rangier source in the preview chain", err)
	}
}
