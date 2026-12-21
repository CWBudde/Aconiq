package wasmkernel_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/wasmkernel"
)

const reviewedSourcesModel = `{"type":"FeatureCollection","features":[
  {"type":"Feature","properties":{"id":"traced","kind":"source","source_type":"area","review_status":"proposed"},
   "geometry":{"type":"Polygon","coordinates":[[[0,0],[20,0],[20,10],[0,0]]]}},
  {"type":"Feature","properties":{"id":"gone","kind":"source","source_type":"line","review_status":"rejected"},
   "geometry":{"type":"LineString","coordinates":[[0,-20],[100,-20]]}},
  {"type":"Feature","properties":{"id":"planned","kind":"source","source_type":"line"},
   "geometry":{"type":"LineString","coordinates":[[0,-40],[100,-40]]}}]}`

func reviewSources(t *testing.T, allow bool) (wasmkernel.ReviewSourcesResponse, error) {
	t.Helper()

	request, err := json.Marshal(wasmkernel.ReviewSourcesRequest{
		CRS: "EPSG:25832", Model: json.RawMessage(reviewedSourcesModel), StandardID: "rls19-road", AllowUnconfirmed: allow,
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.ReviewSources(request)
	if err != nil {
		return wasmkernel.ReviewSourcesResponse{}, err
	}

	var resp wasmkernel.ReviewSourcesResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}

	return resp, nil
}

// The browser asks the kernel which sources a run computes, so it refuses a
// normative run over a proposed source in `aconiq run`'s words, and leaves
// out the rejected ones the CLI leaves out.
func TestReviewSourcesAnswersAsTheRunDoes(t *testing.T) {
	t.Parallel()

	_, err := reviewSources(t, false)
	if err == nil || !strings.Contains(err.Error(), "1 proposed source(s)") || !strings.Contains(err.Error(), "--allow-unconfirmed") {
		t.Fatalf("err = %v, want the run's refusal of one proposed source", err)
	}

	resp, err := reviewSources(t, true)
	if err != nil {
		t.Fatal(err)
	}

	wantMetadata := map[string]string{"source_proposed_count": "1", "source_rejected_count": "1", "allow_unconfirmed": "true"}
	if !slices.Equal(resp.ExcludedIDs, []string{"gone"}) || resp.ProposedCount != 1 || resp.RejectedCount != 1 ||
		!maps.Equal(resp.Metadata, wantMetadata) {
		t.Errorf("reviewSources = %+v, want gone excluded, one proposed and the CLI's metadata", resp)
	}
}

// An evidence entry `aconiq run` refuses to load — here a content hash that is
// not one — is refused by the browser's run too, in the same words, rather
// than computed over because its shape passed the frontend's validator.
func TestReviewSourcesRefusesMalformedEvidence(t *testing.T) {
	t.Parallel()

	model := `{"type":"FeatureCollection","features":[
  {"type":"Feature","properties":{"id":"traced","kind":"source","source_type":"line","review_status":"confirmed",
   "evidence":[{"kind":"orthophoto","content_sha256":"ABC"}]},
   "geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}}]}`

	request, err := json.Marshal(wasmkernel.ReviewSourcesRequest{
		CRS: "EPSG:25832", Model: json.RawMessage(model), StandardID: "rls19-road",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = wasmkernel.ReviewSources(request)
	if err == nil || !strings.Contains(err.Error(), "source.review.invalid") || !strings.Contains(err.Error(), "content_sha256") {
		t.Fatalf("err = %v, want the run's source.review.invalid refusal of the content hash", err)
	}
}

func TestReviewSourcesNeedsItsRequest(t *testing.T) {
	t.Parallel()

	for name, input := range map[string]string{
		"not json": `{`,
		"no crs":   `{"model":` + reviewedSourcesModel + `,"standard_id":"rls19-road"}`,
		"unknown":  `{"crs":"EPSG:25832","model":` + reviewedSourcesModel + `,"standard_id":"nope"}`,
	} {
		if _, err := wasmkernel.ReviewSources([]byte(input)); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}
}

func reviewModel(t *testing.T, model string) (wasmkernel.ReviewSourcesResponse, error) {
	t.Helper()

	request, err := json.Marshal(wasmkernel.ReviewSourcesRequest{
		CRS: "EPSG:25832", Model: json.RawMessage(model), StandardID: "rls19-road",
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.ReviewSources(request)
	if err != nil {
		return wasmkernel.ReviewSourcesResponse{}, err
	}

	var resp wasmkernel.ReviewSourcesResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}

	return resp, nil
}

// An RLS-19 run leaves a rail source out — an OSM railway line, a Schall 03
// point — and keeps a plain line as a road, as `aconiq run` does. The rail
// ids are answered apart from the rejected ones, whose list and count keep
// their meaning, and a rejected rail line is only rejected.
func TestReviewSourcesLeavesRailSourcesOutOfAnRLS19Run(t *testing.T) {
	t.Parallel()

	resp, err := reviewModel(t, `{"type":"FeatureCollection","features":[
  {"type":"Feature","properties":{"id":"road","kind":"source","source_type":"line","highway":"residential"},
   "geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}},
  {"type":"Feature","properties":{"id":"plain","kind":"source","source_type":"line"},
   "geometry":{"type":"LineString","coordinates":[[0,-20],[100,-20]]}},
  {"type":"Feature","properties":{"id":"rail","kind":"source","source_type":"line","railway":"rail"},
   "geometry":{"type":"LineString","coordinates":[[0,40],[100,40]]}},
  {"type":"Feature","properties":{"id":"retarder","kind":"source","source_type":"point","schall03_yard_kind":"gleisbremse"},
   "geometry":{"type":"Point","coordinates":[50,60]}},
  {"type":"Feature","properties":{"id":"old-rail","kind":"source","source_type":"line","railway":"rail","review_status":"rejected"},
   "geometry":{"type":"LineString","coordinates":[[0,80],[100,80]]}}]}`)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(resp.LeftOutIDs, []string{"rail", "retarder"}) {
		t.Errorf("left_out_ids = %v, want rail and retarder", resp.LeftOutIDs)
	}

	if !slices.Equal(resp.ExcludedIDs, []string{"old-rail"}) || resp.RejectedCount != 1 {
		t.Errorf("excluded_ids = %v, rejected_count = %d; want the rejected rail line alone", resp.ExcludedIDs, resp.RejectedCount)
	}
}

// A model without rail sources answers an empty list, not a missing one.
func TestReviewSourcesAnswersAnEmptyLeftOutList(t *testing.T) {
	t.Parallel()

	request, err := json.Marshal(wasmkernel.ReviewSourcesRequest{
		CRS: "EPSG:25832", Model: json.RawMessage(reviewedSourcesModel), StandardID: "rls19-road", AllowUnconfirmed: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.ReviewSources(request)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(out), `"left_out_ids":[]`) || !strings.Contains(string(out), `"left_out_proposed_count":0`) {
		t.Errorf("answer %s carries no empty left_out_ids, or no zero left_out_proposed_count", out)
	}
}

// A source marked as both road and rail is refused in the words the CLI run
// refuses it with.
func TestReviewSourcesRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	_, err := reviewModel(t, `{"type":"FeatureCollection","features":[
  {"type":"Feature","properties":{"id":"tram-street","kind":"source","source_type":"line","highway":"tertiary","railway":"tram"},
   "geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}}]}`)
	if err == nil {
		t.Fatal("a source with road and rail markers was not refused")
	}

	for _, want := range []string{"sources: run.sources: source feature \"tram-street\" carries road data (\"highway\") and rail data (\"railway\")"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// A rail line traced from imagery and nobody confirmed is left out of an
// rls19-road run, so it is neither gated nor counted as proposed, as
// `aconiq run` answers it; a proposed road beside it is still refused, and
// counted alone.
func TestReviewSourcesDoesNotGateAProposedSourceTheRunLeavesOut(t *testing.T) {
	t.Parallel()

	const features = `
  {"type":"Feature","properties":{"id":"road","kind":"source","source_type":"line","highway":"residential","review_status":"confirmed"},
   "geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}},
  {"type":"Feature","properties":{"id":"traced-rail","kind":"source","source_type":"line","railway":"rail","review_status":"proposed"},
   "geometry":{"type":"LineString","coordinates":[[0,40],[100,40]]}}`

	resp, err := reviewModel(t, `{"type":"FeatureCollection","features":[`+features+`]}`)
	if err != nil {
		t.Fatalf("a proposed rail line the run leaves out was gated: %v", err)
	}

	if !slices.Equal(resp.LeftOutIDs, []string{"traced-rail"}) || resp.ProposedCount != 0 || len(resp.Metadata) != 0 {
		t.Errorf("reviewSources = %+v, want the rail line left out, and nothing proposed or recorded", resp)
	}

	// The model still holds it, and the answer says so: the run dialog names
	// the proposed sources a run leaves out.
	if resp.LeftOutProposedCount != 1 {
		t.Errorf("left_out_proposed_count = %d, want 1: the traced rail line", resp.LeftOutProposedCount)
	}

	_, err = reviewModel(t, `{"type":"FeatureCollection","features":[`+features+`,
  {"type":"Feature","properties":{"id":"traced-road","kind":"source","source_type":"line","highway":"service","review_status":"proposed"},
   "geometry":{"type":"LineString","coordinates":[[0,-40],[100,-40]]}}]}`)
	if err == nil || !strings.Contains(err.Error(), "1 proposed source(s)") {
		t.Errorf("err = %v, want the run's refusal of the one proposed road", err)
	}
}

func reviewSchall03(t *testing.T, params map[string]string) (wasmkernel.ReviewSourcesResponse, error) {
	t.Helper()

	request, err := json.Marshal(wasmkernel.ReviewSourcesRequest{
		CRS: "EPSG:25832", StandardID: "schall03", Params: params,
		Model: json.RawMessage(`{"type":"FeatureCollection","features":[
  {"type":"Feature","properties":{"id":"track","kind":"source","source_type":"line","schall03_operations":[]},
   "geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}},
  {"type":"Feature","properties":{"id":"traced-road","kind":"source","source_type":"line","highway":"residential","review_status":"proposed"},
   "geometry":{"type":"LineString","coordinates":[[0,40],[100,40]]}}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := wasmkernel.ReviewSources(request)
	if err != nil {
		return wasmkernel.ReviewSourcesResponse{}, err
	}

	var resp wasmkernel.ReviewSourcesResponse

	err = json.Unmarshal(out, &resp)
	if err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}

	return resp, nil
}

// The mirror under a normative Schall 03 run, as `aconiq run` answers it: a
// road traced from imagery is left out, so it is neither gated nor counted —
// whether the engine is named or resolves from auto. A preview run leaves
// nothing out, so it is still refused over the road, in the run's words.
func TestReviewSourcesLeavesRoadsOutOfANormativeSchall03Run(t *testing.T) {
	t.Parallel()

	// An empty or padded engine reads as `aconiq run` reads it, through the
	// standard's parameter schema: trimmed, and empty as the default, auto.
	for name, params := range map[string]map[string]string{
		"auto":      nil,
		"normative": {"schall03_engine": "normative"},
		"empty":     {"schall03_engine": ""},
		"padded":    {"schall03_engine": " auto "},
	} {
		resp, err := reviewSchall03(t, params)
		if err != nil {
			t.Fatalf("%s: a proposed road the run leaves out was gated: %v", name, err)
		}

		if !slices.Equal(resp.LeftOutIDs, []string{"traced-road"}) || resp.ProposedCount != 0 ||
			resp.LeftOutProposedCount != 1 || len(resp.Metadata) != 0 {
			t.Errorf("%s: reviewSources = %+v, want the proposed road left out, and nothing proposed or recorded", name, resp)
		}
	}

	_, err := reviewSchall03(t, map[string]string{"schall03_engine": "preview"})
	if err == nil || !strings.Contains(err.Error(), `"schall03" is normative`) || !strings.Contains(err.Error(), "1 proposed source(s)") {
		t.Errorf("preview: err = %v, want the run's refusal of the one proposed road", err)
	}
}
