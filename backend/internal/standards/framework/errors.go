package framework

import "errors"

// What a run can ask for that no standard offers. The error returned names the
// standard, version, profile or parameter in words of its own and is marked
// with one of these, so ask with errors.Is.
var (
	ErrUnknownStandard = errors.New("unknown standard")
	ErrUnknownVersion  = errors.New("unknown standard version")
	ErrUnknownProfile  = errors.New("unknown standard profile")

	// ErrInvalidParameter is a run parameter the standard does not declare, one
	// it requires and did not get, or a value its schema does not allow.
	ErrInvalidParameter = errors.New("invalid run parameter")
)
