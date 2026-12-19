package wasmkernel

import (
	"encoding/json"
	"fmt"

	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/schall03"
)

// ReviewSourcesRequest is the JSON `aconiq.reviewSources` takes:
// sourcereview.Request, which `POST /api/v1/sources/review` takes too.
type ReviewSourcesRequest = sourcereview.Request

// ReviewSourcesResponse is what it answers with: sourcereview.Response, the
// API's answer as well.
type ReviewSourcesResponse = sourcereview.Response

// ReviewSources settles which sources a browser-mode run computes through
// sourcereview.Answer — the code `POST /api/v1/sources/review` answers from,
// and the sourcereview.Review `aconiq run` calls on the model it loads: a
// rejected source is left out, a source the standard leaves out as another
// standard's (roadrail.RunLeaveOut) is named apart and held to no gate, and a
// normative run over a proposed one is refused in the run's words unless it
// opted in. The browser filters its sources by ExcludedIDs and LeftOutIDs and
// never decides this itself.
func ReviewSources(input []byte) ([]byte, error) {
	var req ReviewSourcesRequest

	err := json.Unmarshal(input, &req)
	if err != nil {
		return nil, fmt.Errorf("invalid input JSON: %w", err)
	}

	resp, err := sourcereview.Answer(req, resolveReviewStandard)
	if err != nil {
		// Unprefixed: the refusal is the run's, and the browser shows it in
		// the words `aconiq run` and the API use.
		return nil, fmt.Errorf("%w", err)
	}

	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("marshal response: %w", err)
	}

	return out, nil
}

// resolveReviewStandard resolves a standard reviewSources answers for: one the
// kernel runs, or schall03, whose run `aconiq run` computes and whose
// leave-out rule (roadrail.RunLeaveOut) is a property rule the kernel can
// apply without computing anything. Neither list advertises schall03 as
// runnable: Standards does not change.
func resolveReviewStandard(id string) (framework.ResolvedProfile, error) {
	if id != schall03.StandardID {
		return resolveStandard(id)
	}

	resolved, err := schall03.Descriptor().ResolveVersionProfile("", "")
	if err != nil {
		return framework.ResolvedProfile{}, fmt.Errorf("resolve %s: %w", id, err)
	}

	return resolved, nil
}

// The provenance key a run that opted in records, and its value: the
// metadata `aconiq run --allow-unconfirmed` writes, which the custom and
// facade answers carry.
const (
	allowUnconfirmedKey = "allow_unconfirmed"
	metadataTrue        = "true"
)
