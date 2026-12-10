package httpv1

import (
	"encoding/json"
	"net/http"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/roadsplit"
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
