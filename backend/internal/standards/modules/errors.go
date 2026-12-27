package modules

// GeometryReason classifies why the coordinates of a model feature could not be
// read, so a caller need not match on the message.
type GeometryReason string

const (
	// GeometryReasonType marks a geometry type the standard does not take for
	// the feature.
	GeometryReasonType GeometryReason = "type"
	// GeometryReasonShape marks coordinates nested otherwise than their
	// geometry type has them.
	GeometryReasonShape GeometryReason = "shape"
	// GeometryReasonTooFewPoints marks a line or a ring with too few points to
	// be one.
	GeometryReasonTooFewPoints GeometryReason = "too_few_points"
	// GeometryReasonNumber marks a coordinate that is not a number.
	GeometryReasonNumber GeometryReason = "number"
	// GeometryReasonNotFinite marks a coordinate that is NaN or infinite.
	GeometryReasonNotFinite GeometryReason = "not_finite"
	// GeometryReasonMixedDimensions marks a line with a height at some of its
	// points only.
	GeometryReasonMixedDimensions GeometryReason = "mixed_dimensions"
)

// GeometryError is a feature geometry that could not be read, carrying a
// machine-readable Reason beside the message. The message is the wrapped
// error's own, unaltered.
type GeometryError struct {
	Reason GeometryReason

	err error
}

func (e *GeometryError) Error() string { return e.err.Error() }

func (e *GeometryError) Unwrap() error { return e.err }

// refuseGeometry tags an error with its reason without touching its message.
func refuseGeometry(reason GeometryReason, err error) *GeometryError {
	return &GeometryError{Reason: reason, err: err}
}
