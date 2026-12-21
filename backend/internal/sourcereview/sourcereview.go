// Package sourcereview settles which of a model's sources a run computes:
// a source mapped from imagery carries a review_status (P18 E2), and a run
// must not quietly assess over one nobody confirmed.
//
// It is the one implementation of that rule. `aconiq run` and its estimate
// call it on the model they load, and Answer — behind the WASM kernel's
// `reviewSources` and `POST /api/v1/sources/review` — answers the run dialog
// and a browser run from it, so every target refuses in the same words and
// leaves out the same sources.
package sourcereview

import (
	"fmt"
	"slices"
	"strings"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/standards/framework"
)

const op = "run.sources"

// Result is the model a run computes and what reviewing its sources found.
type Result struct {
	// Model is the input without its rejected sources, every other feature
	// in its original order. The input is not changed.
	Model modelgeojson.Model

	// Excluded names the rejected sources, in model order.
	Excluded []string

	// LeftOut names the sources the run's standard leaves out (LeaveOut), in
	// the order the rule named them. They stay in Model, for the standard's
	// extraction to drop as it always has; a rejected source is only in
	// Excluded.
	LeftOut []string

	// Proposed counts the sources the run computes although nobody has
	// confirmed them; only a run that opted in, or a non-normative one, gets
	// this far with any. A proposed source the standard leaves out is not
	// counted: the run never computes it.
	Proposed int

	// LeftOutProposed counts those: the proposed sources among LeftOut. The
	// run neither computes nor gates them, but the model still holds them, and
	// the run dialog says so.
	LeftOutProposed int
}

// LeaveOut is a standard's rule for the sources its run leaves out as another
// standard's — an RLS-19 run's rail lines, a normative Schall 03 run's roads.
// It is handed the model without its rejected sources and names the sources
// it leaves out, or refuses the model; Review returns that refusal unchanged.
// nil leaves nothing out.
type LeaveOut func(model modelgeojson.Model) ([]string, error)

// Review leaves a model's rejected sources out and refuses a normative run
// over proposed ones unless it opted in (allowUnconfirmed, the
// `--allow-unconfirmed` that lifts the facade-receiver gate too). A source
// without a review_status was taken from plans or an import and is computed
// as it always was; so is a confirmed one. A non-normative standard assesses
// nothing, so it runs over proposed sources and only counts them.
//
// The gate and the count cover the sources the run computes: the standard's
// leaveOut rule is asked first, about the model without its rejected sources,
// and a proposed source it leaves out is neither refused nor counted. Its
// refusal comes before the gate's.
//
// A review_status Review does not know is refused rather than read as
// absent: the kernel hands it models nothing has validated.
func Review(model modelgeojson.Model, standard framework.ResolvedProfile, allowUnconfirmed bool, leaveOut LeaveOut) (Result, error) {
	result := Result{Model: model}
	result.Model.Features = make([]modelgeojson.Feature, 0, len(model.Features))

	var proposed []string

	for _, feature := range model.Features {
		status, err := reviewStatus(feature)
		if err != nil {
			return Result{}, err
		}

		switch status {
		case geo.ReviewStatusRejected:
			result.Excluded = append(result.Excluded, feature.ID)

			continue
		case geo.ReviewStatusProposed:
			proposed = append(proposed, feature.ID)
		}

		result.Model.Features = append(result.Model.Features, feature)
	}

	if leaveOut != nil {
		leftOut, err := leaveOut(result.Model)
		if err != nil {
			return Result{}, err
		}

		result.LeftOut = leftOut
	}

	leftOut := make(map[string]struct{}, len(result.LeftOut))
	for _, id := range result.LeftOut {
		leftOut[id] = struct{}{}
	}

	for _, id := range proposed {
		if _, isLeftOut := leftOut[id]; isLeftOut {
			result.LeftOutProposed++
		} else {
			result.Proposed++
		}
	}

	if result.Proposed == 0 || allowUnconfirmed || standard.EvidenceTier != framework.EvidenceTierNormative {
		return result, nil
	}

	return Result{}, domainerrors.New(domainerrors.KindUserInput, op, fmt.Sprintf(
		"standard %q is normative and the model includes %d proposed source(s): "+
			"nobody has confirmed these sources, so levels computed from them are not an assessment; "+
			"confirm them in the model (review_status: confirmed), or pass --allow-unconfirmed to run anyway and have the count recorded with the result",
		standard.StandardID, result.Proposed,
	), nil)
}

var statuses = []string{geo.ReviewStatusProposed, geo.ReviewStatusConfirmed, geo.ReviewStatusRejected}

// reviewStatus is a source's review_status, "" for a feature that is not a
// source or carries none.
func reviewStatus(feature modelgeojson.Feature) (string, error) {
	if !strings.EqualFold(strings.TrimSpace(feature.Kind), modelgeojson.FeatureKindSource) {
		return "", nil
	}

	value, present := feature.Properties[modelgeojson.PropertyReviewStatus]
	if !present || value == nil {
		return "", nil
	}

	status, isString := value.(string)
	if !isString || !slices.Contains(statuses, status) {
		return "", domainerrors.New(domainerrors.KindUserInput, op, fmt.Sprintf(
			"source %q: review_status %#v is not one of %s", feature.ID, value, strings.Join(statuses, "|"),
		), nil)
	}

	return status, nil
}
