package wasmkernel_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/standards/modules"
	"github.com/aconiq/backend/internal/standards/rls19/road"
	"github.com/aconiq/backend/internal/wasmkernel"
)

const sceneCRS = "EPSG:25832"

type discardLog struct{}

func (discardLog) Addf(string, ...any) {}

func (discardLog) AddAtf(time.Time, string, ...any) {}

func sceneOf(t *testing.T, model string, params map[string]string) (wasmkernel.RLS19RoadSceneResponse, error) {
	t.Helper()

	in, err := json.Marshal(wasmkernel.RLS19RoadSceneRequest{
		CRS: sceneCRS, Model: json.RawMessage(model), Version: "2019", Profile: "default", Params: params,
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.RLS19RoadScene(in)
	if err != nil {
		return wasmkernel.RLS19RoadSceneResponse{}, err
	}

	var resp wasmkernel.RLS19RoadSceneResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatal(err)
	}

	return resp, nil
}

// sceneModel is one road feature with the given extra properties and
// coordinates, beside the other features.
func sceneModel(properties, coordinates string, others ...string) string {
	road := `{"type":"Feature","id":"road","properties":{"kind":"source","source_type":"line"` + properties +
		`},"geometry":{"type":"LineString","coordinates":` + coordinates + `}}`

	return `{"type":"FeatureCollection","features":[` + strings.Join(append([]string{road}, others...), ",") + `]}`
}

const flatRoad = `[[0,0],[100,0]]`

// The scene crosses JSON twice, out of rls19RoadScene and into rls19Road.
// Nothing of what `aconiq run` extracts may be lost or rounded on the way.
func TestRLS19RoadSceneIsTheRunsOwn(t *testing.T) {
	t.Parallel()

	params, err := func() (map[string]string, error) {
		standard, err := road.Descriptor().ResolveVersionProfile("", "")
		if err != nil {
			t.Fatal(err)
		}

		return standard.RunParameterSchema.NormalizeAndValidate(nil)
	}()
	if err != nil {
		t.Fatal(err)
	}

	models := map[string]string{
		"properties the browser used to drop": sceneModel(
			`,"building_height_m":12,"street_width_m":20,"junction_type":"roundabout","junction_distance_m":40,`+
				`"lane_count":"2","inherited_traffic_share":0.3`,
			`[[0,0,61.25],[100.1,0,63.5]]`,
		),
	}

	for _, name := range []string{"road_building_barrier", "parking_building", "road_lanes"} {
		raw, err := os.ReadFile(filepath.Join("..", "standards", "modules", "testdata", "parity", name+".geojson"))
		if err != nil {
			t.Fatal(err)
		}

		models[name] = string(raw)
	}

	for name, raw := range models {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model, err := modelgeojson.Normalize([]byte(raw), sceneCRS, name)
			if err != nil {
				t.Fatal(err)
			}

			want, err := modules.ExtractRLS19RoadScene(model, params, []string{"line", "area"}, discardLog{})
			if err != nil {
				t.Fatal(err)
			}

			scene, err := sceneOf(t, raw, nil)
			if err != nil {
				t.Fatal(err)
			}

			in, err := json.Marshal(scene)
			if err != nil {
				t.Fatal(err)
			}

			var got wasmkernel.ComputeRequest

			err = json.Unmarshal(in, &got)
			if err != nil {
				t.Fatal(err)
			}

			if len(want.Sources)+len(want.Config.ParkingSources) == 0 {
				t.Fatal("the model has no source, so this compares nothing")
			}

			if !reflect.DeepEqual(got.Sources, want.Sources) {
				t.Errorf("sources = %+v\nwant %+v", got.Sources, want.Sources)
			}

			if !reflect.DeepEqual(got.Barriers, want.Barriers) {
				t.Errorf("barriers = %+v\nwant %+v", got.Barriers, want.Barriers)
			}

			// A solid building's empty Holes is omitted from the JSON.
			for i := range want.Config.Buildings {
				if len(want.Config.Buildings[i].Holes) == 0 {
					want.Config.Buildings[i].Holes = nil
				}
			}

			if !reflect.DeepEqual(got.Config, want.Config) {
				t.Errorf("config = %+v\nwant %+v", got.Config, want.Config)
			}
		})
	}
}

// What the browser's own reader answered differently until it was removed.
func TestRLS19RoadSceneReadsTheModelAsTheRunDoes(t *testing.T) {
	t.Parallel()

	scene, err := sceneOf(t, sceneModel(`,"elevation_m":55`, flatRoad), map[string]string{"speed_pkw_kph": " 70 ", "traffic_day_pkw": ""})
	if err != nil {
		t.Fatal(err)
	}

	source := scene.Sources[0]
	if !reflect.DeepEqual(source.CenterlineElevations, []float64{55, 55}) {
		t.Errorf("elevations = %v, want the road's elevation_m at each vertex", source.CenterlineElevations)
	}

	// Nothing puts the receivers on the ground that 55 m belongs to.
	if len(scene.Warnings) != 1 || scene.Warnings[0] != modules.RLS19HeightsWithoutTerrain {
		t.Errorf("warnings = %q, want the one about the missing terrain", scene.Warnings)
	}

	if source.Speeds.PkwKPH != 70 || source.TrafficDay.PkwPerHour != 900 {
		t.Errorf("speed %v and traffic %v, want the stated 70 and the default 900", source.Speeds.PkwKPH, source.TrafficDay.PkwPerHour)
	}

	block := func(properties string) string {
		return `{"type":"Feature","id":"block","properties":{"kind":"building","height_m":9` + properties +
			`},"geometry":{"type":"MultiPolygon","coordinates":[[[[0,20],[9,20],[9,29],[0,20]]],[[[20,20],[29,20],[29,29],[20,20]]]]}}`
	}

	scene, err = sceneOf(t, sceneModel(`,"lanes":4,"inherited_traffic_share":0.25,"traffic_day_lkw1":8`, flatRoad, block("")), nil)
	if err != nil {
		t.Fatal(err)
	}

	// Its share of the run's default, and its own count whole.
	if day := scene.Sources[0].TrafficDay; day.PkwPerHour != 225 || day.Lkw1PerHour != 8 {
		t.Errorf("traffic = %+v, want a quarter of 900 cars and the stated 8 lorries", day)
	}

	if len(scene.Warnings) != 0 {
		t.Errorf("warnings = %q for a scene without heights", scene.Warnings)
	}

	if scene.Sources[0].LaneCount != 0 {
		t.Errorf("lane_count = %d, read from lanes", scene.Sources[0].LaneCount)
	}

	// Two parts, two buildings, each with the Tabelle 8 facade loss.
	if b := scene.Config.Buildings; len(b) != 2 || b[0].ID != "block-01" || b[1].ID != "block-02" || b[0].ReflectionLossDB != 0.5 {
		t.Errorf("buildings = %+v, want block-01 and block-02 at 0.5 dB", b)
	}

	refusals := map[string]struct {
		model  string
		params map[string]string
		want   string
	}{
		"an unknown surface":  {model: sceneModel(`,"surface_type":"Kopfsteinpflaster"`, flatRoad), want: "surface"},
		"an unknown junction": {model: sceneModel(`,"junction_type":"crossing"`, flatRoad), want: "junction"},
		"a number with a unit": {
			model: sceneModel(`,"road_speed_kph":"50 km/h"`, flatRoad),
			want:  `property "road_speed_kph": must be a finite number`,
		},
		"a fractional lane count": {model: sceneModel(`,"lane_count":1.5`, flatRoad), want: "lane_count must be an integer >= 1"},
		"a share over the whole":  {model: sceneModel(`,"inherited_traffic_share":1.5`, flatRoad), want: "inherited_traffic_share must be in (0, 1]"},
		"a negative reflection loss": {
			model: sceneModel("", flatRoad, block(`,"reflection_loss_db":-1`)), want: "reflection_loss_db",
		},
		"a barrier without a height": {
			model: sceneModel("", flatRoad, `{"type":"Feature","id":"wall","properties":{"kind":"barrier"},"geometry":{"type":"LineString","coordinates":[[0,9],[9,9]]}}`),
			want:  `feature "wall" missing barrier height_m`,
		},
		"a model without a source": {
			model: `{"type":"FeatureCollection","features":[{"type":"Feature","id":"h","properties":{"kind":"building","height_m":9},"geometry":{"type":"Polygon","coordinates":[[[0,0],[9,0],[9,9],[0,0]]]}}]}`,
			want:  "model does not contain any rls19-road line source or parking area feature",
		},
		"an unknown segment mode": {
			model: sceneModel("", flatRoad), params: map[string]string{"segment_length_mode": "adaptive"}, want: "segment_length_mode",
		},
		"an unknown parameter": {
			model: sceneModel("", flatRoad), params: map[string]string{"no_such": "1"}, want: `unknown run parameter "no_such"`,
		},
	}

	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := sceneOf(t, tc.model, maps.Clone(tc.params))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one naming %q", err, tc.want)
			}
		})
	}
}

func sourceExtentOf(t *testing.T, model string) *geo.BBox {
	t.Helper()

	resp := sourceExtentAnswer(t, model)
	if resp.Unreadable != "" {
		t.Errorf("unreadable: %s", resp.Unreadable)
	}

	return resp.Extent
}

func sourceExtentAnswer(t *testing.T, model string) wasmkernel.RLS19SourceExtentResponse {
	t.Helper()

	in, err := json.Marshal(wasmkernel.RLS19SourceExtentRequest{CRS: sceneCRS, Model: json.RawMessage(model)})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.RLS19SourceExtent(in)
	if err != nil {
		t.Fatal(err)
	}

	var resp wasmkernel.RLS19SourceExtentResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatal(err)
	}

	return resp
}

// The run reads the extent off its scene and the run dialog asks for it alone:
// both have to be where the lanes put the road.
func TestRLS19SourceExtentIsTheScenes(t *testing.T) {
	t.Parallel()

	model := sceneModel(`,"lane_count":2`, `[[0.1,0],[100.3,0.7],[200,0]]`)

	scene, err := sceneOf(t, model, nil)
	if err != nil {
		t.Fatal(err)
	}

	preview := sourceExtentOf(t, model)
	if scene.SourceExtent == nil || preview == nil || *scene.SourceExtent != *preview {
		t.Fatalf("the scene's extent is %+v and the preview's %+v", scene.SourceExtent, preview)
	}

	line := scene.Sources[0].EffectiveCenterline()
	if preview.MinX != line[0].X || preview.MaxY != line[1].Y || preview.MaxY > -1 {
		t.Errorf("extent = %+v, want the one of the line its lanes place, %v", preview, line)
	}
}

func TestRLS19SourceExtentKeepsADraftsPreview(t *testing.T) {
	t.Parallel()

	draft := sceneModel(`,"lane_count":2,"surface_type":"Kopfsteinpflaster"`, flatRoad)

	_, err := sceneOf(t, draft, nil)
	if err == nil {
		t.Fatal("the run accepts the draft")
	}

	if got := sourceExtentOf(t, draft); got == nil || *got != (geo.BBox{MinY: -1.75, MaxX: 100, MaxY: -1.75}) {
		t.Errorf("extent = %+v, want the road 1.75 m to its right", got)
	}

	if got := sourceExtentOf(t, `{"type":"FeatureCollection","features":[]}`); got != nil {
		t.Errorf("extent = %+v of a model without a source", got)
	}

	// An answer and not an error, which would cost the page its Worker.
	if got := sourceExtentAnswer(t, sceneModel(`,"height_m":"tall"`, flatRoad)); got.Extent != nil || !strings.Contains(got.Unreadable, "height_m") {
		t.Errorf("answer = %+v, want one naming height_m", got)
	}

	for name, in := range map[string]string{
		"invalid input JSON": `{`,
		"crs is required":    `{"model":{"type":"FeatureCollection","features":[]}}`,
	} {
		_, err := wasmkernel.RLS19SourceExtent([]byte(in))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("err = %v, want one naming %q", err, name)
		}
	}
}
