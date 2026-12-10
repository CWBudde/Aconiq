package wasmkernel_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/roadsplit"
	"github.com/aconiq/backend/internal/wasmkernel"
)

const splitRoadFeature = `{"type":"Feature","id":"road","properties":{"kind":"source","source_type":"line",` +
	`"traffic_day_pkw":900,"lanes":4},"geometry":{"type":"LineString","coordinates":[[547000,5795000],[547100,5795000]]}}`

// The kernel adds a JSON boundary and nothing else: it answers what
// roadsplit.Answer answers for the same request, and refuses in its words.
func TestSplitRoadAnswersWhatRoadsplitAnswers(t *testing.T) {
	t.Parallel()

	share := 2.0 / 3.0
	req := wasmkernel.SplitRoadRequest{
		CRS: "EPSG:25832", Feature: json.RawMessage(splitRoadFeature),
		ForwardLanes: 2, BackwardLanes: 1, ForwardShare: &share,
	}

	in, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.SplitRoad(in)
	if err != nil {
		t.Fatalf("splitRoad: %v", err)
	}

	resp, err := roadsplit.Answer(req)
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}

	want, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}

	if string(out) != string(want) {
		t.Errorf("kernel answered %s, roadsplit %s", out, want)
	}

	var decoded wasmkernel.SplitRoadResponse
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.Features[0].ID != "road-forward" || decoded.Features[1].ID != "road-backward" {
		t.Errorf("ids = %v / %v", decoded.Features[0].ID, decoded.Features[1].ID)
	}

	in = []byte(`{"crs":"EPSG:25832","feature":` + splitRoadFeature + `,"forward_lanes":0,"backward_lanes":1}`)
	if _, err := wasmkernel.SplitRoad(in); err == nil || !strings.Contains(err.Error(), "split road:") || !strings.Contains(err.Error(), "forward_lanes") {
		t.Errorf("no forward lanes: err = %v", err)
	}

	if _, err := wasmkernel.SplitRoad([]byte(`{`)); err == nil || !strings.Contains(err.Error(), "invalid input JSON") {
		t.Errorf("malformed: err = %v", err)
	}
}
