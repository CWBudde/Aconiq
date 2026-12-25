package sourcereview

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/roadrail"
	"github.com/aconiq/backend/internal/standards/framework"
)

// Request is the JSON the WASM kernel's `reviewSources` and
// `POST /api/v1/sources/review` take: the run's sources as a v1 model in CRS,
// the standard the run computes, its run parameters and
// `--allow-unconfirmed`. The model may hold other kinds too; only sources are
// reviewed. Params matter only where they decide which sources the run leaves
// out (roadrail.LeaveOutParams), and are read as `aconiq run` reads them:
// trimmed, an empty or unset one as the standard's default.
type Request struct {
	CRS              string            `json:"crs"`
	Model            json.RawMessage   `json:"model"`
	StandardID       string            `json:"standard_id"`
	Params           map[string]string `json:"params,omitempty"`
	AllowUnconfirmed bool              `json:"allow_unconfirmed,omitempty"`
}

// Response names the rejected sources a run leaves out, counts the proposed
// ones it computes, and carries the metadata `aconiq run` records for both —
// the keys run.receiverSet.withSources writes.
//
// LeftOutIDs are the other sources the run leaves out, apart from the
// rejected ones, by roadrail.RunLeaveOut: under rls19-road the rail sources,
// the ones `aconiq run` counts as rls19_left_out_sources and
// left_out_source_count; under a schall03 run whose engine resolves to the
// normative chain the roads, plants and flight tracks it names as
// schall03_left_out_sources. Empty under any other run. A proposed source
// among them is not in ProposedCount: the run never computes it. It is in
// LeftOutProposedCount, which the run records nowhere — the model still holds
// those sources, and the run dialog names them, which it cannot do from the
// ids alone.
type Response struct {
	ExcludedIDs          []string          `json:"excluded_ids"`
	LeftOutIDs           []string          `json:"left_out_ids"`
	ProposedCount        int               `json:"proposed_count"`
	LeftOutProposedCount int               `json:"left_out_proposed_count"`
	RejectedCount        int               `json:"rejected_count"`
	Metadata             map[string]string `json:"metadata"`
}

// Resolve resolves the standard a Request names: the kernel's own list on one
// target, the server's registry on the other.
type Resolve func(standardID string) (framework.ResolvedProfile, error)

// The provenance key a run that opted in records, and its value: the
// metadata `aconiq run --allow-unconfirmed` writes.
const (
	allowUnconfirmedKey = "allow_unconfirmed"
	metadataTrue        = "true"
)

// Answer settles which sources a run computes, as `aconiq run` settles it on
// the model it loads: a rejected source is left out, a source the standard
// leaves out as another standard's (roadrail.RunLeaveOut, the rule the run
// passes too) is named apart and held to no gate, and a normative run over a
// proposed one it computes is refused in the run's words unless it opted in.
// It reads nothing but the request and writes nothing, so the WASM kernel and
// the HTTP API both answer from it and cannot disagree.
func Answer(req Request, resolve Resolve) (Response, error) {
	if req.CRS == "" {
		return Response{}, errors.New("crs is required: the compute CRS the model's coordinates are in")
	}

	model, err := modelgeojson.Normalize(req.Model, req.CRS, "reviewSources")
	if err != nil {
		return Response{}, fmt.Errorf("model: %w", err)
	}

	err = refuseMalformedReview(model)
	if err != nil {
		return Response{}, err
	}

	standard, err := resolve(req.StandardID)
	if err != nil {
		return Response{}, err
	}

	params, err := normalizeParams(standard, req.Params)
	if err != nil {
		return Response{}, err
	}

	review, err := Review(model, standard, req.AllowUnconfirmed, roadrail.RunLeaveOut(standard.StandardID, params))
	if err != nil {
		return Response{}, fmt.Errorf("sources: %w", err)
	}

	resp := Response{
		ExcludedIDs:          append([]string{}, review.Excluded...),
		LeftOutIDs:           append([]string{}, review.LeftOut...),
		ProposedCount:        review.Proposed,
		LeftOutProposedCount: review.LeftOutProposed,
		RejectedCount:        len(review.Excluded),
		Metadata:             map[string]string{},
	}

	if resp.ProposedCount > 0 {
		resp.Metadata["source_proposed_count"] = strconv.Itoa(resp.ProposedCount)

		if req.AllowUnconfirmed {
			resp.Metadata[allowUnconfirmedKey] = metadataTrue
		}
	}

	if resp.RejectedCount > 0 {
		resp.Metadata["source_rejected_count"] = strconv.Itoa(resp.RejectedCount)
	}

	return resp, nil
}

// normalizeParams reads the request's parameters as `aconiq run` reads its
// own, through the standard's parameter schema (NormalizeAndValidate): each
// value trimmed, an empty or missing one as its default, and an invalid one
// refused in the run's words. A parameter the schema does not know is set
// aside rather than refused: the schema is the standard's default profile's,
// and the run, which resolves the profile it was asked for, refuses one that
// profile does not know itself.
func normalizeParams(standard framework.ResolvedProfile, raw map[string]string) (map[string]string, error) {
	known := make(map[string]string, len(raw))

	for _, param := range standard.RunParameterSchema.Parameters {
		if value, ok := raw[param.Name]; ok {
			known[param.Name] = value
		}
	}

	params, err := standard.RunParameterSchema.NormalizeAndValidate(known)
	if err != nil {
		return nil, fmt.Errorf("params: %w", err)
	}

	return params, nil
}

// refuseMalformedReview refuses the sources whose review fields
// modelgeojson.Validate refuses — an evidence entry's content hash or photo
// transform included — in the words `aconiq run` reports them with. The
// browser's own validator checks only the fields' shapes: a second
// implementation of the evidence checks there is what this boundary exists to
// prevent, and without this a browser-mode run would compute over a source
// the CLI refuses to load.
func refuseMalformedReview(model modelgeojson.Model) error {
	var messages []string

	for _, issue := range modelgeojson.Validate(model).Errors {
		if issue.Code == modelgeojson.CodeSourceReviewInvalid {
			messages = append(messages, issue.Code+": "+issue.Message)
		}
	}

	if len(messages) == 0 {
		return nil
	}

	return fmt.Errorf("sources: %s", strings.Join(messages, "; "))
}
