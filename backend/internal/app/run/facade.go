package run

import (
	"fmt"
	"maps"
	"strconv"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/facadeset"
	"github.com/aconiq/backend/internal/geo/modelgeojson"
	"github.com/aconiq/backend/internal/standards/framework"
	"github.com/aconiq/backend/internal/standards/modules"
)

// allowUnconfirmedKey records in provenance that a run was let through over
// receivers or sources nobody has confirmed.
const allowUnconfirmedKey = "allow_unconfirmed"

// FacadeRequest is the facade part of a run request: the --facade-* flags and
// the opt-in.
type FacadeRequest struct {
	Buildings []string `json:"buildings"`
	SpacingM  float64  `json:"spacing_m"`

	// SpacingSet tells a spacing of 0, which the generator refuses, from one
	// nobody gave.
	SpacingSet       bool `json:"spacing_set"`
	IncludeCourtyard bool `json:"include_courtyard"`
	AllowUnconfirmed bool `json:"allow_unconfirmed"`
}

// facadeListed is the set as facadeset counts and gates it.
func facadeListed(set modules.ReceiverSet) facadeset.Listed {
	return facadeset.Listed{Receivers: set.Listed, Facade: set.Facade}
}

// recordCounts writes the set's non-zero review counts into its provenance
// metadata.
func recordCounts(set modules.ReceiverSet) {
	for key, count := range set.Counts() {
		if count > 0 {
			set.Metadata[key] = strconv.Itoa(count)
		}
	}
}

// resolveRunReceivers settles the receiver set of a run before the run exists,
// and refuses one that may not run: a facade request a standard has no rule
// for, and a normative run over facade points nobody has confirmed. The run
// and its estimate both call it, so both refuse in the same words.
func resolveRunReceivers(
	mode string,
	request FacadeRequest,
	standard framework.ResolvedProfile,
	model modelgeojson.Model,
) (modules.ReceiverSet, error) {
	err := request.validateFor(mode)
	if err != nil {
		return modules.ReceiverSet{}, err
	}

	set := modules.ReceiverSet{Mode: mode, Metadata: map[string]string{}}

	switch mode {
	case ReceiverModeCustom:
		set, err = customReceiverSet(set, model)
	case ReceiverModeFacade:
		set, err = generatedFacadeReceiverSet(set, request, standard, model)
	default:
		return set, nil
	}

	if err != nil {
		return modules.ReceiverSet{}, err
	}

	set.Proposed, set.AssumedHeight = facadeListed(set).CountUnconfirmed()

	err = facadeset.Gate(facadeListed(set), standard, model, request.AllowUnconfirmed)
	if err != nil {
		return modules.ReceiverSet{}, fmt.Errorf("facade receivers: %w", err)
	}

	recordCounts(set)

	if request.AllowUnconfirmed {
		set.Metadata[allowUnconfirmedKey] = "true"
	}

	return set, nil
}

// validateFor refuses facade flags outside the facade mode, and an incomplete
// facade request inside it. There is no default spacing: how densely a facade
// is sampled is the engineer's choice, and a default would make it for them.
func (r FacadeRequest) validateFor(mode string) error {
	if mode != ReceiverModeFacade {
		if len(r.Buildings) > 0 || r.SpacingSet || r.IncludeCourtyard {
			return domainerrors.New(domainerrors.KindUserInput, "cli.run",
				"--facade-building, --facade-spacing-m and --facade-courtyard need --receiver-mode facade", nil)
		}

		return nil
	}

	if len(r.Buildings) == 0 {
		return domainerrors.New(domainerrors.KindUserInput, "cli.run",
			"receiver mode facade needs at least one --facade-building <building feature id or \"<street> <number>\">", nil)
	}

	if !r.SpacingSet {
		return domainerrors.New(domainerrors.KindUserInput, "cli.run",
			"receiver mode facade needs --facade-spacing-m, the station spacing along each facade; it has no default", nil)
	}

	return nil
}

// customReceiverSet reads the model's receivers and their facade properties,
// through facadeset.Custom, which drops and counts the rejected ones.
func customReceiverSet(set modules.ReceiverSet, model modelgeojson.Model) (modules.ReceiverSet, error) {
	receivers, err := modules.ExplicitReceivers(model)
	if err != nil {
		return modules.ReceiverSet{}, fmt.Errorf("%w", err)
	}

	listed, rejected, err := facadeset.Custom(receivers, model)
	if err != nil {
		return modules.ReceiverSet{}, fmt.Errorf("custom receivers: %w", err)
	}

	set.Listed = listed.Receivers
	set.Facade = listed.Facade
	set.Rejected = rejected

	return set, nil
}

// generatedFacadeReceiverSet places the facade receivers of the requested
// buildings at the standard's placement rule, through facadeset.Generate, and
// records the request in provenance.
func generatedFacadeReceiverSet(
	set modules.ReceiverSet,
	request FacadeRequest,
	standard framework.ResolvedProfile,
	model modelgeojson.Model,
) (modules.ReceiverSet, error) {
	listed, metadata, err := facadeset.Generate(facadeset.Request{
		Buildings:        request.Buildings,
		SpacingM:         request.SpacingM,
		IncludeCourtyard: request.IncludeCourtyard,
	}, standard.StandardID, model)
	if err != nil {
		return modules.ReceiverSet{}, fmt.Errorf("facade receivers: %w", err)
	}

	set.Listed = listed.Receivers
	set.Facade = listed.Facade
	maps.Copy(set.Metadata, metadata)

	return set, nil
}
