package httpv1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards"
)

const (
	reviewConfirmedRoad = `{"type":"Feature","properties":{"id":"road","kind":"source","source_type":"line",` +
		`"highway":"residential","review_status":"confirmed"},"geometry":{"type":"LineString","coordinates":[[0,0],[100,0]]}}`
	reviewProposedRail = `{"type":"Feature","properties":{"id":"traced-rail","kind":"source","source_type":"line",` +
		`"railway":"rail","review_status":"proposed"},"geometry":{"type":"LineString","coordinates":[[0,40],[100,40]]}}`
	reviewProposedRoad = `{"type":"Feature","properties":{"id":"traced-road","kind":"source","source_type":"line",` +
		`"highway":"service","review_status":"proposed"},"geometry":{"type":"LineString","coordinates":[[0,-40],[100,-40]]}}`
	reviewTrack = `{"type":"Feature","properties":{"id":"track","kind":"source","source_type":"line",` +
		`"schall03_operations":[]},"geometry":{"type":"LineString","coordinates":[[0,80],[100,80]]}}`
	reviewTramStreet = `{"type":"Feature","properties":{"id":"tram-street","kind":"source","source_type":"line",` +
		`"highway":"tertiary","railway":"tram"},"geometry":{"type":"LineString","coordinates":[[0,120],[100,120]]}}`
)

func reviewBody(standardID, extra string, features ...string) string {
	return `{"crs":"EPSG:25832","standard_id":"` + standardID + `"` + extra +
		`,"model":{"type":"FeatureCollection","features":[` + strings.Join(features, ",") + `]}}`
}

func postReviewSources(t *testing.T, withRegistry bool, body string) *httptest.ResponseRecorder {
	t.Helper()

	var handler http.Handler

	if withRegistry {
		registry, err := standards.NewRegistry()
		if err != nil {
			t.Fatalf("new registry: %v", err)
		}

		handler = NewHandlerWithRegistry(mustStore(t, "Review Sources"), nil, registry)
	} else {
		handler = NewHandler(mustStore(t, "Review Sources"), nil)
	}

	req := newAPIRequest(http.MethodPost, "/api/v1/sources/review", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func decodeReview(t *testing.T, rec *httptest.ResponseRecorder) reviewSourcesResponse {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp reviewSourcesResponse

	decodeResponse(t, rec.Body.Bytes(), &resp)

	return resp
}

func requireReviewRefusal(t *testing.T, rec *httptest.ResponseRecorder, status int, code string, wants ...string) {
	t.Helper()

	if rec.Code != status {
		t.Fatalf("expected %d, got %d: %s", status, rec.Code, rec.Body.String())
	}

	var envelope struct {
		Error apiError `json:"error"`
	}

	decodeResponse(t, rec.Body.Bytes(), &envelope)

	if envelope.Error.Code != code {
		t.Errorf("code = %q, want %q", envelope.Error.Code, code)
	}

	for _, want := range wants {
		if !strings.Contains(envelope.Error.Message, want) {
			t.Errorf("message %q does not name %q", envelope.Error.Message, want)
		}
	}
}

// An rls19-road run leaves a proposed rail line out, so the API answers it as
// left out and counts no proposed source, as `aconiq run` and the kernel do;
// a proposed road beside it is counted when the caller opted in, and refused
// in the run's words when it did not.
func TestReviewSourcesEndpointAnswersAnRLS19Run(t *testing.T) {
	t.Parallel()

	resp := decodeReview(t, postReviewSources(t, true, reviewBody("rls19-road", "", reviewConfirmedRoad, reviewProposedRail)))
	if !slices.Equal(resp.LeftOutIDs, []string{"traced-rail"}) || resp.ProposedCount != 0 || len(resp.ExcludedIDs) != 0 ||
		resp.LeftOutProposedCount != 1 {
		t.Errorf("review = %+v, want the proposed rail line left out and counted apart, and nothing proposed", resp)
	}

	resp = decodeReview(t, postReviewSources(t, true,
		reviewBody("rls19-road", `,"allow_unconfirmed":true`, reviewConfirmedRoad, reviewProposedRail, reviewProposedRoad)))
	if resp.ProposedCount != 1 || resp.LeftOutProposedCount != 1 || resp.Metadata["source_proposed_count"] != "1" {
		t.Errorf("review = %+v, want the one proposed road counted, and the proposed rail line apart", resp)
	}

	requireReviewRefusal(t, postReviewSources(t, true, reviewBody("rls19-road", "", reviewProposedRail, reviewProposedRoad)),
		http.StatusBadRequest, errorCodeBadRequest, `"rls19-road" is normative`, "1 proposed source(s)")
}

// A normative Schall 03 run — one the kernel cannot run, so only the API can
// answer it in API mode — leaves a proposed road out; a preview one does not.
func TestReviewSourcesEndpointAnswersASchall03Run(t *testing.T) {
	t.Parallel()

	resp := decodeReview(t, postReviewSources(t, true, reviewBody("schall03", "", reviewTrack, reviewProposedRoad)))
	if !slices.Equal(resp.LeftOutIDs, []string{"traced-road"}) || resp.ProposedCount != 0 {
		t.Errorf("review = %+v, want the road left out and nothing proposed", resp)
	}

	requireReviewRefusal(t,
		postReviewSources(t, true, reviewBody("schall03", `,"params":{"schall03_engine":"preview"}`, reviewTrack, reviewProposedRoad)),
		http.StatusBadRequest, errorCodeBadRequest, `"schall03" is normative`, "1 proposed source(s)")

	// The parameters read as `aconiq run` reads them: trimmed, and an empty
	// one as the default.
	for _, engine := range []string{`""`, `" auto "`} {
		resp := decodeReview(t, postReviewSources(t, true,
			reviewBody("schall03", `,"params":{"schall03_engine":`+engine+`}`, reviewTrack, reviewProposedRoad)))
		if !slices.Equal(resp.LeftOutIDs, []string{"traced-road"}) || resp.ProposedCount != 0 {
			t.Errorf("engine %s: review = %+v, want the road left out and nothing proposed", engine, resp)
		}
	}

	requireReviewRefusal(t,
		postReviewSources(t, true, reviewBody("schall03", `,"params":{"schall03_engine":"fast"}`, reviewTrack, reviewProposedRoad)),
		http.StatusBadRequest, errorCodeBadRequest, `parameter "schall03_engine"`)
}

// A source marked as both road and rail is refused ahead of the gate, opted
// in or not, in the words the run refuses it with.
func TestReviewSourcesEndpointRefusesARoadMarkedAsRail(t *testing.T) {
	t.Parallel()

	requireReviewRefusal(t,
		postReviewSources(t, true, reviewBody("rls19-road", `,"allow_unconfirmed":true`, reviewConfirmedRoad, reviewTramStreet)),
		http.StatusBadRequest, errorCodeBadRequest,
		`run.sources: source feature "tram-street" carries road data ("highway") and rail data ("railway")`)
}

func TestReviewSourcesEndpointRefusesABadRequest(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"not json": {`{`, "valid JSON"},
		"no crs":   {`{"standard_id":"rls19-road","model":{"type":"FeatureCollection","features":[]}}`, "crs and model are required"},
		"no model": {`{"crs":"EPSG:25832","standard_id":"rls19-road"}`, "crs and model are required"},
		"unknown":  {reviewBody("nope", "", reviewConfirmedRoad), `unknown standard "nope"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			requireReviewRefusal(t, postReviewSources(t, true, tc.body), http.StatusBadRequest, errorCodeBadRequest, tc.want)
		})
	}

	requireReviewRefusal(t, postReviewSources(t, false, reviewBody("rls19-road", "", reviewConfirmedRoad)),
		http.StatusServiceUnavailable, "standards_unavailable")
}

// The API spells a review request and its answer as sourcereview and the
// kernel's `reviewSources` do.
func TestReviewSourcesDTOsMatchTheSourcereviewContract(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(sourcereview.Request{
		CRS: "EPSG:25832", Model: json.RawMessage(`{"type":"FeatureCollection","features":[]}`), StandardID: "schall03",
		Params: map[string]string{"schall03_engine": "auto"}, AllowUnconfirmed: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var input reviewSourcesRequest
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}

	back, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	if string(back) != string(raw) {
		t.Errorf("request shapes differ:\n api:          %s\n sourcereview: %s", back, raw)
	}

	resp := sourcereview.Response{
		ExcludedIDs: []string{"gone"}, LeftOutIDs: []string{"rail"}, ProposedCount: 2, LeftOutProposedCount: 1, RejectedCount: 1,
		Metadata: map[string]string{"source_proposed_count": "2"},
	}

	want, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(reviewSourcesResponseOf(resp))
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != string(want) {
		t.Errorf("response shapes differ:\n api:          %s\n sourcereview: %s", got, want)
	}
}

func TestOpenAPIDocumentsReviewSources(t *testing.T) {
	t.Parallel()

	spec := BuildOpenAPISpec("")

	paths, _ := spec["paths"].(map[string]any)

	item, ok := paths["/api/v1/sources/review"].(map[string]any)
	if !ok {
		t.Fatal("expected /api/v1/sources/review path item")
	}

	assertOperationResponses(t, item, "post", []string{"200", "400", "405", "413", "415", "503"})

	components, _ := spec["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)

	for name, members := range map[string][]string{
		"ReviewSourcesRequest":  {"allow_unconfirmed", "crs", "model", "params", "standard_id"},
		"ReviewSourcesResponse": {"excluded_ids", "left_out_ids", "left_out_proposed_count", "metadata", "proposed_count", "rejected_count"},
	} {
		schema, ok := schemas[name].(map[string]any)
		if !ok {
			t.Fatalf("expected schema %s", name)
		}

		properties, _ := schema["properties"].(map[string]any)

		documented := make([]string, 0, len(properties))
		for member := range properties {
			documented = append(documented, member)
		}

		slices.Sort(documented)

		if !slices.Equal(documented, members) {
			t.Errorf("%s documents %v, want %v", name, documented, members)
		}
	}
}
