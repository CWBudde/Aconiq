package run

import (
	"fmt"

	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/sourcereview"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// reviewRunSources leaves the model's rejected sources out and refuses a
// normative run over proposed ones without --allow-unconfirmed, through
// sourcereview.Review — the call the WASM kernel's reviewSources makes for a
// browser run. The run and its estimate both call it, before the receivers,
// so both refuse in the same words and before a run exists.
//
// The gate covers the sources the run computes: the sources the standard
// leaves out as another standard's (roadrail.RunLeaveOut, which the kernel's
// reviewSources asks too) stay in the model, for its extraction to drop and
// count, but a proposed one among them is neither refused nor counted.
func reviewRunSources(
	inputs runInputs, standard framework.ResolvedProfile, params map[string]string, allowUnconfirmed bool,
) (runInputs, sourcereview.Result, error) {
	review, err := sourcereview.Review(inputs.model, standard, allowUnconfirmed, roadrail.RunLeaveOut(standard.StandardID, params))
	if err != nil {
		return runInputs{}, sourcereview.Result{}, fmt.Errorf("sources: %w", err)
	}

	inputs.model = review.Model

	return inputs, review, nil
}

// withSources records what reviewing the sources found beside the receiver
// set's own counts, so provenance and the run summary carry it as they carry
// the facade counts. The metadata map is the set's own, so the returned set
// and the one passed in share it.
func withSources(set modules.ReceiverSet, review sourcereview.Result, allowUnconfirmed bool) modules.ReceiverSet {
	set.SourceProposed = review.Proposed
	set.SourceRejected = len(review.Excluded)

	recordCounts(set)

	if allowUnconfirmed && review.Proposed > 0 {
		set.Metadata[allowUnconfirmedKey] = "true"
	}

	return set
}
