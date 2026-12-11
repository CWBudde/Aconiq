package roadsplit_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadsplit"
	"github.com/aconiq/backend/internal/standards/rls19/road"
)

const testCRS = "EPSG:25832"

// roadFeature is a two-way road as the model stores it, with traffic, a
// speed, OSM's lanes tag, a lane_count and evidence the split must not carry.
func roadFeature(t *testing.T, coordinates string, extra string) json.RawMessage {
	t.Helper()

	return json.RawMessage(`{"type":"Feature","id":"road-1","properties":{"kind":"source","source_type":"line",` +
		`"name":"Limmerstraße","speed_pkw_kph":50,"lanes":3,"lane_count":2,"osm_lanes":4,"surface_type":"SMA",` +
		`"evidence":[{"kind":"orthophoto"}],"review_status":"confirmed",` +
		`"traffic_day_pkw":1000,"traffic_day_lkw1":30,"traffic_day_lkw2":17,"traffic_day_krad":11,` +
		`"traffic_night_pkw":"120","traffic_night_lkw1":3.3,"traffic_night_lkw2":1,"traffic_night_krad":0.7` +
		extra + `},"geometry":{"type":"LineString","coordinates":` + coordinates + `}}`)
}

func split(t *testing.T, feature json.RawMessage, opts roadsplit.Options) [2]modelgeojson.GeoJSONFeature {
	t.Helper()

	out, err := roadsplit.SplitGeoJSON(testCRS, feature, opts)
	if err != nil {
		t.Fatalf("SplitGeoJSON: %v", err)
	}

	return out
}

type xyz struct {
	x, y, z float64
	hasZ    bool
}

func vertices(t *testing.T, f modelgeojson.GeoJSONFeature) []xyz {
	t.Helper()

	if f.Geometry.Type != modelgeojson.GeometryTypeLineString {
		t.Fatalf("geometry type = %q, want LineString", f.Geometry.Type)
	}

	raw, ok := f.Geometry.Coordinates.([]any)
	if !ok {
		t.Fatalf("coordinates = %T, want []any", f.Geometry.Coordinates)
	}

	out := make([]xyz, len(raw))

	for i, rawPoint := range raw {
		p, ok := rawPoint.([]any)
		if !ok || len(p) < 2 {
			t.Fatalf("vertex %d = %v", i, rawPoint)
		}

		out[i] = xyz{x: p[0].(float64), y: p[1].(float64)}
		if len(p) == 3 {
			out[i].z, out[i].hasZ = p[2].(float64), true
		}
	}

	return out
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }

func pointSegmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	tt := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	tt = math.Max(0, math.Min(1, tt))

	return math.Hypot(px-(ax+tt*dx), py-(ay+tt*dy))
}

// side is the sign of the cross product of (b-a) and (p-a): negative to the
// right of a→b.
func side(px, py, ax, ay, bx, by float64) float64 {
	return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
}

func TestSplitOffsetsEachDirectionToTheCentreOfItsCarriageway(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		coordinates   string
		forward, back int
	}{
		{"straight 1+1", `[[0,0],[100,0]]`, 1, 1},
		{"straight 2+1", `[[0,0],[100,0]]`, 2, 1},
		{"straight 3+2", `[[0,0],[40,30],[80,60]]`, 3, 2},
		{"L-shaped 2+2", `[[0,0],[100,0],[100,100]]`, 2, 2},
		{"L-shaped 1+3", `[[0,0],[100,0],[100,100]]`, 1, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var raw [][2]float64
			if err := json.Unmarshal([]byte(tc.coordinates), &raw); err != nil {
				t.Fatal(err)
			}

			out := split(t, roadFeature(t, tc.coordinates, ""), roadsplit.Options{
				ForwardLanes: tc.forward, BackwardLanes: tc.back, ForwardShare: 0.5,
			})

			last := len(raw) - 1

			for dir, lanes := range []int{tc.forward, tc.back} {
				want := float64(lanes) * road.AutomaticSourceLineLaneWidthM / 2
				got := vertices(t, out[dir])

				if len(got) != len(raw) {
					t.Fatalf("direction %d: %d vertices, want %d", dir, len(got), len(raw))
				}

				// The digitised order of the output: forward runs along the
				// centreline, backward against it.
				orig := func(i int) [2]float64 {
					if dir == 1 {
						return raw[last-i]
					}

					return raw[i]
				}

				for i := range got {
					// Every vertex sits want from its own centreline vertex:
					// the shared offset moves a vertex along the (bisector)
					// normal by exactly the offset.
					o := orig(i)
					if d := math.Hypot(got[i].x-o[0], got[i].y-o[1]); !near(d, want) {
						t.Errorf("direction %d vertex %d: %.12f m from its centreline vertex, want %.12f", dir, i, d, want)
					}

					// And to the right of its own direction of travel.
					a, b := orig(max(i-1, 0)), orig(max(i-1, 0)+1)
					if s := side(got[i].x, got[i].y, a[0], a[1], b[0], b[1]); s >= 0 {
						t.Errorf("direction %d vertex %d is not right of travel (cross %g)", dir, i, s)
					}
				}

				// The end vertices stand perpendicular to their segment at
				// exactly want.
				first, end := orig(0), orig(last)
				if d := pointSegmentDistance(got[0].x, got[0].y, first[0], first[1], orig(1)[0], orig(1)[1]); !near(d, want) {
					t.Errorf("direction %d first vertex: perpendicular distance %.12f, want %.12f", dir, d, want)
				}

				if d := pointSegmentDistance(got[last].x, got[last].y, orig(last - 1)[0], orig(last - 1)[1], end[0], end[1]); !near(d, want) {
					t.Errorf("direction %d last vertex: perpendicular distance %.12f, want %.12f", dir, d, want)
				}
			}
		})
	}
}

func TestSplitMatchesTheRunOffset(t *testing.T) {
	t.Parallel()

	// A source with lane_count 2 is offset by the run by 1.75 m with the same
	// helper the split uses: a 1-lane forward group lands on the same line.
	centre := `[[0,0],[100,0],[100,100]]`
	out := split(t, roadFeature(t, centre, ""), roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.5})

	source := road.RoadSource{LaneCount: 2}

	var raw [][2]float64

	err := json.Unmarshal([]byte(centre), &raw)
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range raw {
		source.Centerline = append(source.Centerline, geo.Point2D{X: p[0], Y: p[1]})
	}

	want := source.EffectiveCenterline()
	got := vertices(t, out[0])

	for i := range want {
		if got[i].x != want[i].X || got[i].y != want[i].Y {
			t.Errorf("vertex %d = (%v, %v), run offsets it to (%v, %v)", i, got[i].x, got[i].y, want[i].X, want[i].Y)
		}
	}
}

func TestSplitReversesTheBackwardLineAndKeepsZ(t *testing.T) {
	t.Parallel()

	out := split(t, roadFeature(t, `[[0,0,51.5],[50,0,52],[100,0,53.25]]`, `,"centerline_elevations":[1,2,3]`),
		roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.5})

	fwd, back := vertices(t, out[0]), vertices(t, out[1])

	wantFwd := []xyz{{0, -1.75, 51.5, true}, {50, -1.75, 52, true}, {100, -1.75, 53.25, true}}
	wantBack := []xyz{{100, 1.75, 53.25, true}, {50, 1.75, 52, true}, {0, 1.75, 51.5, true}}

	for i := range wantFwd {
		if !near(fwd[i].x, wantFwd[i].x) || !near(fwd[i].y, wantFwd[i].y) || fwd[i].z != wantFwd[i].z || !fwd[i].hasZ {
			t.Errorf("forward vertex %d = %+v, want %+v", i, fwd[i], wantFwd[i])
		}

		if !near(back[i].x, wantBack[i].x) || !near(back[i].y, wantBack[i].y) || back[i].z != wantBack[i].z || !back[i].hasZ {
			t.Errorf("backward vertex %d = %+v, want %+v", i, back[i], wantBack[i])
		}
	}

	if got := out[0].Properties["centerline_elevations"]; !jsonEqual(t, got, []any{1.0, 2.0, 3.0}) {
		t.Errorf("forward centerline_elevations = %v, want unchanged", got)
	}

	if got := out[1].Properties["centerline_elevations"]; !jsonEqual(t, got, []any{3.0, 2.0, 1.0}) {
		t.Errorf("backward centerline_elevations = %v, want reversed", got)
	}

	// 2D stays 2D.
	flat := split(t, roadFeature(t, `[[0,0],[100,0]]`, ""), roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.5})
	if v := vertices(t, flat[1]); v[0].hasZ || v[1].hasZ {
		t.Errorf("2D line came back with z: %+v", v)
	}
}

func TestSplitTrafficSumsBackToTheOriginal(t *testing.T) {
	t.Parallel()

	original := map[string]float64{
		"traffic_day_pkw": 1000, "traffic_day_lkw1": 30, "traffic_day_lkw2": 17, "traffic_day_krad": 11,
		"traffic_night_pkw": 120, "traffic_night_lkw1": 3.3, "traffic_night_lkw2": 1, "traffic_night_krad": 0.7,
		"traffic_day_light_vph": 812.3, "traffic_evening_ptw_vph": 0.1,
	}

	for _, share := range []float64{0.5, 0.6, 0.1, 0.9, 1.0 / 3.0, 0.999} {
		out := split(t, roadFeature(t, `[[0,0],[100,0]]`, `,"traffic_day_light_vph":812.3,"traffic_evening_ptw_vph":0.1`),
			roadsplit.Options{ForwardLanes: 2, BackwardLanes: 1, ForwardShare: share})

		for key, v := range original {
			f, okF := out[0].Properties[key].(float64)
			b, okB := out[1].Properties[key].(float64)

			if !okF || !okB {
				t.Fatalf("share %g: %s = %v / %v, want numbers", share, key, out[0].Properties[key], out[1].Properties[key])
			}

			if f+b != v {
				t.Errorf("share %g: %s forward %v + backward %v = %v, want exactly %v", share, key, f, b, f+b, v)
			}

			if math.Abs(f-v*share) > 1e-12*v || math.Abs(b-v*(1-share)) > 1e-12*v {
				t.Errorf("share %g: %s split %v / %v, want %v / %v", share, key, f, b, v*share, v*(1-share))
			}
		}

		// A speed is not a count.
		if out[0].Properties["speed_pkw_kph"] != 50.0 || out[1].Properties["speed_pkw_kph"] != 50.0 {
			t.Errorf("speed scaled: %v / %v", out[0].Properties["speed_pkw_kph"], out[1].Properties["speed_pkw_kph"])
		}
	}
}

// RLS-19's Längsneigung is signed along the direction of travel (Eq. 7: a
// climb and a descent correct differently), and the backward half runs the
// line the other way, so its gradient changes sign; the forward half keeps it.
func TestSplitTurnsTheGradientRoundForTheBackwardHalf(t *testing.T) {
	t.Parallel()

	opts := roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.5}

	out := split(t, roadFeature(t, `[[0,0],[100,0]]`, `,"gradient_percent":4.5,"road_gradient_percent":"-3"`), opts)

	for key, want := range map[string][2]float64{
		"gradient_percent":      {4.5, -4.5},
		"road_gradient_percent": {-3, 3},
	} {
		if out[0].Properties[key] != want[0] || out[1].Properties[key] != want[1] {
			t.Errorf("%s forward / backward = %v / %v, want %v / %v",
				key, out[0].Properties[key], out[1].Properties[key], want[0], want[1])
		}
	}

	flat := split(t, roadFeature(t, `[[0,0],[100,0]]`, `,"gradient_percent":0`), opts)
	if g, ok := flat[1].Properties["gradient_percent"].(float64); !ok || g != 0 || math.Signbit(g) {
		t.Errorf("flat road backward gradient = %v, want +0", flat[1].Properties["gradient_percent"])
	}

	if _, err := roadsplit.SplitGeoJSON(testCRS, roadFeature(t, `[[0,0],[100,0]]`, `,"gradient_percent":"steep"`), opts); err == nil {
		t.Error("a non-numeric gradient was split instead of refused")
	}
}

func TestSplitPropertiesAreCopiedAndOverridden(t *testing.T) {
	t.Parallel()

	out := split(t, roadFeature(t, `[[0,0],[100,0]]`, ""), roadsplit.Options{ForwardLanes: 3, BackwardLanes: 1, ForwardShare: 0.5})

	cases := []struct {
		id    string
		lanes float64
	}{{"road-1-forward", 3}, {"road-1-backward", 1}}

	for i, tc := range cases {
		f := out[i]
		p := f.Properties

		if f.ID != tc.id || p["id"] != tc.id {
			t.Errorf("feature %d id = %v / %v, want %s", i, f.ID, p["id"], tc.id)
		}

		checks := map[string]any{
			"kind": "source", "source_type": "line", "name": "Limmerstraße", "surface_type": "SMA",
			"osm_lanes": 4.0, "speed_pkw_kph": 50.0,
			"lane_count": tc.lanes, "split_from": "road-1", "review_status": "proposed",
		}
		for key, want := range checks {
			if p[key] != want {
				t.Errorf("feature %d %s = %#v, want %#v", i, key, p[key], want)
			}
		}

		for _, gone := range []string{"lanes", "evidence"} {
			if _, ok := p[gone]; ok {
				t.Errorf("feature %d still carries %s = %v", i, gone, p[gone])
			}
		}
	}
}

// A count the road leaves to the run's defaults cannot be divided here, so
// each half says which share of the default it takes.
func TestSplitNamesTheShareOfInheritedTraffic(t *testing.T) {
	t.Parallel()

	opts := roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.75}

	out := split(t, roadFeature(t, `[[0,0],[100,0]]`, ""), opts)
	if f, b := out[0].Properties["inherited_traffic_share"], out[1].Properties["inherited_traffic_share"]; f != 0.75 || b != 0.25 {
		t.Errorf("inherited_traffic_share = %v / %v, want 0.75 / 0.25", f, b)
	}

	again := split(t, roadFeature(t, `[[0,0],[100,0]]`, `,"inherited_traffic_share":0.5`), opts)
	if f, b := again[0].Properties["inherited_traffic_share"], again[1].Properties["inherited_traffic_share"]; f != 0.375 || b != 0.125 {
		t.Errorf("a half split again = %v / %v, want 0.375 / 0.125", f, b)
	}
}

func TestSplitDefaultsTheShareToHalf(t *testing.T) {
	t.Parallel()

	req := roadsplit.Request{CRS: testCRS, Feature: roadFeature(t, `[[0,0],[100,0]]`, ""), ForwardLanes: 1, BackwardLanes: 1}

	resp, err := roadsplit.Answer(req)
	if err != nil {
		t.Fatal(err)
	}

	if resp.Features[0].Properties["traffic_day_pkw"] != 500.0 || resp.Features[1].Properties["traffic_day_pkw"] != 500.0 {
		t.Errorf("default share split 1000 into %v / %v", resp.Features[0].Properties["traffic_day_pkw"], resp.Features[1].Properties["traffic_day_pkw"])
	}
}

func TestSplitRefuses(t *testing.T) {
	t.Parallel()

	ok := roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0.5}
	line := `[[0,0],[100,0]]`

	cases := []struct {
		name    string
		crs     string
		feature string
		opts    roadsplit.Options
		want    string
	}{
		{"not a source", testCRS, strings.Replace(string(roadFeature(t, line, "")), `"kind":"source"`, `"kind":"barrier"`, 1), ok, "not a road source"},
		{"point source", testCRS, `{"type":"Feature","id":"p","properties":{"kind":"source","source_type":"point"},"geometry":{"type":"Point","coordinates":[0,0]}}`, ok, "not a line source"},
		{"multilinestring", testCRS, `{"type":"Feature","id":"m","properties":{"kind":"source","source_type":"line"},"geometry":{"type":"MultiLineString","coordinates":[[[0,0],[1,0]],[[2,0],[3,0]]]}}`, ok, "MultiLineString"},
		{"directional sources", testCRS, string(roadFeature(t, line, `,"rls19_directional_sources":[{"centerline":[[0,0],[1,0]]}]`)), ok, "rls19_directional_sources"},
		{"forward lanes 0", testCRS, string(roadFeature(t, line, "")), roadsplit.Options{ForwardLanes: 0, BackwardLanes: 1, ForwardShare: 0.5}, "forward_lanes"},
		{"backward lanes -1", testCRS, string(roadFeature(t, line, "")), roadsplit.Options{ForwardLanes: 1, BackwardLanes: -1, ForwardShare: 0.5}, "backward_lanes"},
		{"share 0", testCRS, string(roadFeature(t, line, "")), roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 0}, "forward_share"},
		{"share 1", testCRS, string(roadFeature(t, line, "")), roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: 1}, "forward_share"},
		{"share NaN", testCRS, string(roadFeature(t, line, "")), roadsplit.Options{ForwardLanes: 1, BackwardLanes: 1, ForwardShare: math.NaN()}, "forward_share"},
		{"one vertex", testCRS, string(roadFeature(t, `[[0,0]]`, "")), ok, "two distinct vertices"},
		{"repeated vertex", testCRS, string(roadFeature(t, `[[5,5],[5,5],[5,5]]`, "")), ok, "two distinct vertices"},
		{"no id", testCRS, strings.Replace(string(roadFeature(t, line, "")), `"id":"road-1",`, ``, 1), ok, "id"},
		{"geographic crs", "EPSG:4326", string(roadFeature(t, line, "")), ok, "geographic"},
		{"no crs", "", string(roadFeature(t, line, "")), ok, "crs is required"},
		{"text traffic", testCRS, string(roadFeature(t, line, `,"traffic_day_heavy_vph":"lots"`)), ok, "traffic_day_heavy_vph"},
		{"NaN traffic", testCRS, string(roadFeature(t, line, `,"traffic_day_heavy_vph":"NaN"`)), ok, "traffic_day_heavy_vph"},
		{"infinite traffic", testCRS, string(roadFeature(t, line, `,"traffic_day_heavy_vph":"-Inf"`)), ok, "traffic_day_heavy_vph"},
		{"NaN gradient", testCRS, string(roadFeature(t, line, `,"gradient_percent":"NaN"`)), ok, "gradient_percent"},
		{"NaN inherited share", testCRS, string(roadFeature(t, line, `,"inherited_traffic_share":"NaN"`)), ok, "inherited_traffic_share"},
		{"inherited share above 1", testCRS, string(roadFeature(t, line, `,"inherited_traffic_share":1.5`)), ok, "inherited_traffic_share"},
		{"osm railway", testCRS, string(roadFeature(t, line, `,"railway":"tram"`)), ok, "railway"},
		{"schall 03 track", testCRS, string(roadFeature(t, line, `,"schall03_operations":[]`)), ok, "schall03_operations"},
		{"rail attributes", testCRS, string(roadFeature(t, line, `,"rail_train_class":"mixed"`)), ok, "rail_train_class"},
		{"train counts", testCRS, string(roadFeature(t, line, `,"traffic_day_trains_per_hour":4`)), ok, "traffic_day_trains_per_hour"},
		{"elevations mismatch", testCRS, string(roadFeature(t, line, `,"centerline_elevations":[1,2,3]`)), ok, "centerline_elevations"},
		{"not a feature", testCRS, `[1,2]`, ok, "feature"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := roadsplit.SplitGeoJSON(tc.crs, json.RawMessage(tc.feature), tc.opts)
			if err == nil {
				t.Fatalf("split succeeded, want a refusal naming %q", tc.want)
			}

			if !domainerrors.IsUserError(err) {
				t.Errorf("error %v is not a user error", err)
			}

			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

func TestSplitIsDeterministic(t *testing.T) {
	t.Parallel()

	req := roadsplit.Request{
		CRS: testCRS, Feature: roadFeature(t, `[[0,0,1],[40,30,2],[80,60,3],[80,90,4]]`, ""),
		ForwardLanes: 2, BackwardLanes: 3, ForwardShare: ptr(0.37),
	}

	var first []byte

	for i := range 20 {
		resp, err := roadsplit.Answer(req)
		if err != nil {
			t.Fatal(err)
		}

		out, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}

		if i == 0 {
			first = out

			continue
		}

		if string(out) != string(first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, out, first)
		}
	}
}

func ptr(v float64) *float64 { return &v }

func jsonEqual(t *testing.T, a, b any) bool {
	t.Helper()

	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}

	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}

	return string(ja) == string(jb)
}
