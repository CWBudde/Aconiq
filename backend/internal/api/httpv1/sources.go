package httpv1

import (
	"encoding/json"
	"net/http"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/roadsplit"
	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards/framework"
)

// maxSplitRoadBodyBytes bounds a split request: one road feature and four
// scalars. A megabyte holds a road of tens of thousands of vertices.
const maxSplitRoadBodyBytes = 1 << 20

// splitRoadRequest is the body of POST /api/v1/sources/split-road, and
// splitRoadResponse is what it answers with; declared here for the reason
// facadeElevationRequest is, and held to roadsplit's JSON — which the
// WebAssembly kernel's `splitRoad` speaks — by
// TestSplitRoadDTOsMatchTheRoadsplitContract.
type splitRoadRequest struct {
	CRS           string          `json:"crs"`
	Feature       json.RawMessage `json:"feature"`
	ForwardLanes  int             `json:"forward_lanes"`
	BackwardLanes int             `json:"backward_lanes"`
	ForwardShare  *float64        `json:"forward_share,omitempty"`
}

type splitRoadResponse struct {
	Features []placedFeatureResponse `json:"features"`
}

// handleSplitRoad splits one road source into a feature per direction group
// in API mode (P18 E1), through roadsplit.Answer — the code the WebAssembly
// kernel's `splitRoad` calls — so neither mode offsets a carriageway or
// divides traffic of its own. Like the window placement it is a pure function
// of its body: the client replaces the road with the two features it answers
// with, attaches their evidence, and a save writes them.
func (h Handler) handleSplitRoad(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	var req splitRoadRequest
	if !decodeJSONBody(w, r, maxSplitRoadBodyBytes, &req) {
		return
	}

	if strings.TrimSpace(req.CRS) == "" || isJSONAbsent(req.Feature) {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "crs and feature are required",
			Hint:    "Send the road source feature, the projected CRS its coordinates are in, and the lanes of each direction.",
		})

		return
	}

	resp, err := roadsplit.Answer(req.request())
	if err != nil {
		if domainerrors.IsUserError(err) {
			writeAPIError(w, http.StatusBadRequest, apiError{Code: errorCodeBadRequest, Message: err.Error()})

			return
		}

		writeAPIError(w, http.StatusInternalServerError, apiError{Code: errorCodeInternalError, Message: err.Error()})

		return
	}

	writeJSON(w, http.StatusOK, splitRoadResponseOf(resp))
}

func (in splitRoadRequest) request() roadsplit.Request {
	return roadsplit.Request{
		CRS: in.CRS, Feature: in.Feature,
		ForwardLanes: in.ForwardLanes, BackwardLanes: in.BackwardLanes, ForwardShare: in.ForwardShare,
	}
}

func splitRoadResponseOf(resp roadsplit.Response) splitRoadResponse {
	out := splitRoadResponse{Features: make([]placedFeatureResponse, len(resp.Features))}
	for i, f := range resp.Features {
		out.Features[i] = placeWindowResponseOf(f).Feature
	}

	return out
}

// maxReviewSourcesBodyBytes bounds a review request: the model's sources,
// which a client derives from the model POST /api/v1/model accepts, so the cap
// is that endpoint's.
const maxReviewSourcesBodyBytes = maxModelSaveBodyBytes

// reviewSourcesRequest is the body of POST /api/v1/sources/review, and
// reviewSourcesResponse is what it answers with; held to sourcereview's JSON
// — which the WebAssembly kernel's `reviewSources` speaks — by
// TestReviewSourcesDTOsMatchTheSourcereviewContract.
type reviewSourcesRequest struct {
	CRS              string            `json:"crs"`
	Model            json.RawMessage   `json:"model"`
	StandardID       string            `json:"standard_id"`
	Params           map[string]string `json:"params,omitempty"`
	AllowUnconfirmed bool              `json:"allow_unconfirmed,omitempty"`
}

type reviewSourcesResponse struct {
	ExcludedIDs          []string          `json:"excluded_ids"`
	LeftOutIDs           []string          `json:"left_out_ids"`
	ProposedCount        int               `json:"proposed_count"`
	LeftOutProposedCount int               `json:"left_out_proposed_count"`
	RejectedCount        int               `json:"rejected_count"`
	Metadata             map[string]string `json:"metadata"`
}

// handleReviewSources answers which of a run's sources it would compute, in
// API mode, through sourcereview.Answer — the code the WebAssembly kernel's
// `reviewSources` calls, and the review `aconiq run` makes on the model it
// loads — so the run dialog gates a run on the sources that run computes, and
// neither mode decides that of its own. It reads the standard from the
// server's registry and nothing from the project, and writes nothing. Every
// refusal is the request's: a missing or malformed field, an unknown
// standard, or the run's own refusal of the sources, in its words.
func (h Handler) handleReviewSources(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	var req reviewSourcesRequest
	if !decodeJSONBody(w, r, maxReviewSourcesBodyBytes, &req) {
		return
	}

	if strings.TrimSpace(req.CRS) == "" || isJSONAbsent(req.Model) {
		writeAPIError(w, http.StatusBadRequest, apiError{
			Code:    errorCodeBadRequest,
			Message: "crs and model are required",
			Hint:    "Send the model's sources as a FeatureCollection, the CRS their coordinates are in, and the standard the run computes.",
		})

		return
	}

	if h.registry == nil {
		writeAPIError(w, http.StatusServiceUnavailable, apiError{
			Code:    "standards_unavailable",
			Message: "standards registry not configured",
		})

		return
	}

	registry := *h.registry

	resp, err := sourcereview.Answer(req.request(), func(id string) (framework.ResolvedProfile, error) {
		return registry.Resolve(id, "", "")
	})
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiError{Code: errorCodeBadRequest, Message: err.Error()})

		return
	}

	writeJSON(w, http.StatusOK, reviewSourcesResponseOf(resp))
}

func (in reviewSourcesRequest) request() sourcereview.Request {
	return sourcereview.Request{
		CRS: in.CRS, Model: in.Model, StandardID: in.StandardID, Params: in.Params, AllowUnconfirmed: in.AllowUnconfirmed,
	}
}

func reviewSourcesResponseOf(resp sourcereview.Response) reviewSourcesResponse {
	return reviewSourcesResponse{
		ExcludedIDs: resp.ExcludedIDs, LeftOutIDs: resp.LeftOutIDs,
		ProposedCount: resp.ProposedCount, LeftOutProposedCount: resp.LeftOutProposedCount,
		RejectedCount: resp.RejectedCount, Metadata: resp.Metadata,
	}
}
