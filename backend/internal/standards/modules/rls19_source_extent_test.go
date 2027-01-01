package modules

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadrail"
	rls19road "github.com/aconiq/backend/internal/standards/rls19/road"
)

func extentModel(t *testing.T, features ...string) modelgeojson.Model {
	t.Helper()

	model, err := modelgeojson.Normalize(
		[]byte(`{"type":"FeatureCollection","features":[`+strings.Join(features, ",")+`]}`), "EPSG:25832", "test",
	)
	if err != nil {
		t.Fatal(err)
	}

	return model
}

// extentRoad is a road heading east from (0,0) to (100,0), which its lanes move
// south.
func extentRoad(properties string) string {
	return extentFeature(properties, "LineString", `[[0,0],[100,0]]`)
}

func extentFeature(properties, geometryType, coordinates string) string {
	return `{"type":"Feature","id":"s","properties":{"kind":"source"` + properties +
		`},"geometry":{"type":"` + geometryType + `","coordinates":` + coordinates + `}}`
}

func assertDraftExtent(t *testing.T, model modelgeojson.Model, want geo.BBox) {
	t.Helper()

	got, ok := RLS19DraftSourceExtent(model)
	if !ok || got != want {
		t.Errorf("extent = %+v (%t), want %+v", got, ok, want)
	}
}

func TestRLS19DraftSourceExtentPlacesTheLanes(t *testing.T) {
	t.Parallel()

	directional := `,"lane_count":2,"rls19_directional_sources":[` +
		`{"lane_count":5,"centerline":[["0"," 10 "],[100,10]],"coordinates":[[-900,-900],[900,900]]},` +
		`{"centerline":null,"coordinates":[[100,20],[0,20]]},` +
		`{"lane_count":null,"centerline":[[50,40],[60,40]]}]`

	for name, tc := range map[string]struct {
		feature string
		want    geo.BBox
	}{
		"no lane count":      {extentRoad(""), geo.BBox{MaxX: 100}},
		"one lane":           {extentRoad(`,"lane_count":1`), geo.BBox{MaxX: 100}},
		"two lanes":          {extentRoad(`,"lane_count":2`), geo.BBox{MinY: -1.75, MaxX: 100, MaxY: -1.75}},
		"four lanes as text": {extentRoad(`,"lane_count":"4"`), geo.BBox{MinY: -3.5, MaxX: 100, MaxY: -3.5}},
		// Each line its own lanes, the road's where it states none, and none
		// where it says so; the road's own line does not count.
		"directional lines": {extentRoad(directional), geo.BBox{MinY: 6.5, MaxX: 100, MaxY: 40}},
		// Two lines, each to its own right, and not one through all four points.
		"parts": {
			extentFeature(`,"lane_count":2`, "MultiLineString", `[[[0,0],[100,0]],[[100,50],[0,50]]]`),
			geo.BBox{MinY: -1.75, MaxX: 100, MaxY: 51.75},
		},
		"a Parkplatz, which has neither lanes nor directional lines": {
			extentFeature(directional, "Polygon", `[[[0,0],[9,0],[9,8],[0,0]]]`), geo.BBox{MaxX: 9, MaxY: 8},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertDraftExtent(t, extentModel(t, tc.feature), tc.want)
		})
	}
}

// The run dialog previews a grid while the model is still being filled in.
func TestRLS19DraftSourceExtentRefusesNothing(t *testing.T) {
	t.Parallel()

	twoLanes := geo.BBox{MinY: -1.75, MaxX: 100, MaxY: -1.75}
	asDrawn := geo.BBox{MaxX: 100}

	for name, tc := range map[string]struct {
		feature string
		want    geo.BBox
	}{
		"an unknown surface":      {extentRoad(`,"lane_count":2,"surface_type":"Kopfsteinpflaster"`), twoLanes},
		"a speed with a unit":     {extentRoad(`,"lane_count":2,"road_speed_kph":"50 km/h"`), twoLanes},
		"road and rail":           {extentRoad(`,"lane_count":2,"railway":"tram"`), twoLanes},
		"an unconfirmed road":     {extentRoad(`,"lane_count":2,"review_status":"proposed"`), twoLanes},
		"a fractional lane count": {extentRoad(`,"lane_count":1.5`), asDrawn},
		"no lanes at all":         {extentRoad(`,"lane_count":0`), asDrawn},
		"lanes that are a word":   {extentRoad(`,"lane_count":"two"`), asDrawn},
		"directional sources that are no list": {
			extentRoad(`,"lane_count":2,"rls19_directional_sources":"east"`), twoLanes,
		},
		"a directional source that is no object": {
			extentRoad(`,"rls19_directional_sources":[7,{},{"centerline":[[1,2],[3,4]]}]`),
			geo.BBox{MinX: 1, MinY: 2, MaxX: 3, MaxY: 4},
		},
		"a position that is none": {
			extentFeature(`,"lane_count":2`, "LineString", `[[0,0],["x",5],[null,9],[100,0]]`), twoLanes,
		},
		"a road of one point":          {extentFeature(`,"lane_count":2`, "LineString", `[[3,4]]`), geo.BBox{MinX: 3, MinY: 4, MaxX: 3, MaxY: 4}},
		"a source no RLS-19 run has":   {extentFeature("", "Point", `[3,4]`), geo.BBox{MinX: 3, MinY: 4, MaxX: 3, MaxY: 4}},
		"a Parkplatz without spaces":   {extentFeature("", "Polygon", `[[[0,0],[9,0],[9,8],[0,0]]]`), geo.BBox{MaxX: 9, MaxY: 8}},
		"a Parkplatz in several parts": {extentFeature("", "MultiPolygon", `[[[[0,0],[9,0],[9,8]]],[[[20,0],[29,0],[29,8]]]]`), geo.BBox{MaxX: 29, MaxY: 8}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			model := extentModel(t, tc.feature)

			_, err := ExtractRLS19RoadScene(model, parityRunParams, []string{"line", "area"}, discardLog{})
			if err == nil && name != "an unconfirmed road" {
				t.Error("the run accepts this model, so it shows nothing about a refused one")
			}

			assertDraftExtent(t, model, tc.want)
		})
	}

	for name, model := range map[string]modelgeojson.Model{
		"no feature":        extentModel(t),
		"no source":         extentModel(t, `{"type":"Feature","id":"b","properties":{"kind":"building","height_m":9},"geometry":{"type":"Polygon","coordinates":[[[0,0],[9,0],[9,9],[0,0]]]}}`),
		"an empty geometry": extentModel(t, extentFeature("", "LineString", `[]`)),
		"an empty list":     extentModel(t, extentRoad(`,"rls19_directional_sources":[]`)),
	} {
		if got, ok := RLS19DraftSourceExtent(model); ok {
			t.Errorf("%s: extent = %+v, want none", name, got)
		}
	}
}

// assertDraftIsTheRuns compares the preview's extent of a model with the grid
// the run lays over it. It reports whether the run accepts the model at all, and
// whether the lanes move a line of it.
func assertDraftIsTheRuns(t *testing.T, model modelgeojson.Model) (bool, bool) {
	t.Helper()

	scene, err := ExtractRLS19RoadScene(model, parityRunParams, []string{"line", "area"}, discardLog{})
	if err != nil {
		return false, false
	}

	// What the caller leaves out of the preview: reviewSources names them.
	computed := model
	computed.Features = slices.DeleteFunc(slices.Clone(model.Features), func(feature modelgeojson.Feature) bool {
		return feature.Kind == modelgeojson.FeatureKindSource && slices.Contains(scene.LeftOutSourceIDs, feature.ID)
	})

	draft, ok := RLS19DraftSourceExtent(computed)

	run, runOK := scene.SourceExtent()
	if !ok || !runOK || draft != run {
		t.Errorf("the preview covers %+v (%t), the run %+v (%t)", draft, ok, run, runOK)
	}

	options := scene.options
	options.GridResolutionM = 100

	_, layout, err := buildRLS19RoadReceivers(scene.Sources, scene.parkingExtent, nil, options)
	if err != nil {
		t.Fatal(err)
	}

	if layout.Geo.OriginX != draft.MinX-options.GridPaddingM || layout.Geo.OriginY != draft.MinY-options.GridPaddingM {
		t.Errorf("the run's grid starts at %v, %v, the preview's at %v, %v less the padding",
			layout.Geo.OriginX, layout.Geo.OriginY, draft.MinX, draft.MinY)
	}

	return true, slices.ContainsFunc(scene.Sources, func(source rls19road.RoadSource) bool { return source.SourceLineOffsetM() > 0 })
}

func TestRLS19DraftSourceExtentIsTheRunsForTheParityFixtures(t *testing.T) {
	t.Parallel()

	for _, fixture := range parityFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()

			model := loadParityModel(t, filepath.Join("testdata", "parity", fixture.name+".geojson"), fixture.projectCRS)

			computeModel, _, err := ResolveComputeModel(model, fixture.projectCRS)
			if err != nil {
				t.Fatal(err)
			}

			if accepted, _ := assertDraftIsTheRuns(t, computeModel); !accepted {
				t.Error("the run refuses the fixture")
			}
		})
	}
}

// Made-up models of every shape a source can take, half of them with something
// the run refuses. Whatever it accepts, the preview has to cover exactly.
func TestRLS19DraftSourceExtentIsTheRunsForEveryModelItAccepts(t *testing.T) {
	t.Parallel()

	// A fixed seed: the same models on every run.
	random := rand.New(rand.NewPCG(19, 2019))

	pick := func(values ...any) any { return values[random.IntN(len(values))] }
	position := func() any {
		x, y := random.Float64()*1000, random.Float64()*1000
		if random.IntN(8) == 0 {
			return []any{fmt.Sprintf(" %v ", x), y}
		}

		return []any{x, y}
	}
	line := func() any {
		points := make([]any, 2+random.IntN(4))
		for i := range points {
			points[i] = position()
			// A vertex twice: a segment without a direction.
			if i > 0 && random.IntN(6) == 0 {
				points[i] = points[i-1]
			}
		}

		return points
	}
	lanes := func(properties map[string]any) map[string]any {
		if random.IntN(3) > 0 {
			properties["lane_count"] = pick(1, 2, 3, 4, 5, 6, 8, "2", " 5 ", "", nil, 1, 2, 7, 0, 2.5, "two")
		}

		return properties
	}

	accepted, withLanes := 0, 0

	for range 2000 {
		features := make([]any, 1+random.IntN(3))

		for i := range features {
			properties := lanes(map[string]any{"kind": "source"})
			geometry := map[string]any{"type": "LineString", "coordinates": line()}

			switch random.IntN(6) {
			case 0:
				geometry = map[string]any{"type": "MultiLineString", "coordinates": []any{line(), line()}}
			case 1, 2:
				entry := lanes(map[string]any{"centerline": line()})
				other := lanes(map[string]any{"centerline": pick(nil, line()), "coordinates": pick(line(), line(), nil)})
				properties[propRLS19DirectionalSources] = pick([]any{entry, other}, []any{other}, []any{entry}, nil, []any{})
			case 3:
				x, y := random.Float64()*1000, random.Float64()*1000
				ring := func(d float64) any {
					return []any{[]any{x - d, y - d}, []any{x + d, y - d}, []any{x + d, y + d}, []any{x - d, y + d}, []any{x - d, y - d}}
				}
				geometry = map[string]any{"type": "Polygon", "coordinates": []any{ring(40), ring(10)}}
				properties = map[string]any{
					"kind": "source", propRLS19ParkingNumSpaces: pick(40, 40, 40, nil), propRLS19ParkingType: "pkw",
					propRLS19ParkingMovementsDay: 0.5, propRLS19ParkingMovementsNight: 0.1,
				}
			case 4:
				if random.IntN(3) == 0 {
					properties = map[string]any{"kind": "source", "railway": "rail"}
				}
			}

			features[i] = map[string]any{"type": "Feature", "id": fmt.Sprintf("s%d", i), "properties": properties, "geometry": geometry}
		}

		raw, err := json.Marshal(map[string]any{"type": "FeatureCollection", "features": features})
		if err != nil {
			t.Fatal(err)
		}

		model, err := modelgeojson.Normalize(raw, "EPSG:25832", "test")
		if err != nil {
			t.Fatal(err)
		}

		runs, moved := assertDraftIsTheRuns(t, model)
		if !runs {
			continue
		}

		if t.Failed() {
			t.Fatalf("for the model %s", raw)
		}

		accepted++

		if moved {
			withLanes++
		}
	}

	if accepted < 500 || withLanes < 300 {
		t.Errorf("the run accepted %d models, %d with a line its lanes move: too few to say anything", accepted, withLanes)
	}
}

// The scene leaves rail sources out by itself; the preview covers what it is
// handed, because the sources a run leaves out are reviewSources's to name.
func TestRLS19DraftSourceExtentCoversWhatItIsHanded(t *testing.T) {
	t.Parallel()

	rail := extentFeature(`,"id":"rail","railway":"rail"`, "LineString", `[[-500,0],[900,70]]`)
	model := extentModel(t, extentRoad(""), rail)

	leftOut, err := roadrail.RLS19LeftOut(model)
	if err != nil || !slices.Equal(leftOut, []string{"rail"}) {
		t.Fatalf("left out %v, %v, want the rail source", leftOut, err)
	}

	assertDraftExtent(t, model, geo.BBox{MinX: -500, MaxX: 900, MaxY: 70})
}
