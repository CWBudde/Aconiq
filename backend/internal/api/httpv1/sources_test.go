package httpv1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/roadsplit"
)

const splitRoadBodyFeature = `{"type":"Feature","id":"road","properties":{"kind":"source","source_type":"line",` +
	`"traffic_day_pkw":1000,"speed_pkw_kph":50,"lanes":2,"evidence":[{"kind":"osm"}]},` +
	`"geometry":{"type":"LineString","coordinates":[[547000,5795000,60],[547100,5795000,61]]}}`

func postSplitRoad(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := newAPIRequest(http.MethodPost, "/api/v1/sources/split-road", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	NewHandler(mustStore(t, "Split Road"), nil).ServeHTTP(rec, req)

	return rec
}

func TestSplitRoadEndpoint(t *testing.T) {
	t.Parallel()

	body := `{"crs":"EPSG:25832","feature":` + splitRoadBodyFeature + `,"forward_lanes":2,"backward_lanes":1,"forward_share":0.6}`

	rec := postSplitRoad(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp splitRoadResponse

	decodeResponse(t, rec.Body.Bytes(), &resp)

	if len(resp.Features) != 2 {
		t.Fatalf("features = %d, want 2", len(resp.Features))
	}

	fwd, back := resp.Features[0], resp.Features[1]
	if fwd.ID != "road-forward" || back.ID != "road-backward" {
		t.Errorf("ids = %v / %v", fwd.ID, back.ID)
	}

	if fwd.Properties["lane_count"] != 2.0 || back.Properties["lane_count"] != 1.0 ||
		fwd.Properties["review_status"] != "proposed" || fwd.Properties["split_from"] != "road" {
		t.Errorf("properties = %v / %v", fwd.Properties, back.Properties)
	}

	if fwd.Properties["traffic_day_pkw"] != 600.0 || back.Properties["traffic_day_pkw"] != 400.0 {
		t.Errorf("traffic = %v / %v, want 600 / 400", fwd.Properties["traffic_day_pkw"], back.Properties["traffic_day_pkw"])
	}

	if coords, _ := back.Geometry.Coordinates.([]any); len(coords) != 2 ||
		!slices.Equal(anyFloats(coords[0]), []float64{547100, 5795001.75, 61}) {
		t.Errorf("backward geometry = %v, want reversed and 1.75 m north, z kept", back.Geometry.Coordinates)
	}

	// The API answers what roadsplit, and so the kernel, answers.
	var req roadsplit.Request
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}

	want, err := roadsplit.Answer(req)
	if err != nil {
		t.Fatal(err)
	}

	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	// Both through a generic decode, so member order does not count.
	var wantAny any
	if err := json.Unmarshal(wantJSON, &wantAny); err != nil {
		t.Fatal(err)
	}

	if wantJSON, err = json.Marshal(wantAny); err != nil {
		t.Fatal(err)
	}

	var compact any

	decodeResponse(t, rec.Body.Bytes(), &compact)

	got, err := json.Marshal(compact)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != string(wantJSON) {
		t.Errorf("API answered %s\nroadsplit %s", got, wantJSON)
	}
}

func anyFloats(v any) []float64 {
	list, _ := v.([]any)
	out := make([]float64, len(list))

	for i, x := range list {
		out[i], _ = x.(float64)
	}

	return out
}

func TestSplitRoadEndpointRefuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, body, want string
	}{
		{"no crs", `{"feature":` + splitRoadBodyFeature + `,"forward_lanes":1,"backward_lanes":1}`, "crs and feature are required"},
		{"no feature", `{"crs":"EPSG:25832","forward_lanes":1,"backward_lanes":1}`, "crs and feature are required"},
		{"share out of range", `{"crs":"EPSG:25832","feature":` + splitRoadBodyFeature + `,"forward_lanes":1,"backward_lanes":1,"forward_share":1.5}`, "forward_share"},
		{"fractional lanes", `{"crs":"EPSG:25832","feature":` + splitRoadBodyFeature + `,"forward_lanes":1.5,"backward_lanes":1}`, "valid JSON"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := postSplitRoad(t, tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}

			var envelope errorResponse

			decodeResponse(t, rec.Body.Bytes(), &envelope)

			if envelope.Error.Code != errorCodeBadRequest || !strings.Contains(envelope.Error.Message, tc.want) {
				t.Errorf("error = %+v, want bad_request naming %q", envelope.Error, tc.want)
			}
		})
	}
}

// The API spells a split request and its answer as roadsplit and the kernel
// do.
func TestSplitRoadDTOsMatchTheRoadsplitContract(t *testing.T) {
	t.Parallel()

	share := 0.25

	raw, err := json.Marshal(roadsplit.Request{
		CRS: "EPSG:25832", Feature: json.RawMessage(`{"type":"Feature"}`), ForwardLanes: 2, BackwardLanes: 3, ForwardShare: &share,
	})
	if err != nil {
		t.Fatal(err)
	}

	var input splitRoadRequest
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}

	back, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	if string(back) != string(raw) {
		t.Errorf("request shapes differ:\n api:       %s\n roadsplit: %s", back, raw)
	}

	if got := input.request(); got.ForwardLanes != 2 || got.BackwardLanes != 3 || *got.ForwardShare != share || got.CRS != "EPSG:25832" {
		t.Errorf("request() = %+v", got)
	}

	resp, err := roadsplit.Answer(roadsplit.Request{
		CRS: "EPSG:25832", Feature: json.RawMessage(splitRoadBodyFeature), ForwardLanes: 1, BackwardLanes: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	want, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(splitRoadResponseOf(resp))
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != string(want) {
		t.Errorf("response shapes differ:\n api:       %s\n roadsplit: %s", got, want)
	}
}

func TestOpenAPIDocumentsSplitRoad(t *testing.T) {
	t.Parallel()

	spec := BuildOpenAPISpec("")

	paths, _ := spec["paths"].(map[string]any)

	item, ok := paths["/api/v1/sources/split-road"].(map[string]any)
	if !ok {
		t.Fatal("expected /api/v1/sources/split-road path item")
	}

	assertOperationResponses(t, item, "post", []string{"200", "400", "405", "413", "415"})

	components, _ := spec["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)

	request, ok := schemas["SplitRoadRequest"].(map[string]any)
	if !ok {
		t.Fatal("expected schema SplitRoadRequest")
	}

	if _, ok := schemas["SplitRoadResponse"]; !ok {
		t.Error("expected schema SplitRoadResponse")
	}

	// Every member the request DTO decodes is documented, and nothing else.
	properties, _ := request["properties"].(map[string]any)

	documented := make([]string, 0, len(properties))
	for name := range properties {
		documented = append(documented, name)
	}

	slices.Sort(documented)

	if want := []string{"backward_lanes", "crs", "feature", "forward_lanes", "forward_share"}; !slices.Equal(documented, want) {
		t.Errorf("SplitRoadRequest documents %v, want %v", documented, want)
	}
}
