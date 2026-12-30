// Package modelcheck is what the model editor reports about a model:
// modelgeojson.Validate, which decides what a save accepts, and after it the
// RLS-19 input checks a save does not make.
//
// The two are apart on purpose. A road with an unknown surface or a half-filled
// Parkplatz is a finding the editor shows while the person works on it, and one
// a run would be refused for or compute wrongly. It is still a model a project
// may hold, so `aconiq validate`, `aconiq import` and the API's save do not ask
// this package.
//
// It is a package of its own because the checks need the value lists of
// internal/standards/rls19/road, and modelgeojson imports no standard.
package modelcheck

import (
	"github.com/aconiq/backend/internal/geo/modelgeojson"
)

// Report is Validate's report on the model, its findings first and unchanged,
// followed by the RLS-19 findings in feature order.
func Report(model modelgeojson.Model) modelgeojson.ValidationReport {
	report := modelgeojson.Validate(model)
	checker := newRLS19Checker(&report)

	for _, feature := range model.Features {
		checker.check(feature)
	}

	report.Valid = report.ErrorCount() == 0

	return report
}
