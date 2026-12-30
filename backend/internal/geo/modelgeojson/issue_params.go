package modelgeojson

import (
	"maps"

	"github.com/aconiq/backend/internal/geo"
)

// IssueParams are the values a finding's message interpolates, by snake_case
// name: strings, numbers and booleans, never nested. Numbers are raw, with
// their unit in the name (`_m`), for a client to format; a finding that
// interpolates nothing has none.
//
// Two names mean the same thing in every finding. `field` is the property the
// finding is about. `reason` is English text this package or a parser wrote,
// for a client to show as it is: its wordings are not enumerated.
//
// testdata/validation-issue-params.golden.json lists the params of each code.
type IssueParams map[string]any

// The names more than one finding uses.
const (
	paramBuildingRef = "building_ref"
	paramCRS         = "crs"
	paramEdge        = "edge"
	paramGeometry    = "geometry"
	paramPart        = "part"
	paramReason      = "reason"
	paramRing        = "ring"
)

// finite is p without the numbers JSON cannot hold: a report with a NaN or an
// infinity in it would not encode at all, and finite inputs can sum to one.
// It is nil when nothing is left, so an empty object is never written.
func (p IssueParams) finite() IssueParams {
	out := maps.Clone(p)
	maps.DeleteFunc(out, func(_ string, value any) bool {
		number, ok := value.(float64)

		return ok && !isFinite(number)
	})

	if len(out) == 0 {
		return nil
	}

	return out
}

// facadeParams adds the facade a key names to the other params of a finding
// about it.
func facadeParams(key geo.FacadeKey, more IssueParams) IssueParams {
	params := IssueParams{
		paramBuildingRef: key.BuildingRef, paramPart: key.Part, paramRing: key.Ring, paramEdge: key.Edge,
	}
	maps.Copy(params, more)

	return params
}

// propertyProblem is one malformed property: the property a reader looks for,
// and what is wrong with it, in words that start with its name.
type propertyProblem struct {
	field  string
	reason string
}

func (p propertyProblem) params() IssueParams {
	return IssueParams{"field": p.field, paramReason: p.reason}
}
