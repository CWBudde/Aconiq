package wasmkernel

import (
	"encoding/json"
	"fmt"

	"github.com/aconiq/backend/internal/roadsplit"
)

// SplitRoadRequest is the JSON `aconiq.splitRoad` takes: one road source
// feature, in CRS — the projected compute CRS, where a lane is metres wide —
// and the lanes of each direction group with the forward group's share of the
// traffic (P18 E1).
type SplitRoadRequest = roadsplit.Request

// SplitRoadResponse is the road's two direction groups, forward first, in
// the request's CRS.
type SplitRoadResponse = roadsplit.Response

// SplitRoad splits one road into a feature per direction group through
// roadsplit.Answer — the code `POST /api/v1/sources/split-road` answers from —
// so the browser offsets no carriageway and divides no traffic of its own.
func SplitRoad(input []byte) ([]byte, error) {
	var req SplitRoadRequest

	err := json.Unmarshal(input, &req)
	if err != nil {
		return nil, fmt.Errorf("invalid input JSON: %w", err)
	}

	resp, err := roadsplit.Answer(req)
	if err != nil {
		return nil, fmt.Errorf("split road: %w", err)
	}

	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("encode split road: %w", err)
	}

	return out, nil
}
